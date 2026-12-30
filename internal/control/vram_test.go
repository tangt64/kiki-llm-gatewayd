package control

import (
	"errors"
	"testing"
	"time"
)

func TestVRAMReservations(t *testing.T) {
	r := NewRegistry(time.Minute)
	r.headroom = 384
	addTestWorker(r, "cpu", "h", "a:1", "CPU", 4600)
	card := Device{Name: "CUDA0", PhysicalID: "GPU-A", TotalMiB: 8192, FreeMiB: 6000, VRAM: &VRAMSample{Source: "nvidia-smi", HostMiB: 3200, BackendMiB: 6000}}
	w := Worker{Managed: true, ID: "gpu", HostID: "h", RPC: "a:2", Devices: []Device{card}}
	r.Update(w)
	n := Node{HostID: "h", Free: 8000, Seen: time.Now(), Managed: []ManagedWorker{{ID: "gpu", Device: "CUDA0", Running: true, PhysicalID: "GPU-A"}}, GPUs: []Device{{PhysicalID: "GPU-A", Description: "CUDA0", TotalMiB: 8192, FreeMiB: 2600}}}
	r.nodes = map[string]Node{"h": n}
	q := Request{ID: "q", Model: "q.gguf", AllowCPU: true, Layers: 36, LayerMiB: 121, OutputMiB: 487, OverheadMiB: 512}
	check := func(layers int, limit int64) {
		t.Helper()
		g, err := r.Reserve(q)
		if err != nil || gpuCount(g) != layers || len(g.VRAM) != 1 || g.VRAM[0].BudgetMiB != limit || g.VRAM[0].ReservedMiB > limit || !g.Allocations[len(g.Allocations)-1].Output {
			t.Fatal(g, err)
		}
		if _, err = r.Reserve(Request{ID: "busy", Model: "q", Layers: 1, LayerMiB: 1, OutputMiB: 1}); !errors.Is(err, ErrCapacity) {
			t.Fatal("double reservation", err)
		}
		r.Release(q.ID)
	}
	check(10, 2216)
	q.GPULayers = 11
	if _, err := r.Reserve(q); !errors.Is(err, ErrCapacity) {
		t.Fatal("overcommit", err)
	}
	q.GPULayers = 0
	n.GPUs[0].FreeMiB = 5000
	check(15, 2816)
	n.GPUs[0].PhysicalID = "GPU-X"
	if _, err := r.Reserve(q); !errors.Is(err, ErrCapacity) {
		t.Fatal("wrong GPU", err)
	}
	n.GPUs[0].PhysicalID = "GPU-A"
	n.VRAMLimit = 2000
	r.nodes["h"] = n
	check(8, 2000)
	r.policies = map[string]WorkerPolicy{policyKey("h", ManagedWorker{ID: "gpu"}): {Excluded: true}}
	if _, err := r.Reserve(q); !errors.Is(err, ErrCapacity) {
		t.Fatal("lost legacy exclusion", err)
	}
	r.policies = nil
	card.VRAM = &VRAMSample{Source: "unavailable", HostMiB: -1, BackendMiB: 6000}
	w.Devices = []Device{card}
	r.Update(w)
	if _, err := r.Reserve(q); !errors.Is(err, ErrCapacity) {
		t.Fatal("accepted unavailable GPU", err)
	}
}
func TestVRAMHostAliases(t *testing.T) {
	r := NewRegistry(time.Minute)
	for i, id := range []string{"one", "two"} {
		r.Update(Worker{ID: id, HostID: id, RPC: id, Devices: []Device{{PhysicalID: "GPU-a", Name: "CUDA0", TotalMiB: 8000, FreeMiB: []int64{8000, 2000}[i]}}})
	}
	q := Request{ID: "a", Model: "a", Layers: 2, LayerMiB: 1000, OutputMiB: 100}
	if _, e := r.Reserve(q); !errors.Is(e, ErrCapacity) {
		t.Fatal("ignored smaller report", e)
	}
	q.Layers = 1
	if _, e := r.Reserve(q); e != nil {
		t.Fatal(e)
	}
	q.ID = "b"
	if _, e := r.Reserve(q); !errors.Is(e, ErrCapacity) {
		t.Fatal("same device twice", e)
	}
}
