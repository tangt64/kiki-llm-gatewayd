package control

import (
	"errors"
	"testing"
	"time"
)

func TestTargetedReservation(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "a", "large", "a:1", "CPU", 32000)
	req := exampleRequest("full")
	req.Target = "b"
	req.AllowCPU = true
	if _, err := r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatal("silently fell back to a")
	}
	w := Worker{ID: "b", HostID: "small", RPC: "b:1", Serve: "b:2", Instance: "v1", Devices: []Device{{Name: "CPU", TotalMiB: 8192, FreeMiB: 8192}}}
	r.Update(w)
	g, err := r.Reserve(req)
	if err != nil || len(g.Allocations) != 1 || g.Allocations[0].WorkerID != "b" {
		t.Fatal(g, err)
	}
	r.jobs["b"] = &Deployment{ID: "job", instance: "v1", phase: "queued"}
	if job, _ := r.Assignment("b", "stale", "job", "ready"); job.ID != "" {
		t.Fatal("stale worker accepted")
	}
	r.Assignment("b", "v1", "old", "ready")
	if r.deploymentPhase("b") != "queued" {
		t.Fatal("stale report accepted")
	}
	r.Release(req.ID)
	if job, _ := r.Assignment("b", "v1", "", ""); job.ID != "" {
		t.Fatal("job outlived release")
	}
	m := ModelRequest{ID: "model", File: "model.gguf", Context: 128, Replicas: 2, Workers: []string{"b", "b"}}
	if validModelRequest(m) {
		t.Fatal("accepted duplicate targets")
	}
}
