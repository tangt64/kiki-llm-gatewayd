package control

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestChooseCoordinator(t *testing.T) {
	r := &Registry{}
	a := []Allocation{{HostID: "a", Layers: 4}, {HostID: "b", Layers: 6}, {HostID: "a", Layers: 3}}
	r.CoordinatorRoute("outside", "other", "secret")
	check := func(want string) {
		t.Helper()
		got, _ := r.chooseCoordinator(a)
		if got != want {
			t.Fatalf("coordinator %q want %q", got, want)
		}
	}
	check("")
	r.CoordinatorRoute("b", "b", "s")
	check("b")
	r.CoordinatorRoute("a", "a", "s")
	check("a")
	a[2].Layers = 2
	check("a")
	r.CoordinatorRoute("a", "", "")
	check("b")
}

func TestPrefetchAdmission(t *testing.T) {
	f, err := NewModelFleet(NewRegistry(time.Minute), t.TempDir(), "", "127.0.0.1:8000", "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Shutdown()
	req := PrefetchRequest{Host: "test", File: "../m.gguf"}
	ctx := context.Background()
	if _, err = f.Prefetch(ctx, req); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	f.reg.CoordinatorRoute("test", "127.0.0.1:1", "secret")
	if _, err = f.Prefetch(ctx, req); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	f.prefetchMu.Lock()
	defer f.prefetchMu.Unlock()
	if _, err = f.Prefetch(ctx, req); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestGPURecovery(t *testing.T) {
	s := modelSession{}
	split := []Allocation{{Device: "CPU"}, {Device: "CUDA0"}}
	if s.gpuRecovery(split) {
		t.Fatal("initial load must warm up")
	}
	s.served = true
	if s.gpuRecovery(split[:1]) || s.gpuRecovery(nil) || !s.gpuRecovery(split) {
		t.Fatal("incorrect GPU recovery classification")
	}
}
