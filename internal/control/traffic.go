package control

import (
	"context"
	"fmt"
	"net"
	"sort"
	"time"
)

const queueLimit = 64
const queueTimeout = 90 * time.Second
const idleWindow = 20 * time.Second

type ticket struct {
	wake chan struct{}
	at   time.Time
}
type workerPerf struct {
	digest    string
	cost      [3]float64
	general   float64
	Route     string    `json:"route"`
	EWMA      float64   `json:"ewma_ms"`
	Completed int       `json:"completed"`
	Failed    int       `json:"failed"`
	Status    string    `json:"status"`
	Last      time.Time `json:"last"`
}
type scaleEvent struct {
	At     time.Time `json:"at"`
	Detail string    `json:"detail"`
}
type traffic struct {
	probeCancel                                 context.CancelFunc
	trial                                       scaleRecord
	eval                                        evaluation
	request                                     ModelRequest
	queue                                       []*ticket
	workers                                     map[string]*workerPerf
	history                                     []scaleEvent
	phase                                       string
	retry, last                                 time.Time
	completed, failed, rejected, canceled, peak int
	latency, wait                               []float64
	times                                       [31]struct {
		sec int64
		n   int
	}
}

func (l *traffic) init(req ModelRequest) {
	l.request = req
	l.request.Replicas = max(1, req.Replicas)
	l.request.MaxReplicas = max(req.MaxReplicas, l.request.Replicas)
	l.workers = make(map[string]*workerPerf)
	l.last = time.Now()
}
func (l *traffic) signal() {
	if len(l.queue) > 0 {
		select {
		case l.queue[0].wake <- struct{}{}:
		default:
		}
	}
}
func (l *traffic) remove(q *ticket) {
	for i, w := range l.queue {
		if q == w {
			l.queue = append(l.queue[:i], l.queue[i+1:]...)
			break
		}
	}
	l.signal()
}
func (l *traffic) event(detail string) {
	l.history = append([]scaleEvent{{time.Now(), detail}}, l.history...)
	if len(l.history) > 20 {
		l.history = l.history[:20]
	}
}
func (l *traffic) worker(name string) *workerPerf {
	if l.workers == nil {
		l.workers = map[string]*workerPerf{}
	}
	if l.workers[name] == nil {
		l.workers[name] = &workerPerf{Route: name}
	}
	return l.workers[name]
}
func sampleLast(values []float64, n float64) []float64 {
	if len(values) >= 200 {
		values = values[1:]
	}
	return append(values, n)
}
func (l *traffic) finish(w *workerPerf, arrival, start, end time.Time, ok bool) {
	l.last = end
	defer l.signal()
	if !ok {
		l.failed++
		w.Failed++
		return
	}
	elapsed := float64(end.Sub(start)) / float64(time.Millisecond)
	if w.Completed == 0 {
		w.EWMA = elapsed
	} else {
		w.EWMA = .75*w.EWMA + .25*elapsed
	}
	w.Completed++
	l.completed++
	l.latency = sampleLast(l.latency, float64(end.Sub(arrival))/float64(time.Millisecond))
	l.wait = sampleLast(l.wait, float64(start.Sub(arrival))/float64(time.Millisecond))
	sec := end.Unix()
	b := &l.times[sec%31]
	if b.sec != sec {
		b.sec = sec
		b.n = 0
	}
	b.n++
}

// Only the head may take a slot. A release signals the next ticket immediately.
func (f *ModelFleet) Dispatch(ctx context.Context, id, exclude string, body ...[]byte) (string, context.Context, func(bool), int) {
	return f.DispatchMeasured(ctx, id, exclude, nil, body...)
}

type training struct {
	usage *Usage
	saved *performanceProfile
}

