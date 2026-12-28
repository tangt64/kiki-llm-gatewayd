package control

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func addTestWorker(r *Registry, id, host, rpc, device string, free int64) {
	r.Update(Worker{ID: id, HostID: host, Instance: "first", RPC: rpc, Devices: []Device{{Name: device, TotalMiB: free, FreeMiB: free}}})
}

func exampleRequest(id string) Request {
	return Request{ID: id, Model: "test", Layers: 36, LayerMiB: 140, OutputMiB: 500, OverheadMiB: 250}
}

func TestSplitAndRelease(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "a", "host-a", "a:50052", "CUDA0", 3500)
	addTestWorker(r, "b", "host-b", "b:50052", "Vulkan0", 3500)
	req := exampleRequest("first")
	g, err := r.Reserve(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Allocations) != 2 || g.Allocations[0].Layers+g.Allocations[1].Layers != 36 || !g.Allocations[1].Output {
		t.Fatalf("bad plan: %+v", g)
	}
	for _, a := range g.Allocations {
		if a.ReservedMiB > 3500 {
			t.Fatal("over capacity")
		}
	}
	if got, err := r.Reserve(req); err != nil || !reflect.DeepEqual(g, got) {
		t.Fatal("retry changed reservation")
	}
	req.LayerMiB++
	if _, err = r.Reserve(req); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err = r.Reserve(exampleRequest("second")); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	r.Release("first")
	r.Release("first")
	if _, err = r.Reserve(exampleRequest("second")); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentReservationAndLoss(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "cpu", "host", "cpu:50052", "CPU", 8000)
	req := exampleRequest("one")
	if _, err := r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatal("CPU should be opt-in", err)
	}
	req.AllowCPU = true
	second := req
	second.ID = "two"
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, request := range []Request{req, second} {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := r.Reserve(request); results <- err }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrCapacity) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("success count %d", success)
	}
	g := r.Groups()[0]
	r.Update(Worker{ID: "cpu", HostID: "host", Instance: "restart", RPC: "cpu:50052", Devices: []Device{{Name: "CPU", FreeMiB: 8000, TotalMiB: 8000}}})
	if r.Groups()[0].State != "lost" {
		t.Fatal("restart must invalidate group")
	}
	third := req
	third.ID = "three"
	if _, err := r.Reserve(third); !errors.Is(err, ErrCapacity) {
		t.Fatal("lost group must hold reservation", err)
	}
	r.Release(g.Request.ID)
	if _, err := r.Reserve(third); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	w := r.workers["cpu"]
	w.Seen = time.Now().Add(-2 * time.Minute)
	r.workers["cpu"] = w
	r.mu.Unlock()
	if len(r.Active()) != 0 || r.Groups()[0].State != "lost" {
		t.Fatal("expiry not detected")
	}
}

func TestUnknownAndDuplicateMemory(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "a", "host-a", "a:50052", "CUDA0", 3500)
	addTestWorker(r, "alias", "host-a", "other:50052", "CUDA0", 3500)
	addTestWorker(r, "unknown", "host-b", "b:50052", "CPU", -1)
	req := exampleRequest("test")
	req.AllowCPU = true
	if _, err := r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	if len(r.Groups()) != 0 {
		t.Fatal("partial reservation")
	}
}

func TestStaleTelemetryDoesNotExpireWorker(t *testing.T) {
	r := NewRegistry(time.Minute)
	w := Worker{ID: "a", HostID: "host", Instance: "same", RPC: "a:50052", Devices: []Device{{Name: "CPU", TotalMiB: 8000, FreeMiB: 8000}}}
	r.Update(w)
	req := exampleRequest("one")
	req.AllowCPU = true
	if _, err := r.Reserve(req); err != nil {
		t.Fatal(err)
	}
	w.TelemetryAgeMS = 120000
	r.Update(w)
	if len(r.Active()) != 1 || r.Groups()[0].State != "reserved" {
		t.Fatal("stale telemetry invalidated live reservation")
	}
	r.Release(req.ID)
	if _, err := r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatal("stale sample reused", err)
	}
	w.TelemetryAgeMS = 0
	r.Update(w)
	if _, err := r.Reserve(req); err != nil {
		t.Fatal(err)
	}
}

