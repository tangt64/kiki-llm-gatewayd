package control

import (
	"net/http"
	"testing"
	"time"
)

func TestManagedBudgets(t *testing.T) {
	r := NewRegistry(time.Minute)
	r.RegisterNodes(http.NewServeMux(), "admin", time.Now)
	n := Node{HostID: "Host", Free: 9000, RAMLimit: 1000, VRAMLimit: 512, Seen: time.Now()}
	for _, s := range []ManagedWorker{{Device: "CPU", ID: "a", Running: true}, {Device: "CPU", ID: "b", Running: true}, {Device: "Vulkan0", ID: "c", Running: true}} {
		n.Managed = append(n.Managed, s)
		r.Update(Worker{Managed: true, ID: s.ID, RPC: s.ID, HostID: "HOST", Devices: []Device{{Name: s.Device, TotalMiB: 10000, FreeMiB: 9000}}})
	}
	a := Request{ID: "a", Model: "A", CPUOnly: true, AllowCPU: true, Layers: 1, LayerMiB: 600, OutputMiB: 1}
	if _, err := r.Reserve(a); err == nil {
		t.Fatal("missing node")
	}
	r.nodes["host"] = n
	if _, err := r.Reserve(a); err != nil {
		t.Fatal(err)
	}
	a.ID = "b"
	a.LayerMiB = 399
	if _, err := r.Reserve(a); err == nil {
		t.Fatal("over shared budget")
	}
	a.LayerMiB--
	if _, err := r.Reserve(a); err != nil {
		t.Fatal(err)
	}
	g := Request{ID: "gpu", Model: "B", Layers: 1, LayerMiB: 512, OutputMiB: 1}
	if _, err := r.Reserve(g); err == nil {
		t.Fatal("over VRAM budget")
	}
	if got := r.nodeCapacityLocked(r.workers["c"], 700, 384); got != 316 {
		t.Fatal(got)
	}
	if got := r.nodeCapacityLocked(r.workers["c"], 1000, 384); got != 512 {
		t.Fatal(got)
	}
	g.LayerMiB--
	if _, err := r.Reserve(g); err != nil {
		t.Fatal(err)
	}
	v := r.nodeViewLocked(n)
	if v.RAMReserved != 1000 || v.VRAMReserved != 512 || r.setPolicyLocked("host", "c", "exclude") != 409 {
		t.Fatal(v)
	}
	r.Release("gpu")
	if r.setPolicyLocked("host", "c", "exclude") != 204 || r.nodeViewLocked(n).VRAMReserved != 0 {
		t.Fatal("release")
	}
	if _, err := r.Reserve(g); err == nil {
		t.Fatal("excluded GPU scheduled")
	}
	if r.setPolicyLocked("host", "c", "allow") != 204 {
		t.Fatal("allow")
	}
	if _, err := r.Reserve(g); err != nil {
		t.Fatal(err)
	}
}
