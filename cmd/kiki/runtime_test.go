package main

import (
	"os"
	"testing"
)

func TestRuntimeBoundaries(t *testing.T) {
	for _, s := range []string{"", "..", "../lib", "/bad", "x:y", "a\\b", "a/b"} {
		if flat(s) {
			t.Fatal(s)
		}
	}
	if !flat("libggml.so.1") {
		t.Fatal("valid lib rejected")
	}
	f, e := os.CreateTemp(t.TempDir(), "bad")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	for _, a := range pinned {
		if verify(f, a.digest) == nil {
			t.Fatal("corrupt archive accepted")
		}
	}
}