func TestRetireExactIncarnation(t *testing.T) {
	r := NewRegistry(8 * time.Second)
	addTestWorker(r, "a", "host-a", "a:50052", "CUDA0", 10000)
	req := exampleRequest("active")
	if _, err := r.Reserve(req); err != nil {
		t.Fatal(err)
	}
	if r.Retire("a", "old-instance", "a:50052") || r.Retire("a", "first", "old:50052") {
		t.Fatal("retired current worker with stale identity")
	}
	if r.Groups()[0].State != "reserved" {
		t.Fatal("unexpected loss")
	}
	if !r.Retire("a", "first", "a:50052") {
		t.Fatal("worker not retired")
	}
	if r.Groups()[0].State != "lost" || len(r.Active()) != 0 {
		t.Fatal("retirement did not invalidate group")
	}
	if r.Retire("a", "first", "a:50052") {
		t.Fatal("retirement not idempotent")
	}
	r.Release(req.ID)
	addTestWorker(r, "b", "host-b", "b:50052", "CUDA0", 10000)
	if g, err := r.Reserve(req); err != nil || g.Allocations[0].WorkerID != "b" {
		t.Fatal(g, err)
	}
}

func TestSharedCPUHostBudget(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "cpu-a", "same", "a:50052", "CPU", 3000)
	addTestWorker(r, "cpu-b", "same", "b:50052", "CPU", 3000)
	addTestWorker(r, "cpu-c", "same", "c:50052", "CPU", 3000)
	req := Request{ID: "one", Model: "a.gguf", Layers: 4, LayerMiB: 200, OutputMiB: 200, OverheadMiB: 200, AllowCPU: true}
	first, err := r.Reserve(req)
	if err != nil {
		t.Fatal(err)
	}
	req.ID = "two"
	second, err := r.Reserve(req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Allocations[0].WorkerID == second.Allocations[0].WorkerID {
		t.Fatal("RPC endpoint reused")
	}
	req.ID = "three"
	if _, err = r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatalf("overbooked shared RAM: %v", err)
	}
	r.Release("one")
	if _, err = r.Reserve(req); err != nil {
		t.Fatal(err)
	}
}
func TestBudgetedCPUWorkersShareRAM(t *testing.T) {
	for _, free := range []int64{6000, 9000} {
		r := NewRegistry(time.Minute)
		for _, id := range []string{"a", "b"} {
			r.Update(Worker{ID: id, HostID: "same", RPC: id + ":50", CPUQuotaMiB: 3500, Devices: []Device{{Name: "CPU", TotalMiB: 9000, FreeMiB: free}}})
		}
		req := exampleRequest("split")
		req.AllowCPU = true
		g, err := r.Reserve(req)
		if free == 6000 {
			if !errors.Is(err, ErrCapacity) {
				t.Fatal("shared RAM exceeded")
			}
		} else if err != nil || len(g.Allocations) != 2 || g.Allocations[0].ReservedMiB > 3500 || g.Allocations[1].ReservedMiB > 3500 {
			t.Fatalf("%+v %v", g, err)
		}
	}
}
func TestExactGPUCount(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "cpu", "host", "local:1", "CPU", 64000)
	addTestWorker(r, "gpu", "host", "local:2", "Vulkan0", 8192)
	req := exampleRequest("mixed")
	req.GPULayers = 18
	req.AllowCPU = true
	g, err := r.Reserve(req)
	if err != nil || len(g.Allocations) != 2 || g.Allocations[0].Device != "CPU" || g.Allocations[0].Layers != 18 || g.Allocations[1].Layers != 18 || !g.Allocations[1].Output || g.Args[7] != "18,19" {
		t.Fatal(g, err)
	}
	r.Release(req.ID)
	req.LayerMiB = 500
	if _, err = r.Reserve(req); !errors.Is(err, ErrCapacity) {
		t.Fatal("silent fallback", err)
	}
}

func TestContainerDirectOnly(t *testing.T) {
	r := NewRegistry(time.Minute)
	r.Update(Worker{ID: "gpu", Instance: "one", DirectOnly: true, Serve: "localhost:1234", RPC: "localhost:1234", Devices: []Device{{Name: "CUDA0", TotalMiB: 8000, FreeMiB: 8000}}})
	req := exampleRequest("direct")
	if _, err := r.Reserve(req); err == nil {
		t.Fatal("direct worker selected for RPC")
	}
	req.Target = "gpu"
	if _, err := r.Reserve(req); err != nil {
		t.Fatal(err)
	}
}
