package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

// Called with f.mu held. The operation lock keeps moves and autoscaling away
// from the measured placement. Inference arrival cancels the probe.
func (f *ModelFleet) beginProbe(item *fleetModel, r *scaleRecord, now time.Time, automatic bool) error {
	if item == nil || item.stopping || item.preparing || item.retiring != nil || item.move.count != 0 || f.closed || f.benchmarking || item.load.phase != "" || item.load.request.MaxReplicas < r.Result.To || len(item.extra)+1 != r.Result.From || !r.matches(scaleIdentity(item, r.Result.From)) {
		return errors.New("같은 구성의 실행 모델과 증설 가능한 슬롯이 필요합니다")
	}
	for _, m := range f.models {
		if m.load.probeCancel != nil {
			return errors.New("다른 재시험이 진행 중입니다")
		}
	}
	for _, run := range item.runtimes() {
		if len(run.limit) > 0 || len(item.load.queue) > 0 || run.manager.target != "" {
			return errors.New("유휴 RPC 모델에서 재시험하세요")
		}
	}
	if !item.op.TryLock() {
		return errors.New("모델 변경 작업이 진행 중입니다")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	l := &item.load
	l.probeCancel = cancel
	r.AutoAttempt = automatic
	r.RetryAt = nil
	if automatic {
		f.idleProbe = cancel
	}
	r.Retest = &now
	r.Attempted = &now
	r.Pending = true
	r.Probe = "기준 복제본 측정 중"
	l.phase = r.Probe
	if automatic {
		l.event("기한 만료 · 유휴 재시험 시작 · " + r.Added)
	} else {
		l.event("자동 부하 재시험 시작 · " + r.Added)
	}
	go f.runProbe(ctx, cancel, item, *r)
	return nil
}

func (f *ModelFleet) runProbe(ctx context.Context, cancel context.CancelFunc, item *fleetModel, r scaleRecord) {
	defer item.op.Unlock()
	defer cancel()
	if r.AutoAttempt {
		f.saveScale()
	}
	before := item.runtimes()
	// Use the bounded standard benchmark, including for short-context models.
	tokens := max(1, min(64, r.Context-64, int(r.Result.Before.Units)))
	n := max(2*evidence, len(before)+1)
	progress := func(message string) {
		f.mu.Lock()
		defer f.mu.Unlock()
		item.load.phase = message
		for i := range f.scale.records {
			if f.scale.records[i].At.Equal(r.At) {
				f.scale.records[i].Probe = message
			}
		}
	}
	result, err := f.probePair(ctx, item, before, r, tokens, n, progress)
	f.mu.Lock()
	l := &item.load
	l.phase = ""
	l.probeCancel = nil
	if r.AutoAttempt {
		f.idleProbe = nil
	}
	if ctx.Err() != nil || item.stopping || f.closed || !r.matches(scaleIdentity(item, len(before))) {
		err = errors.New("서비스 요청 또는 상태 변경으로 중단")
	}
	message := "재시험 실패 · 기존 보류 유지"
	if err == nil {
		message = f.applyProbe(item, r, result, tokens, time.Now())
	} else {
		message += " · " + err.Error()
	}
	for i := range f.scale.records {
		entry := &f.scale.records[i]
		if entry.At.Equal(r.At) {
			entry.Pending = false
			entry.Probe = message
			if err != nil && entry.Until != nil && !time.Now().Before(*entry.Until) {
				retry := time.Now().Add(5 * time.Minute)
				if ctx.Err() == context.Canceled {
					retry = time.Now().Add(idleWindow)
				}
				entry.RetryAt = &retry
			}
		}
	}
	l.event(message)
	l.last = time.Now()
	f.mu.Unlock()
	f.saveScale()
}

// A temporary manager has no saved intent and never receives client traffic.
func (f *ModelFleet) probePair(ctx context.Context, item *fleetModel, runs []*fleetModel, r scaleRecord, tokens, n int, progress func(string)) (comparison, error) {
	c := comparison{From: len(runs), To: len(runs) + 1, Shared: r.Result.Shared}
	measureBatch := func(batch []*fleetModel) (window, error) {
		return f.probeBatch(ctx, item, batch, r.Model, tokens, n, r.Result.Before.Units)
	}
	var err error
	c.Before, err = measureBatch(runs)
	if err != nil {
		return c, err
	}
	progress("시험 복제본 적재 중")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return c, err
	}
	addr := listener.Addr().String()
	listener.Close()
	m, err := NewModelManager(f.reg, f.root, f.executable, addr, f.key, f.cache)
	if err != nil {
		return c, err
	}
	defer m.Shutdown()
	m.profilePath = item.manager.profilePath
	m.scaleTarget = r.Added
	m.reservationID = stateKey(r.Model) + "/probe"
	st, err := m.Start(ctx, item.load.request)
	if err != nil {
		return c, err
	}
	if st.SHA256 != r.SHA256 || scaleDevices(st.Group.Physical) != r.Added {
		return c, errors.New("시험 구성 불일치")
	}
	progress("증설 후 처리량과 지연 측정 중")
	trial := &fleetModel{manager: m, address: addr, limit: make(chan struct{}, 1)}
	c.After, err = measureBatch(append(runs, trial))
	return c, err
}

