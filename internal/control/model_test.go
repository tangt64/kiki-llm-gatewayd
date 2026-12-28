package control

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStopWaitingModel(t *testing.T) {
	m := &ModelManager{reg: NewRegistry(time.Minute)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.session.Store(&modelSession{id: "waiting", ctx: ctx, cancel: cancel})
	m.publish(ModelStatus{State: "waiting", Group: Group{State: "released"}})
	if _, ok := m.ReadyContext(); ok {
		t.Fatal("waiting model accepted inference")
	}
	if err := m.Stop("another"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("wrong ID cancelled session")
	}
	if err := m.Stop("waiting"); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("retry context still active")
	}
	if _, ok := m.Status(); ok || m.session.Load() != nil {
		t.Fatal("stopped model retained")
	}
	if err := m.Stop("waiting"); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreWaitAndExplicitStop(t *testing.T) {
	root := t.TempDir()
	store, err := openModelIntent(root)
	if err != nil {
		t.Fatal(err)
	}
	req := ModelRequest{ID: "persisted", File: "model.gguf", Context: 128, AllowCPU: true, OverheadMiB: 512}
	if err := store.save(req); err != nil {
		t.Fatal(err)
	}
	if duplicate, err := openModelIntent(root); err == nil {
		duplicate.owner.Close()
		t.Fatal("duplicate state owner accepted")
	}
	if err := store.owner.Close(); err != nil {
		t.Fatal(err)
	}
	m := &ModelManager{reg: NewRegistry(time.Minute)}
	if err := m.Restore(root); err != nil {
		t.Fatal(err)
	}
	status, ok := m.Status()
	if !ok || !status.Restored || status.Group.Request.ID != req.ID || status.Context != req.Context {
		t.Fatalf("unexpected restored status: %#v", status)
	}
	if _, err := m.Start(context.Background(), req); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate start: %v", err)
	}
	if _, ok := m.ReadyContext(); ok {
		t.Fatal("waiting restore accepted inference")
	}
	if len(m.reg.Groups()) != 0 {
		t.Fatal("restored stale reservation")
	}
	m.Shutdown()
	m = &ModelManager{reg: NewRegistry(time.Minute)}
	if err := m.Restore(root); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Status(); !ok {
		t.Fatal("shutdown removed durable intent")
	}
	if err := m.Stop("other"); !errors.Is(err, ErrConflict) {
		t.Fatalf("wrong ID stop: %v", err)
	}
	if err := m.Stop(req.ID); err != nil {
		t.Fatal(err)
	}
	m.Shutdown()
	m = &ModelManager{reg: NewRegistry(time.Minute)}
	if err := m.Restore(root); err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown()
	if _, ok := m.Status(); ok {
		t.Fatal("explicitly stopped model restored")
	}
}

func TestStartupBudget(t *testing.T) {
	for size, want := range map[int64]time.Duration{0: 90 * time.Second, 5027783488: 289 * time.Second, 100 << 30: 10 * time.Minute} {
		if got := modelStartupBudget(size); got != want {
			t.Fatalf("%d bytes: %s", size, got)
		}
	}
}
