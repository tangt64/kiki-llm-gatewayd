package remote

import (
	"strings"
	"testing"
)

func TestSpec(t *testing.T) {
	s := Spec{File: "qwen.gguf", Digest: strings.Repeat("a", 64), Key: "test", Split: "30,7", Context: 1024}
	if !s.Valid() {
		t.Fatal("valid model rejected")
	}
	for _, f := range []string{"../unsafe.gguf", "/tmp/elsewhere.gguf", "a.zip"} {
		q := s
		q.File = f
		if q.Valid() {
			t.Fatal(f)
		}
	}
	for _, split := range []string{"30,-1", "0,", "GPU", "9999"} {
		q := s
		q.Split = split
		if q.Valid() {
			t.Fatal(split)
		}
	}
}

func TestPrefetchSpec(t *testing.T) {
	s := Spec{Prefetch: true, Size: 1, File: "qwen.gguf", Digest: strings.Repeat("a", 64)}
	if !s.Valid() {
		t.Fatal("valid prefetch rejected")
	}
	for _, mutate := range []func(*Spec){
		func(v *Spec) { v.Size = 0 }, func(v *Spec) { v.Key = "credential" },
		func(v *Spec) { v.Workers = []string{"worker"} }, func(v *Spec) { v.Recovery = true },
		func(v *Spec) { v.Split = "1" }, func(v *Spec) { v.File = "../m.gguf" },
	} {
		other := s
		mutate(&other)
		if other.Valid() {
			t.Fatalf("unsafe prefetch accepted: %+v", other)
		}
	}
}
