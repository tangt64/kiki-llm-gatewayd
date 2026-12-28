package modelcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
)

func request(file, url string, body []byte) DownloadRequest {
	h := sha256.Sum256(body)
	return DownloadRequest{File: file, URL: url, SHA256: hex.EncodeToString(h[:]), SizeBytes: int64(len(body))}
}

func TestDownloadVerifyPersistAndPrune(t *testing.T) {
	ctx := context.Background()
	body := []byte("GGUF test fixture")
	var hits atomic.Int64
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.Write(body) }))
	defer source.Close()
	root := t.TempDir()
	c, err := New(root, 2*int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if other, err := New(root, 2*int64(len(body)), true); err == nil {
		other.Close()
		t.Fatal("second owner accepted")
	}
	a, b := request("a.gguf", source.URL, body), request("b.gguf", source.URL, body)
	if _, err = c.Download(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Download(ctx, a); err != nil || hits.Load() != 1 {
		t.Fatal("cache reuse", err, hits.Load())
	}
	if _, err = c.Download(ctx, b); err != nil {
		t.Fatal(err)
	}
	path, release, err := c.Acquire(ctx, "a.gguf")
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Delete("a.gguf"); !errors.Is(err, ErrBusy) {
		t.Fatal("pinned delete", err)
	}
	if err = c.Prune(0); !errors.Is(err, ErrCapacity) || len(c.Snapshot().Entries) != 2 {
		t.Fatal("failed prune changed entries", err)
	}
	x := request("c.gguf", source.URL, body)
	if _, err = c.Download(ctx, x); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	x.Evict = true
	if _, err = c.Download(ctx, x); err != nil {
		t.Fatal(err)
	}
	if got := c.Snapshot(); got.UsedBytes != 2*int64(len(body)) || got.Entries[0].File != "a.gguf" || got.Entries[1].File != "c.gguf" {
		t.Fatal(got)
	}
	release()
	release()
	if err = c.Close(); err != nil {
		t.Fatal(err)
	}
	c2, err := New(root, 2*int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if !reflect.DeepEqual(c2.Snapshot().Entries[0].SHA256, a.SHA256) {
		t.Fatal("metadata not persisted")
	}
	if err = os.WriteFile(path, []byte("GGUF bad!fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = c2.Acquire(ctx, a.File); !errors.Is(err, ErrIntegrity) {
		t.Fatal("tamper undetected", err)
	}
	if err = c2.Delete(a.File); err != nil {
		t.Fatal(err)
	}
}

func TestFailedDownloadsLeaveNoReservationOrFile(t *testing.T) {
	body := []byte("GGUF 0123456789")
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer source.Close()
	root := t.TempDir()
	c, err := New(root, 100, true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	bad := request("bad.gguf", source.URL, []byte("GGUF different!"))
	bad.SizeBytes = int64(len(body))
	if _, err = c.Download(context.Background(), bad); !errors.Is(err, ErrIntegrity) {
		t.Fatal(err)
	}
	bad = request("bad.gguf", source.URL, body)
	bad.SizeBytes++
	if _, err = c.Download(context.Background(), bad); !errors.Is(err, ErrIntegrity) {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), request("../bad.gguf", source.URL, body)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if snap := c.Snapshot(); snap.UsedBytes != 0 || snap.PendingBytes != 0 || len(snap.Entries) != 0 {
		t.Fatal(snap)
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 1 || files[0].Name() != ".cache.lock" {
		t.Fatal(files, err)
	}
}

func TestConcurrentPendingAndCancellation(t *testing.T) {
	body := []byte("GGUF test")
	entered := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done() }))
	defer source.Close()
	c, err := New(t.TempDir(), int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := c.Download(ctx, request("a.gguf", source.URL, body)); done <- err }()
	<-entered
	if c.Snapshot().PendingBytes != int64(len(body)) {
		t.Fatal("missing reservation")
	}
	if _, err = c.Download(context.Background(), request("a.gguf", source.URL, body)); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), request("b.gguf", source.URL, body)); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	cancel()
	if err = <-done; err == nil {
		t.Fatal("cancel succeeded")
	}
	if c.Snapshot().PendingBytes != 0 {
		t.Fatal("reservation leaked")
	}
}

