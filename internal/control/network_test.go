package control

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNetworkChoice(t *testing.T) {
	r := NewRegistry(time.Minute)
	now := time.Now()
	for _, id := range []string{"a", "b", "c"} {
		links := map[string]Link{}
		for _, peer := range []string{"a", "b", "c"} {
			if id != peer {
				links[peer] = Link{RTT: 10, MBps: 10, At: now}
			}
		}
		if id == "c" {
			links["b"] = Link{RTT: 1, MBps: 500, At: now}
		}
		if id == "a" {
			links["c"] = Link{RTT: .01, MBps: 1000, At: now.Add(-3 * time.Minute)}
		}
		r.Update(Worker{ID: id, HostID: id, RPC: id + ":1", Links: links, Devices: []Device{{Name: "Vulkan0", TotalMiB: 3400, FreeMiB: 3400}}})
	}
	req := exampleRequest("net")
	req.Embedding = 4096
	g, err := r.Reserve(req)
	if err != nil || g.Network == nil || g.Network.Paths != 5 || g.Allocations[0].WorkerID != "c" || g.Allocations[1].WorkerID != "b" {
		t.Fatal(g, err)
	}
	if g.Network.Millis != 1.03125 {
		t.Fatal(g.Network)
	}
}
func TestSameNameHashIsolation(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "model.gguf")
	var old string
	for _, content := range []string{"weights-A", "weights-B"} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		session := new(modelSession)
		h, err := session.modelHash(context.Background(), file)
		if err != nil || len(h) != 64 {
			t.Fatal(err)
		}
		if old != "" {
			a := performanceProfile{Model: "m", File: "model.gguf", SHA256: old}
			b := a
			b.SHA256 = h
			if h == old || profileID(&a) == profileID(&b) {
				t.Fatal("hash collision")
			}
			if err = os.WriteFile(filepath.Join(dir, "benchmark.json"), []byte(`{"file":"model.gguf","sha256":"`+old+`"}`), 0600); err != nil {
				t.Fatal(err)
			}
			if readProfile(filepath.Join(dir, "benchmark.json"), ModelRequest{File: "model.gguf"}, h).File != "" {
				t.Fatal("stale benchmark reused")
			}
		}
		old = h
	}
}
