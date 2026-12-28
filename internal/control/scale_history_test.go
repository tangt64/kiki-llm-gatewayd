package control

import (
	"os"
	"testing"
	"time"
)

func TestScaleHistoryRestoreAndExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	f := &ModelFleet{}
	f.scale.open(dir)
	r := scaleRecord{Model: "m", SHA256: "model-a", Context: 2048, Base: []string{"host/cpu"}, Added: "host/cpu", Result: comparison{From: 1, To: 2, Before: window{N: 4, RPS: 10, Units: 64}, After: window{N: 4, RPS: 8}}}
	f.scale.record(r, now)
	f.saveScale()
	var s scaleLog
	s.open(dir)
	if s.guard(r, 64, now)[r.Added] == "" {
		t.Fatal("missing restored penalty", s.failure)
	}
	for _, other := range []scaleRecord{
		{SHA256: "new", Context: r.Context, Base: r.Base},
		{SHA256: r.SHA256, Context: 4096, Base: r.Base},
		{SHA256: r.SHA256, Context: r.Context, Base: []string{"other/cpu"}},
	} {
		if len(s.guard(other, 64, now)) != 0 {
			t.Fatal("crossed model or device boundary")
		}
	}
	if len(s.guard(r, 81, now)) != 0 || len(s.guard(r, 64, now.Add(2*time.Hour))) == 0 {
		t.Fatal("unrelated penalty or expired hold bypassed probe")
	}
	r.Result.After.RPS = 12
	s.record(r, now.Add(time.Minute))
	if len(s.guard(r, 64, now.Add(time.Hour))) != 0 {
		t.Fatal("ignored newer positive comparison")
	}
	if err := os.WriteFile(s.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var corrupt scaleLog
	corrupt.open(dir)
	if corrupt.failure == "" || corrupt.path != "" || len(corrupt.records) != 0 {
		t.Fatal("corrupt file was trusted")
	}
}
func TestGuardRejectsAliasBeforeReservation(t *testing.T) {
	r := NewRegistry(time.Minute)
	add := func(id, host string) {
		r.Update(Worker{ID: id, HostID: host, RPC: id + ":1", Instance: id, Devices: []Device{{Name: "CPU", TotalMiB: 9000, FreeMiB: 9000}}})
	}
	add("a", "shared")
	add("b", "SHARED")
	req := exampleRequest("trial")
	req.AllowCPU = true
	guard := scaleGuard{"shared/cpu": "hold"}
	if _, err := r.reserveGuarded(req, nil, guard); err == nil || len(r.groups) != 0 {
		t.Fatal("reservation leaked", err)
	}
	add("z", "remote")
	g, err := r.reserveGuarded(req, nil, guard)
	if err != nil || len(g.Physical) != 1 || g.Physical[0] != "remote/cpu" {
		t.Fatal("alternative was not selected", g, err)
	}
}

func TestAdaptiveScaleDuration(t *testing.T) {
	now := time.Now()
	r := scaleRecord{Model: "m", SHA256: "sha", Context: 1024, Base: []string{"cpu"}, Added: "cpu", Result: comparison{From: 1, To: 2, Before: window{N: 4, RPS: 10, Service: 100, Units: 50}, After: window{N: 4, RPS: 9, Service: 105}}}
	for _, tc := range []struct {
		rate, delay float64
		want        time.Duration
	}{
		{9, 105, 30 * time.Minute}, {8, 100, 2 * time.Hour}, {6, 100, 6 * time.Hour}, {10, 150, 2 * time.Hour}, {10, 200, 6 * time.Hour},
	} {
		var s scaleLog
		x := r
		x.Result.After.RPS = tc.rate
		x.Result.After.Service = tc.delay
		s.record(x, now)
		if s.records[0].Until.Sub(now) != tc.want {
			t.Fatal(tc)
		}
	}
	var s scaleLog
	for i := 0; i < 12; i++ {
		at := now.Add(time.Duration(i) * time.Hour)
		s.record(r, at)
		if s.records[0].Until.Sub(at) != min(30*time.Minute<<i, maxScaleHold) {
			t.Fatal(i)
		}
	}
	s.record(r, now.Add(9*24*time.Hour))
	if s.records[0].Failures != 1 {
		t.Fatal("stale penalty")
	}
	ok := r
	ok.Result.After.RPS = 12
	s.record(ok, now.Add(10*24*time.Hour))
	s.record(r, now.Add(11*24*time.Hour))
	if s.records[0].Failures != 1 {
		t.Fatal("success did not reset streak")
	}
}

