package control

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestFleetMigratesAndRestoresIndependentModels(t *testing.T) {
	root := t.TempDir()
	stateRoot := filepath.Join(root, "state")
	state, err := openModelIntent(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	one := ModelRequest{ID: "one", File: "one.gguf", Context: 128, AllowCPU: true, OverheadMiB: 512}
	if err = state.save(one); err != nil {
		t.Fatal(err)
	}
	_ = state.owner.Close()
	factory := func() *ModelFleet {
		f, err := NewModelFleet(NewRegistry(time.Minute), root, "unused", "127.0.0.1:8081", "key", nil, stateRoot)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := factory()
	if models := f.Statuses(); len(models) != 1 || models[0].Group.Request.ID != "one" {
		t.Fatalf("migration: %#v", models)
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "model.json")); !os.IsNotExist(err) {
		t.Fatalf("legacy file: %v", err)
	}
	f.Shutdown()
	two := one
	two.ID = "two"
	two.File = "two.gguf"
	second, err := openModelIntent(filepath.Join(stateRoot, "models", stateKey(two.ID)))
	if err != nil {
		t.Fatal(err)
	}
	if err = second.save(two); err != nil {
		t.Fatal(err)
	}
	_ = second.owner.Close()
	f = factory()
	if len(f.Statuses()) != 2 || f.models["one"].address == f.models["two"].address {
		t.Fatal("models not independently restored")
	}
	if err = f.Stop("one"); err != nil {
		t.Fatal(err)
	}
	if models := f.Statuses(); len(models) != 1 || models[0].Group.Request.ID != "two" {
		t.Fatalf("stop affected second model: %#v", models)
	}
	f.Shutdown()
	f = factory()
	defer f.Shutdown()
	if models := f.Statuses(); len(models) != 1 || models[0].Group.Request.ID != "two" {
		t.Fatalf("unexpected restart: %#v", models)
	}
}

func TestReplicaCeiling(t *testing.T) {
	req := ModelRequest{ID: "service", File: "model.gguf", Context: 2048, Replicas: 100}
	if !validModelRequest(req) {
		t.Fatal("100 replicas rejected")
	}
	req.Replicas++
	if validModelRequest(req) {
		t.Fatal("101 replicas accepted")
	}
}

func TestHundredWorkerReservation(t *testing.T) {
	reg := NewRegistry(time.Minute)
	for i := 0; i < 100; i++ {
		name := "worker-" + strconv.Itoa(i)
		addTestWorker(reg, name, name, name+":50052", "CUDA0", 8192)
	}
	assigned := map[string]bool{}
	for i := 0; i < 100; i++ {
		g, err := reg.Reserve(exampleRequest("replica-" + strconv.Itoa(i)))
		if err != nil || len(g.Allocations) != 1 || assigned[g.Allocations[0].WorkerID] {
			t.Fatalf("reservation %d: %v %+v", i, err, g)
		}
		assigned[g.Allocations[0].WorkerID] = true
	}
	if _, err := reg.Reserve(exampleRequest("overflow")); err == nil {
		t.Fatal("overbooked workers")
	}
}
