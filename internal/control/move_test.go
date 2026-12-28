package control

import (
	"context"
	"testing"
	"time"
)

func TestMovePreview(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "cpu", "h", "a:1", "CPU", 12000)
	addTestWorker(r, "gpu", "h", "a:2", "Vulkan0", 7000)
	req := exampleRequest("m")
	req.AllowCPU = true
	b := &BenchReport{File: req.Model}
	for _, gpu := range []int{0, 18, 36} {
		q := req
		q.GPULayers = gpu
		q.CPUOnly = gpu == 0
		g, err := r.Reserve(q)
		if err != nil {
			t.Fatal(err)
		}
		r.Release(q.ID)
		sample := BenchSample{Speed: float64(gpu + 1)}
		b.Rows = append(b.Rows, BenchRow{GPU: gpu, Status: "done", Placement: g.Allocations, Samples: []BenchSample{sample, sample, sample}})
	}
	g, err := r.reserve(req, b)
	if err != nil || gpuCount(g) != 36 {
		t.Fatal(g, err)
	}
	w := r.workers["gpu"]
	w.Devices[0].FreeMiB = 1210
	r.Update(w)
	for _, tc := range []struct {
		margin int64
		layers int
	}{{384, 36}, {2000, 18}, {6000, 0}} {
		r.headroom = tc.margin
		next, err := r.preview(g, b)
		if err != nil || gpuCount(next) != tc.layers {
			t.Fatal(next, err)
		}
		if len(r.Groups()) != 1 || gpuCount(r.Groups()[0]) != 36 || r.workers["gpu"].Devices[0].FreeMiB != 1210 {
			t.Fatal("preview changed live reservation or telemetry")
		}
	}
}

func TestMoveWaitCancelAndHistory(t *testing.T) {
	dir := t.TempDir()
	item := &fleetModel{move: moveState{loading: true}}
	f := &ModelFleet{reg: NewRegistry(time.Minute), models: map[string]*fleetModel{"m": item}, state: &modelIntent{root: dir}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, code := f.WaitInference(ctx, "m", ""); code != 503 {
		t.Fatal(code)
	}
	f.SetHeadroom(777)
	f.record("m", "완료", moveState{target: 18}, "ok")
	restored := &ModelFleet{reg: NewRegistry(time.Minute), state: &modelIntent{root: dir}}
	restored.loadMoves()
	log := restored.Moves()
	if log.Headroom != 777 || len(log.History) != 1 || log.History[0].To != 18 {
		t.Fatal(log)
	}
}

func TestPromotionKeepsInflightSlotAndPublicID(t *testing.T) {
	intent := &modelIntent{request: &ModelRequest{ID: "qwen"}}
	old := &ModelManager{address: "old", intent: intent}
	item := &fleetModel{publicID: "qwen", manager: old, address: "old", limit: make(chan struct{}, 1)}
	item.limit <- struct{}{}
	releaseOld := releaseSlot(item.limit)
	next := &ModelManager{address: "new", reservationID: "test/next"}
	next.publish(ModelStatus{State: "ready", Group: Group{Request: Request{ID: next.reservationID}}})
	item.promote(next)
	if item.retiring.manager != old || len(item.retiring.limit) != 1 || len(item.limit) != 0 || item.endpoint() != "new" || next.intent != intent || old.intent != nil {
		t.Fatal("incorrect promotion")
	}
	snapshot, ok := item.snapshot()
	if !ok || snapshot.Group.Request.ID != "qwen" || snapshot.Replicas[0].GroupID != "test/next" {
		t.Fatal(snapshot)
	}
	item.limit <- struct{}{}
	releaseOld()
	if len(item.limit) != 1 || len(item.retiring.limit) != 0 {
		t.Fatal("old request released new slot")
	}
	releaseSlot(item.limit)()
}

func TestShadowReservationFailureKeepsSource(t *testing.T) {
	reg := NewRegistry(time.Minute)
	addTestWorker(reg, "cpu", "h", "a:1", "CPU", 12000)
	q := exampleRequest("qwen")
	q.AllowCPU = true
	if _, err := reg.Reserve(q); err != nil {
		t.Fatal(err)
	}
	q.ID = "qwen/next"
	if _, err := reg.Reserve(q); err == nil {
		t.Fatal("worker was double booked")
	}
	if gs := reg.Groups(); len(gs) != 1 || gs[0].Request.ID != "qwen" {
		t.Fatal(gs)
	}
}