func TestScaleActionsAndRestart(t *testing.T) {
	dir := t.TempDir()
	m := &ModelManager{}
	m.publish(ModelStatus{State: "ready", Context: 1024, SHA256: "sha", Group: Group{Physical: []string{"cpu"}}})
	item := &fleetModel{manager: m, limit: make(chan struct{}, 1)}
	item.load.init(ModelRequest{ID: "m", Replicas: 1, MaxReplicas: 2})
	f := ModelFleet{models: map[string]*fleetModel{"m": item}}
	f.scale.open(dir)
	now := time.Now()
	r := scaleIdentity(item, 1)
	r.Model = "m"
	r.Added = "cpu"
	r.Result = comparison{From: 1, To: 2, Before: window{N: 4, RPS: 10, Units: 100}, After: window{N: 4, RPS: 6}}
	f.scale.record(r, now)
	item.limit <- struct{}{}
	if f.ScaleAction(now, "retest") == nil {
		t.Fatal("started with active request")
	}
	<-item.limit
	f.scale.records[0].Pending = true
	if f.ScaleAction(now, "retest") == nil || f.ScaleAction(now, "release") == nil {
		t.Fatal("accepted change during trial")
	}
	f.scale.records[0].Pending = false
	if f.ScaleAction(now, "release") != nil {
		t.Fatal("release failed")
	}
	if f.ScaleAction(now, "release") == nil {
		t.Fatal("duplicate release")
	}
	var restored scaleLog
	restored.open(dir)
	if len(restored.records) != 1 || restored.records[0].Released == nil || len(restored.guard(r, 100, now)) != 0 {
		t.Fatal("release lost on restart")
	}
	restored.record(r, now.Add(time.Minute))
	if restored.records[0].Failures != 2 || restored.records[0].Until.Sub(now.Add(time.Minute)) != 12*time.Hour {
		t.Fatal("release erased evidence")
	}
}

func TestProbeDecision(t *testing.T) {
	for _, rate := range []float64{5, 11} {
		f := &ModelFleet{}
		item := &fleetModel{}
		now := time.Now()
		r := scaleRecord{SHA256: "sha", Context: 1024, Base: []string{"host/cpu"}, Added: "host/cpu", Result: comparison{From: 1, To: 2, Before: window{N: 4, RPS: 10, Units: 100}, After: window{N: 4, RPS: 5}}}
		f.scale.record(r, now)
		old := f.scale.records[0]
		c := r.Result
		c.After.RPS = rate
		f.applyProbe(item, old, c, 100, now.Add(time.Minute))
		next := f.scale.records[0]
		held := len(f.scale.guard(r, 100, now.Add(time.Minute))) > 0
		if !next.Synthetic || held != (rate < 10) || f.scale.active(1, now.Add(time.Minute)) {
			t.Fatal(next)
		}
		if held && (next.Failures != 2 || !next.Until.After(*old.Until)) {
			t.Fatal("hold not extended")
		}
	}
}

func TestIdleProbeDeadlineAndRecovery(t *testing.T) {
	now := time.Now()
	manager := &ModelManager{}
	manager.publish(ModelStatus{State: "ready", Context: 1024, SHA256: "sha", Group: Group{Physical: []string{"host/cpu"}}})
	item := &fleetModel{manager: manager, limit: make(chan struct{}, 1)}
	item.load.init(ModelRequest{ID: "m", Replicas: 1, MaxReplicas: 2})
	other := &fleetModel{limit: make(chan struct{}, 1)}
	f := ModelFleet{models: map[string]*fleetModel{"m": item, "other": other}}
	r := scaleIdentity(item, 1)
	r.Added = "host/cpu"
	r.Model = "m"
	r.Result = comparison{From: 1, To: 2, Before: window{N: 8, RPS: 10, Service: 100, Units: 100}, After: window{N: 8, RPS: 5, Service: 200, Units: 100}}
	f.scale.record(r, now.Add(-6*time.Hour))
	r = f.scale.records[0]
	if !r.Until.Equal(now) || !f.scale.active(0, now) {
		t.Fatal("must wait for actual probe verdict")
	}
	item.load.last = now.Add(-10 * time.Second)
	if next, _ := f.probeSchedule(r, now); next == nil || !next.Equal(now.Add(10*time.Second)) {
		t.Fatal("wrong idle deadline")
	}
	ready := now.Add(idleWindow)
	other.limit <- struct{}{}
	if next, _ := f.probeSchedule(r, ready); next != nil {
		t.Fatal("ignored another model's active slot")
	}
	<-other.limit
	other.load.queue = []*ticket{{}}
	if next, _ := f.probeSchedule(r, ready); next != nil {
		t.Fatal("ignored queued request")
	}
	other.load.queue = nil
	if next, _ := f.probeSchedule(r, ready); next == nil || next.After(ready) {
		t.Fatal("idle trial not due")
	}
	retry := ready.Add(5 * time.Minute)
	r.RetryAt = &retry
	if next, _ := f.probeSchedule(r, ready); next == nil || !next.Equal(retry) {
		t.Fatal("failure backoff ignored")
	}
	r.AutoAttempt = true
	improved := r.Result
	improved.After.RPS = 12
	improved.After.Service = 90
	f.applyProbe(item, r, improved, 64, retry)
	if !f.scale.records[0].Automatic || f.scale.active(0, retry) || f.scale.active(1, retry) || len(f.scale.guard(r, 100, retry)) > 0 {
		t.Fatal("recovery did not release hold")
	}
}