func (f *ModelFleet) DispatchMeasured(ctx context.Context, id, exclude string, usage *Usage, body ...[]byte) (string, context.Context, func(bool), int) {
	t := &training{usage: usage}
	size := demand{1, 128}
	if len(body) > 0 {
		size = estimateRequest(body[0])
	}
	q := &ticket{make(chan struct{}, 1), time.Now()}
	f.mu.Lock()
	item := f.models[id]
	if item == nil {
		f.mu.Unlock()
		return "", nil, nil, 404
	}
	l := &item.load
	if f.idleProbe != nil {
		f.idleProbe()
	}
	if l.probeCancel != nil {
		l.probeCancel()
	}
	if len(l.queue) >= queueLimit {
		l.rejected++
		f.mu.Unlock()
		return "", nil, nil, 429
	}
	l.queue = append(l.queue, q)
	deadline := q.at.Add(queueTimeout)
	for {
		code := 429
		if ctx.Err() != nil || f.models[id] != item || f.closed || item.stopping || time.Now().After(deadline) {
			l.remove(q)
			if ctx.Err() != nil {
				l.canceled++
				code = 503
			} else if item.stopping || f.closed || f.models[id] != item {
				code = 503
			} else {
				l.rejected++
			}
			f.mu.Unlock()
			return "", nil, nil, code
		}
		if l.queue[0] == q {
			addr, run, done, status := item.take(q.at, exclude, size, t)
			if status == 200 {
				l.remove(q)
				f.mu.Unlock()
				return addr, run, func(success bool) {
					f.mu.Lock()
					checking := l.eval.checking
					done(success && ctx.Err() == nil && run.Err() == nil)
					save := checking && !l.eval.checking && f.finishScale(item)
					f.mu.Unlock()
					if save {
						f.saveScale()
					}
					if t.saved != nil {
						f.profiles.save(*t.saved)
					}
				}, 200
			}
			if status == 503 && !item.preparing && !item.move.loading && item.retiring == nil && item.move.count == 0 {
				l.remove(q)
				f.mu.Unlock()
				return "", nil, nil, 503
			}
		}
		l.peak = max(l.peak, len(l.queue))
		f.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-q.wake:
		case <-time.After(200 * time.Millisecond):
		}
		f.mu.Lock()
	}
}
func (f *ModelFleet) WaitInference(ctx context.Context, id, exclude string) (string, context.Context, func(), int) {
	a, c, done, code := f.Dispatch(ctx, id, exclude)
	if done == nil {
		return a, c, nil, code
	}
	return a, c, func() { done(true) }, code
}
func (f *ModelFleet) AcquireInference(id, exclude string) (string, context.Context, func(), int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := f.models[id]
	if item == nil {
		return "", nil, nil, 404
	}
	if item.stopping || f.closed {
		return "", nil, nil, 503
	}
	if f.idleProbe != nil {
		f.idleProbe()
	}
	if item.load.probeCancel != nil {
		item.load.probeCancel()
	}
	if len(item.load.queue) > 0 {
		return "", nil, nil, 429
	}
	a, c, done, code := item.take(time.Now(), exclude, demand{1, 128}, nil)
	if done == nil {
		return a, c, nil, code
	}
	return a, c, func() { f.mu.Lock(); defer f.mu.Unlock(); done(true) }, code
}
func (w *workerPerf) score(now time.Time) float64 {
	if w.Completed == 0 || now.Sub(w.Last) > 30*time.Second {
		return 0
	}
	return w.EWMA
}
func (item *fleetModel) take(arrival time.Time, exclude string, size demand, t *training) (string, context.Context, func(bool), int) {
	if item.move.loading {
		return "", nil, nil, 503
	}
	candidates := item.runtimes()
	var chosen *fleetModel
	var run context.Context
	var perf *workerPerf
	var profile *performanceProfile
	var forecast prediction
	var baseline float64
	now := time.Now()
	code := 503
	index := 0
	hint := guidance{Input: size.Input, Output: size.Output}
	best := 0.0
	for offset := range candidates {
		i := (item.next + offset) % len(candidates)
		r := candidates[i]
		if item.load.eval.rollback && i == len(candidates)-1 {
			continue
		}
		if r.endpoint() == exclude {
			continue
		}
		if len(r.limit) > 0 {
			code = 429
			continue
		}
		ctx, ok := r.manager.ReadyContext()
		if !ok {
			continue
		}
		s, _ := r.manager.Status()
		w := item.load.worker(routeName(s))
		if w.digest != s.SHA256 {
			*w = workerPerf{Route: w.Route, digest: s.SHA256}
		}
		p := item.profile(s)
		pred := p.predict(size)
		if p != nil && w.general == 0 {
			for _, x := range p.Samples {
				w.learn(demand{x.InputGuess, x.Budget}, x.Millis)
			}
		}
		old := w.estimate(size)
		estimated := old
		if pred.Millis > 0 {
			estimated = pred.Millis
		}
		score := estimated
		if w.score(now) == 0 && pred.Millis == 0 {
			score = 0
		}
		hint.Candidates = append(hint.Candidates, fmt.Sprintf("%s %.2f초", w.Route, estimated/1000))
		if chosen == nil || score < best {
			best = score
			chosen = r
			perf = w
			profile = p
			forecast = pred
			baseline = old
			run = ctx
			index = i
		}
	}
	if chosen == nil {
		return "", nil, nil, code
	}
	hint.Route = perf.Route
	hint.Estimate = baseline
	if forecast.Millis > 0 {
		hint.Estimate = forecast.Millis
		hint.PredictedInput = forecast.Input
		hint.PredictedOutput = forecast.Output
		hint.Learned = profile.Count
	}
	hint.Reason = "유휴 경로 중 예상 완료가 가장 빠름"
	if best == 0 {
		hint.Reason = "미측정 또는 30초 이상 유휴 경로 재측정"
	} else if len(hint.Candidates) == 1 {
		hint.Reason = "현재 예약 가능한 유일한 경로"
	}
	item.load.eval.route = hint
	chosen.limit <- struct{}{}
	release := releaseSlot(chosen.limit)
	item.next = (index + 1) % len(candidates)
	chosen.requests++
	perf.Last = now
	return chosen.endpoint(), run, func(success bool) {
		release()
		end := time.Now()
		item.load.finish(perf, arrival, now, end, success)
		if success {
			ms := float64(end.Sub(now)) / 1e6
			if t != nil && t.usage != nil && profile != nil {
				t.saved = item.profiles.learn(profile, profileSample{Input: t.usage.Input, Output: t.usage.Output, InputGuess: size.Input, Budget: size.Output, Millis: ms, Prediction: forecast.Millis, Baseline: baseline})
			}
			perf.learn(size, ms)
			item.load.observe(observation{now, end, ms, float64(end.Sub(arrival)) / 1e6, size.units(), perf.Route})
		}
	}, 200
}