// Run the same batch on both placements. Every replica warms once before timing.
func (f *ModelFleet) probeBatch(parent context.Context, item *fleetModel, runs []*fleetModel, id string, tokens, n int, units float64) (window, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	task := func(run *fleetModel, budget int) error {
		f.mu.Lock()
		if ctx.Err() != nil || item.stopping || len(item.load.queue) > 0 || len(run.limit) > 0 {
			f.mu.Unlock()
			return errors.New("일반 요청 우선")
		}
		run.limit <- struct{}{}
		f.mu.Unlock()
		defer func() { f.mu.Lock(); <-run.limit; item.load.signal(); f.mu.Unlock() }()
		live, ok := run.manager.ReadyContext()
		if !ok {
			return errors.New("워커 연결 확인 필요")
		}
		stop := context.AfterFunc(live, cancel)
		defer stop()
		_, err := measureTokens(ctx, run.address, f.key, id, budget)
		if err == nil && live.Err() != nil {
			return errors.New("측정 중 워커 변경")
		}
		return err
	}
	rows := make([]observation, n)
	for _, warm := range []bool{true, false} {
		start := time.Now()
		var wg sync.WaitGroup
		var once sync.Once
		var first error
		for index, run := range runs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := index; i < n; i += len(runs) {
					budget := tokens
					if warm {
						budget = min(tokens, 8)
					}
					t := time.Now()
					if err := task(run, budget); err != nil {
						once.Do(func() { first = err; cancel() })
						return
					}
					if warm {
						return
					}
					end := time.Now()
					rows[i] = observation{t, end, float64(end.Sub(t)) / 1e6, float64(end.Sub(start)) / 1e6, units, run.address}
				}
			}()
		}
		wg.Wait()
		if first != nil {
			return window{}, first
		}
	}
	return summarize(rows), nil
}

func (f *ModelFleet) applyProbe(item *fleetModel, source scaleRecord, c comparison, tokens int, now time.Time) string {
	if compare(c) {
		c.Verdict = "재시험 저하 · 보류 연장"
	} else {
		c.Verdict = "재시험 통과 · 보류 자동 해제"
	}
	next := scaleRecord{Model: source.Model, Context: source.Context, SHA256: source.SHA256, Base: source.Base, Added: source.Added, Result: c, Tokens: tokens, Synthetic: true, Automatic: source.AutoAttempt}
	f.scale.record(next, now)
	latest := &f.scale.records[0]
	if latest.Until != nil && source.Until != nil && latest.Until.Before(*source.Until) {
		// A milder repeat must not shorten an existing hold.
		until := now.Add(min(maxScaleHold, source.Until.Sub(source.At)*2))
		latest.Until = &until
	}
	item.load.eval.result = c
	item.load.eval.recent = nil
	item.load.retry = time.Time{}
	return fmt.Sprintf("%s · %.3f → %.3f건/초", c.Verdict, c.Before.RPS, c.After.RPS)
}
