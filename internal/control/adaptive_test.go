package control

import (
	"errors"
	"testing"
	"time"
)

func TestPhysicalAliases(t *testing.T) {
	r := NewRegistry(time.Minute)
	add := func(id, device, uuid string) {
		r.Update(Worker{ID: id, HostID: "shared", Instance: id, RPC: id + ":1", Devices: []Device{{Name: device, PhysicalID: uuid, TotalMiB: 9000, FreeMiB: 9000}}})
	}
	add("a", "CUDA0", "GPU-A")
	add("b", "Vulkan0", "gpu-a")
	add("c", "CPU", "")
	add("d", "CPU", "")
	f := &ModelFleet{reg: r}
	hw := f.Hardware()
	if len(hw["shared/gpu/gpu-a"]) != 2 || len(hw["shared/cpu"]) != 2 {
		t.Fatal(hw)
	}
	if _, err := r.Reserve(exampleRequest("first")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reserve(exampleRequest("second")); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	add("e", "Vulkan1", "GPU-B")
	if _, err := r.Reserve(exampleRequest("second")); err != nil {
		t.Fatal(err)
	}
}
func TestAdaptiveCompare(t *testing.T) {
	base := window{N: 4, RPS: 10, Service: 100, Units: 20}
	for _, tc := range []struct {
		rate, delay float64
		bad         bool
	}{{9, 100, true}, {10, 126, true}, {12, 150, false}, {10, 110, false}} {
		if compare(comparison{Before: base, After: window{RPS: tc.rate, Service: tc.delay}}) != tc.bad {
			t.Fatal(tc)
		}
	}
	l := traffic{}
	l.eval.checking = true
	l.eval.result.Before = base
	now := time.Now()
	for i := 0; i < 4; i++ {
		start := now.Add(time.Duration(i) * time.Second)
		l.observe(observation{start, start.Add(time.Second), 1000, 1500, 20, []string{"A", "B"}[i%2]})
		if i < 3 && l.eval.rollback {
			t.Fatal("early rollback")
		}
	}
	if !l.eval.rollback || l.eval.checking {
		t.Fatal(l.eval)
	}
}
func TestAdaptiveLengthRanking(t *testing.T) {
	short := estimateRequest([]byte(`{"messages":[{"content":"hey"}],"max_tokens":8}`))
	long := estimateRequest([]byte(`{"messages":[{"content":"hey"}],"max_completion_tokens":512}`))
	a, b := &workerPerf{}, &workerPerf{}
	a.learn(short, 30)
	a.learn(long, 1200)
	b.learn(short, 70)
	b.learn(long, 750)
	if a.estimate(short) >= b.estimate(short) || a.estimate(long) <= b.estimate(long) {
		t.Fatal(short, long)
	}
}
