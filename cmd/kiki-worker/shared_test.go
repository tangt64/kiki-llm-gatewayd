package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/nodecache"
)

func TestConcurrentNodeCopies(t *testing.T) {
	root := t.TempDir()
	owner, err := nodecache.Open(root, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	owner.LockOwner()
	data := []byte("GGUF-shared")
	job := control.Deployment{ID: "x", Hash: fmt.Sprintf("%x", sha256.Sum256(data)), Size: int64(len(data))}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(150 * time.Millisecond)
		w.Write(data)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		release func()
		err     error
	}
	ready := make(chan result, 2)
	for range 2 {
		go func() {
			d := nodecache.Shared(root, 10, 0)
			a := agent{root: root, base: server.URL + "?worker=x", disk: d}
			release, e := d.Acquire(ctx, job.Hash)
			if e == nil {
				var path string
				path, e = a.fetch(ctx, job)
				if e == nil {
					e = d.Ready(path)
				}
			}
			ready <- result{release, e}
		}()
	}
	var refs []func()
	for range 2 {
		res := <-ready
		if res.err != nil {
			t.Fatal(res.err)
		}
		refs = append(refs, res.release)
	}
	if calls.Load() != 1 || owner.Report().Count != 1 {
		t.Fatal("duplicate transfer")
	}
	refs[0]()
	owner.Apply(control.DiskCommand{ID: "first", Action: "prune"})
	if s := owner.Report(); s.Count != 1 || !s.Entries[0].Pinned {
		t.Fatal(s)
	}
	refs[1]()
	owner.Apply(control.DiskCommand{ID: "second", Action: "prune"})
	if owner.Report().Count != 0 {
		t.Fatal("unused file retained")
	}
}