type trafficView struct {
	Comparison                                                                    comparison
	Routing                                                                       guidance
	Baseline                                                                      int
	ID, Phase                                                                     string
	Min, Max, Replicas, Busy, Queued, Peak, Completed, Rejected, Canceled, Failed int
	RPS, Wait, P95, Oldest                                                        float64
	Workers                                                                       []workerPerf
	Events                                                                        []scaleEvent
}

func (f *ModelFleet) Traffic() []trafficView {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	var views []trafficView
	for id, item := range f.models {
		l := &item.load
		v := trafficView{Comparison: l.eval.result, Routing: l.eval.route, Baseline: len(l.eval.recent), ID: id, Phase: l.phase, Min: l.request.Replicas, Max: l.request.MaxReplicas, Replicas: 1 + len(item.extra), Queued: len(l.queue), Peak: l.peak, Completed: l.completed, Rejected: l.rejected, Canceled: l.canceled, Failed: l.failed, Events: append([]scaleEvent(nil), l.history...)}
		if len(l.queue) > 0 {
			v.Oldest = now.Sub(l.queue[0].at).Seconds()
		}
		for _, b := range l.times {
			if now.Unix()-b.sec < 30 {
				v.RPS += float64(b.n) / 30
			}
		}
		if n := len(l.latency); n > 0 {
			sorted := append([]float64(nil), l.latency...)
			sort.Float64s(sorted)
			v.P95 = sorted[(n*95-1)/100]
			for _, w := range l.wait {
				v.Wait += w / float64(n)
			}
		}
		for _, w := range l.workers {
			w.Status = "반환"
		}
		for _, r := range item.runtimes() {
			s, ok := r.manager.Status()
			if !ok {
				continue
			}
			name := routeName(s)
			if name == "" {
				continue
			}
			w := l.worker(name)
			w.Status = s.State
			if len(r.limit) > 0 {
				v.Busy++
				w.Status = "처리 중"
			}
		}
		for _, w := range l.workers {
			v.Workers = append(v.Workers, *w)
		}
		sort.Slice(v.Workers, func(i, j int) bool { return v.Workers[i].Route < v.Workers[j].Route })
		views = append(views, v)
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func (f *ModelFleet) MonitorLoad(ctx context.Context) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			f.balance(ctx, now)
		}
	}
}
func (f *ModelFleet) balance(ctx context.Context, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.benchmarking {
		return
	}
	f.scheduleExpired(now)
	for _, item := range f.models {
		l := &item.load
		count := len(item.extra) + 1
		if item.stopping || item.preparing || item.retiring != nil || item.move.count > 0 || l.request.MaxReplicas <= l.request.Replicas || now.Before(l.retry) || !item.op.TryLock() {
			continue
		}
		if l.eval.checking && now.Sub(l.eval.epoch) > 90*time.Second {
			l.eval.checking = false
			l.eval.result.Verdict = "비교 표본 부족"
			l.phase = ""
		}
		if !l.eval.checking && !l.eval.rollback && len(l.queue) > 0 && count < l.request.MaxReplicas && now.Sub(l.queue[0].at) >= 250*time.Millisecond && l.eval.baseline(now).N >= evidence {
			l.trial = scaleIdentity(item, count)
			before := l.eval.baseline(now)
			guard := f.scale.guard(l.trial, before.Units, now)
			if len(guard) > 0 {
				// Avoid even hashing the model when all workers alias the same rejected device.
				active := f.reg.Active()
				if len(active) > 0 {
					key := physicalKey(active[0])
					reason := guard[key]
					for _, w := range active[1:] {
						if physicalKey(w) != key {
							reason = ""
							break
						}
					}
					if reason != "" {
						if l.eval.result.Verdict != reason {
							l.event(reason)
						}
						l.eval.result = comparison{Before: before, From: count, To: count + 1, Shared: true, Verdict: reason}
						l.retry = now.Add(2 * time.Second)
						item.op.Unlock()
						continue
					}
				}
			}
			l.eval.result = comparison{Before: before, From: count, To: count + 1, Verdict: "복제본 준비 중"}
			l.phase = "증설 중"
			l.event(fmt.Sprintf("대기 %d건 · 복제본 %d → %d 준비", len(l.queue), count, count+1))
			go f.expand(ctx, item, count+1, guard)
			continue
		}
		if count > l.request.Replicas && (l.eval.rollback || (len(l.queue) == 0 && now.Sub(l.last) >= idleWindow)) {
			tail := item.extra[count-2]
			if len(tail.limit) == 0 {
				item.extra = item.extra[:count-2]
				l.phase = "축소 중"
				l.last = now
				reason := "유휴 20초"
				if l.eval.rollback {
					reason = "성능 저하"
					l.retry = now.Add(2 * time.Minute)
				} else if l.eval.checking {
					l.eval.result.Verdict = "유휴 축소 · 비교 표본 부족"
				}
				l.eval.checking = false
				l.eval.rollback = false
				l.eval.recent = nil
				l.eval.epoch = now
				l.event(fmt.Sprintf("%s · 복제본 %d → %d", reason, count, count-1))
				go func() { defer item.op.Unlock(); tail.manager.Shutdown(); f.mu.Lock(); l.phase = ""; f.mu.Unlock() }()
				continue
			}
		}
		item.op.Unlock()
	}
}
func (f *ModelFleet) expand(parent context.Context, item *fleetModel, num int, guard scaleGuard) {
	defer item.op.Unlock()
	l := &item.load
	req := l.request
	var m *ModelManager
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		addr := listener.Addr().String()
		listener.Close()
		m, err = NewModelManager(f.reg, f.root, f.executable, addr, f.key, f.cache)
	}
	if err == nil {
		m.profilePath = item.manager.profilePath
		m.scaleGuard = guard
		m.reservationID = fmt.Sprintf("%s/%d", stateKey(req.ID), num)
		ctx, cancel := context.WithTimeout(parent, 90*time.Second)
		_, err = m.Start(ctx, req)
		cancel()
	}
	f.mu.Lock()
	l.phase = ""
	if err != nil || item.stopping || f.closed || parent.Err() != nil {
		if err != nil {
			l.eval.result.Verdict = "증설 보류"
			for _, reason := range guard {
				if err.Error() == reason {
					l.eval.result.Verdict = reason
					break
				}
			}
			l.retry = time.Now().Add(10 * time.Second)
			l.event("증설 보류 · " + err.Error())
		}
		f.mu.Unlock()
		if m != nil {
			m.Shutdown()
		}
		return
	}
	item.extra = append(item.extra, &fleetModel{manager: m, address: m.address, limit: make(chan struct{}, 1)})
	s, _ := m.Status()
	l.trial.Added = scaleDevices(s.Group.Physical)
	l.last = time.Now()
	l.eval.checking = true
	l.eval.epoch = l.last
	l.eval.recent = nil
	l.eval.samples = nil
	l.eval.result.Shared = shared(item)
	l.eval.result.Verdict = "증설 후 비교 중"
	l.phase = "증설 후 비교 중"
	l.event(fmt.Sprintf("복제본 %d개 가동 · %s", num, routeName(s)))
	l.signal()
	f.mu.Unlock()
}
