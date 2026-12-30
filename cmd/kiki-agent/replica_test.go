package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kiki-llm-gatewayd/internal/remote"
)

func TestReplicaAdmission(t *testing.T) {
	r := &replicas{root: t.TempDir(), models: t.TempDir(), limit: 4}
	data := []byte("GGUF fixture")
	s := remote.Spec{File: "m.gguf", Size: int64(len(data)), Digest: fmt.Sprintf("%x", sha256.Sum256(data)), Split: "1", Context: 512, Key: "k"}
	var calls atomic.Int32
	fetch := func() (io.ReadCloser, error) { calls.Add(1); return io.NopCloser(bytes.NewReader(data)), nil }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	bad := func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader([]byte("bad"))), nil }
	if _, _, err := r.resolve(ctx, s, bad); err == nil {
		t.Fatal("accepted truncated download")
	}
	path := filepath.Join(r.root, s.Digest+".gguf")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("partial model exposed")
	}
	errors := make(chan error, 2)
	for range 2 {
		go func() {
			got, done, e := r.resolve(ctx, s, fetch)
			if e == nil {
				defer done()
				if got != path {
					e = fmt.Errorf("unexpected path")
				}
			}
			errors <- e
		}()
	}
	for range 2 {
		if e := <-errors; e != nil {
			t.Fatal(e)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate download")
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(data)), 0600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Second)
	if e := os.Chtimes(path, later, later); e != nil {
		t.Fatal(e)
	}
	if _, _, e := r.resolve(ctx, s, fetch); e == nil {
		t.Fatal("accepted changed model")
	}
	tooBig := s
	tooBig.Size = 8 << 20
	tooBig.Digest = fmt.Sprintf("%064x", 1)
	if _, _, e := r.resolve(ctx, tooBig, fetch); e == nil || calls.Load() != 1 {
		t.Fatal("quota checked after fetch")
	}
}

func TestPrefetchRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	secret := strings.Repeat("x", 32)
	r := &replicas{root: t.TempDir(), models: t.TempDir(), limit: 4}
	node := remote.Node{Resolve: r.resolve}
	data := bytes.Repeat([]byte("GGUF"), 128<<10)
	path := filepath.Join(t.TempDir(), "test.gguf")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, tc := range []struct {
		digest       string
		cached, fail bool
	}{
		{strings.Repeat("0", 64), false, true},
		{digest, false, false},
		{digest, true, false},
	} {
		done := make(chan struct{})
		go func() {
			defer close(done)
			c, err := l.Accept()
			if err == nil {
				node.Serve(ctx, c, secret)
			}
		}()
		hit, err := remote.Prefetch(ctx, l.Addr().String(), secret, path, tc.digest, int64(len(data)))
		if (err != nil) != tc.fail || hit != tc.cached {
			t.Fatalf("hit=%v err=%v case=%+v", hit, err, tc)
		}
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal("leaked session")
		}
	}
	got, err := os.ReadFile(filepath.Join(r.root, digest+".gguf"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("invalid model")
	}
}
