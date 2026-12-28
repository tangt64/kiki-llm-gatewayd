package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/nodecache"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadVerifyReuse(t *testing.T) {
	data := []byte("GGUF-test")
	job := control.Deployment{ID: "job", Hash: fmt.Sprintf("%x", sha256.Sum256(data)), Size: int64(len(data))}
	for _, bad := range [][]byte{data[1:], append(data, 0), bytes.Repeat([]byte("X"), len(data))} {
		if verifyFile(bytes.NewReader(bad), &bytes.Buffer{}, job) == nil {
			t.Fatal("accepted corrupt model")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, "token") || r.URL.Query().Get("file") != "job" {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	a := agent{root: t.TempDir(), base: server.URL + "?worker=a", token: "token"}
	path, err := a.fetch(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
	if _, err = a.fetch(context.Background(), job); err != nil {
		t.Fatal("verified cache missed", err)
	}
	if err = os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.fetch(context.Background(), job); err == nil {
		t.Fatal("reused corrupt file")
	}
}

func TestAutomaticEvictionDuringTransfer(t *testing.T) {
	root := t.TempDir()
	disk, err := nodecache.Open(root, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	old := filepath.Join(root, strings.Repeat("a", 64)+".gguf")
	if err = os.WriteFile(old, make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	data := []byte("GGUF-transfer")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer srv.Close()
	a := agent{root: root, base: srv.URL + "?worker=test", disk: disk}
	job := control.Deployment{ID: "test", Hash: fmt.Sprintf("%x", sha256.Sum256(data)), Size: int64(len(data))}
	disk.Begin(job.Hash)
	path, err := a.fetch(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("unused file remains")
	}
	if _, err = os.Stat(path); err != nil || disk.Report().Evicted != 1 {
		t.Fatal("missing new model or eviction")
	}
}
