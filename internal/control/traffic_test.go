package control

import (
	"context"
	"testing"
	"time"
)

func testTrafficRuntime(name string) *fleetModel {
	reg := NewRegistry(time.Minute)
	status := ModelStatus{State: "ready", Group: Group{State: "ready", Request: Request{ID: name}, Allocations: []Allocation{{WorkerID: name, Layers: 36}}}}
	reg.groups[name] = &status.Group
	m := &ModelManager{reg: reg, current: &status, runCtx: context.Background(), done: make(chan struct{})}
	m.session.Store(&modelSession{ctx: context.Background()})
	m.publish(status)
	item := &fleetModel{manager: m, address: name, limit: make(chan struct{}, 1)}
	item.load.init(ModelRequest{ID: "m", Replicas: 1, MaxReplicas: 3})
	return item
}

func TestQueuePerformanceAndSaturation(t *testing.T) {
	item := testTrafficRuntime("slow")
	item.extra = []*fleetModel{testTrafficRuntime("fast")}
	f := &ModelFleet{models: map[string]*fleetModel{"m": item}}
	now := time.Now()
	for name, d := range map[string]time.Duration{"slow": time.Second, "fast": time.Millisecond * 200} {
		w := item.load.worker(name + " 36층")
		w.Last = now
		item.load.finish(w, now, now, now.Add(d), true)
	}
	a, _, release, code := f.AcquireInference("m", "")
	if a != "fast" || code != 200 {
		t.Fatal(a, code)
	}
	b, _, second, code := f.AcquireInference("m", "")
	if b != "slow" || code != 200 {
		t.Fatal(b, code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, code = f.Dispatch(ctx, "m", ""); code != 503 || f.Traffic()[0].Canceled != 1 {
		t.Fatal(code)
	}
	for i := 0; i < queueLimit; i++ {
		item.load.queue = append(item.load.queue, &ticket{at: time.Now()})
	}
	if _, _, _, code = f.Dispatch(context.Background(), "m", ""); code != 429 || item.load.rejected != 1 {
		t.Fatal(code)
	}
	item.load.queue = nil
	release()
	second()
}

func TestQueueFIFO(t *testing.T) {
	item := testTrafficRuntime("one")
	f := &ModelFleet{models: map[string]*fleetModel{"m": item}}
	_, _, release, _ := f.AcquireInference("m", "")
	order := make(chan int, 4)
	for i := 0; i < 4; i++ {
		go func() {
			_, _, done, code := f.Dispatch(context.Background(), "m", "")
			if code != 200 {
				order <- -1
				return
			}
			order <- i
			done(true)
		}()
		until := time.Now().Add(time.Second)
		for f.Traffic()[0].Queued != i+1 {
			if time.Now().After(until) {
				t.Fatal("enqueue timeout")
			}
			time.Sleep(time.Millisecond)
		}
	}
	release()
	for i := 0; i < 4; i++ {
		select {
		case next := <-order:
			if next != i {
				t.Fatal(next, i)
			}
		case <-time.After(time.Second):
			t.Fatal("dispatch timeout")
		}
	}
}
