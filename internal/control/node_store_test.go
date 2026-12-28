package control

import (
	"net/http"
	"testing"
	"time"
)

func TestNodePolicyRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() *Registry {
		r := NewRegistry(time.Minute)
		r.RegisterNodes(http.NewServeMux(), "token", time.Now)
		if err := r.LoadPolicies(dir); err != nil {
			t.Fatal(err)
		}
		r.nodes["host"] = Node{HostID: "host", Threads: 16, Managed: []ManagedWorker{{ID: "cpu", Device: "CPU"}, {ID: "gpu", Device: "Vulkan0", PhysicalID: "gpu-1"}}}
		return r
	}
	r := open()
	if r.setPolicyLocked("host", "gpu", "exclude") != 204 || r.setPolicyLocked("host", "cpu", "stop") != 204 {
		t.Fatal("control failed")
	}
	if r.changePolicyLocked("host", "cpu", "configure", WorkerPolicy{Threads: 17}) != 400 {
		t.Fatal("invalid thread count accepted")
	}
	if r.changePolicyLocked("host", "cpu", "configure", WorkerPolicy{Threads: 2, Limit: 2048}) != 204 {
		t.Fatal("configure failed")
	}
	r = open()
	slots := r.nodeViewLocked(r.nodes["host"]).Managed
	if !slots[1].Excluded || !slots[0].Stopped || slots[0].Threads != 2 || slots[0].Limit != 2048 {
		t.Fatal(slots)
	}
}