func TestResumeAcrossRestart(t *testing.T) {
	body := []byte("GGUF 0123456789 and resume")
	cut := 9
	var calls atomic.Int64
	var rangeSeen atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := calls.Add(1)
		if call == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.Write(body[:cut])
			return
		}
		if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cut) {
			t.Errorf("wrong range %q", r.Header.Get("Range"))
		}
		rangeSeen.Store(true)
		if call == 2 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(body)-1, len(body)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(body)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut, len(body)-1, len(body)))
		w.Header().Set("Content-Length", fmt.Sprint(len(body)-cut))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(body[cut:])
	}))
	defer server.Close()
	ctx := context.Background()
	root := t.TempDir()
	c, err := New(root, int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	req := request("resume.gguf", server.URL, body)
	if _, err = c.Download(ctx, req); !errors.Is(err, ErrInterrupted) {
		t.Fatal(err)
	}
	if s := c.Snapshot(); len(s.Entries) != 0 || len(s.Partials) != 1 || s.Partials[0].ReceivedBytes != int64(cut) || s.PendingBytes != int64(len(body)) {
		t.Fatal(s)
	}
	if _, _, err = c.Acquire(ctx, req.File); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, err = c.Download(ctx, request("other.gguf", server.URL, body)); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if err = c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = New(root, int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if s := c.Snapshot(); len(s.Partials) != 1 || s.Partials[0].ReceivedBytes != int64(cut) {
		t.Fatal(s)
	}
	if _, err = c.Download(ctx, req); !errors.Is(err, ErrIntegrity) {
		t.Fatal(err)
	}
	if s := c.Snapshot(); s.Partials[0].ReceivedBytes != int64(cut) {
		t.Fatal(s)
	}
	e, err := c.Download(ctx, req)
	if err != nil || !rangeSeen.Load() || e.SHA256 != req.SHA256 {
		t.Fatal(e, err)
	}
	if s := c.Snapshot(); len(s.Partials) != 0 || s.PendingBytes != 0 || s.UsedBytes != int64(len(body)) {
		t.Fatal(s)
	}
}

func TestResumeWhenServerIgnoresRange(t *testing.T) {
	body := []byte("GGUF range ignored fixture")
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		if calls.Add(1) == 1 {
			w.Write(body[:8])
			return
		}
		if r.Header.Get("Range") != "bytes=8-" {
			t.Errorf("range missing")
		}
		w.Write(body)
	}))
	defer server.Close()
	c, err := New(t.TempDir(), int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := request("restart.gguf", server.URL, body)
	if _, err = c.Download(context.Background(), req); !errors.Is(err, ErrInterrupted) {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), req); err != nil {
		t.Fatal(err)
	}
}

func TestResumedHashMismatchDiscardsPartial(t *testing.T) {
	body := []byte("GGUF verified fixture")
	corrupt := append([]byte(nil), body...)
	corrupt[len(corrupt)-1] ^= 1
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.Write(body[:8])
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 8-%d/%d", len(body)-1, len(body)))
		w.Header().Set("Content-Length", fmt.Sprint(len(body)-8))
		w.WriteHeader(206)
		w.Write(corrupt[8:])
	}))
	defer server.Close()
	c, err := New(t.TempDir(), int64(len(body)), true)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := request("corrupt.gguf", server.URL, body)
	if _, err = c.Download(context.Background(), req); !errors.Is(err, ErrInterrupted) {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), req); !errors.Is(err, ErrIntegrity) {
		t.Fatal(err)
	}
	if s := c.Snapshot(); len(s.Partials) != 0 || len(s.Entries) != 0 || s.PendingBytes != 0 {
		t.Fatal(s)
	}
}

type rewriteTransport struct {
	destination *url.URL
	base        http.RoundTripper
}

func (tr rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.Clone(r.Context())
	u := *q.URL
	u.Scheme = tr.destination.Scheme
	u.Host = tr.destination.Host
	q.URL = &u
	return tr.base.RoundTrip(q)
}

func TestHuggingFaceAuthAndRedirect(t *testing.T) {
	t.Setenv("HF_TOKEN", "hf_test_only")
	body := []byte("GGUF private fixture")
	var protected, cdn atomic.Bool
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/private":
			if r.Header.Get("Authorization") != "Bearer hf_test_only" {
				w.WriteHeader(401)
				return
			}
			protected.Store(true)
			http.Redirect(w, r, "https://cas-bridge.xethub.hf.co/blob", 302)
		case "/blob":
			if r.Header.Get("Authorization") != "" {
				t.Error("credential leaked to CDN")
			}
			cdn.Store(true)
			w.Write(body)
		case "/denied":
			w.WriteHeader(403)
		case "/bad-redirect":
			http.Redirect(w, r, "https://example.com/blob", 302)
		}
	}))
	defer source.Close()
	destination, _ := url.Parse(source.URL)
	c, err := New(t.TempDir(), 1024, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.client.Transport = rewriteTransport{destination, http.DefaultTransport}
	if _, err = c.Download(context.Background(), request("secret.gguf", "https://huggingface.co/private", body)); err != nil || !protected.Load() || !cdn.Load() {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), request("denied.gguf", "https://huggingface.co/denied", body)); !errors.Is(err, ErrAuth) {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), request("redirect.gguf", "https://huggingface.co/bad-redirect", body)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
