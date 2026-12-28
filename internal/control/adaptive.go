package control

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

func physicalKey(w Worker) string {
	h := strings.ToLower(strings.TrimSpace(w.HostID))
	if h == "" {
		h = w.ID
	}
	if len(w.Devices) != 1 {
		return h + "/unknown/" + w.ID
	}
	d := w.Devices[0]
	if strings.EqualFold(d.Name, "CPU") {
		return h + "/cpu"
	}
	if id := strings.TrimSpace(d.PhysicalID); id != "" {
		return h + "/gpu/" + strings.ToLower(id)
	}
	return h + "/backend/" + strings.ToLower(d.Name)
}
func (f *ModelFleet) Hardware() map[string][]string {
	out := map[string][]string{}
	for _, w := range f.reg.Active() {
		key := physicalKey(w)
		out[key] = append(out[key], w.ID)
	}
	for _, ids := range out {
		sort.Strings(ids)
	}
	return out
}

type demand struct{ Input, Output int }

func estimateRequest(body []byte) demand {
	var q struct {
		Messages   json.RawMessage
		Tools      json.RawMessage
		Limit      int `json:"max_tokens"`
		Completion int `json:"max_completion_tokens"`
	}
	_ = json.Unmarshal(body, &q)
	n := q.Completion
	if n <= 0 {
		n = q.Limit
	}
	if n <= 0 {
		n = 128
	}
	return demand{max(1, (len(q.Messages)+len(q.Tools)+2)/3), min(n, 65536)}
}
func (d demand) units() float64 { return float64(max(1, d.Output)) + float64(d.Input)/8 }
func (d demand) bucket() int {
	if d.units() <= 64 {
		return 0
	}
	if d.units() <= 256 {
		return 1
	}
	return 2
}
func (w *workerPerf) estimate(d demand) float64 {
	rate := w.cost[d.bucket()]
	if rate == 0 {
		rate = w.general
	}
	if rate == 0 {
		return w.EWMA
	}
	return rate * d.units()
}
func (w *workerPerf) learn(d demand, ms float64) {
	cost := ms / d.units()
	for _, p := range []*float64{&w.cost[d.bucket()], &w.general} {
		if *p == 0 {
			*p = cost
		} else {
			*p = .75*(*p) + .25*cost
		}
	}
}

type observation struct {
	start, end            time.Time
	elapsed, total, units float64
	route                 string
}
type window struct {
	N                            int
	RPS, Service, Latency, Units float64
}

func summarize(rows []observation) window {
	var v window
	if len(rows) == 0 {
		return v
	}
	first, last := rows[0].start, rows[0].end
	for _, r := range rows {
		if r.start.Before(first) {
			first = r.start
		}
		if r.end.After(last) {
			last = r.end
		}
		v.N++
		v.Service = max(v.Service, r.elapsed)
		v.Latency = max(v.Latency, r.total)
		v.Units += r.units
	}
	v.Units /= float64(v.N)
	if last.After(first) {
		v.RPS = float64(v.N) / last.Sub(first).Seconds()
	}
	return v
}

type comparison struct {
	Before, After window
	From, To      int
	Shared        bool
	Verdict       string
}
type guidance struct {
	PredictedInput, PredictedOutput float64
	Learned                         int
	Input, Output                   int
	Route                           string
	Estimate                        float64
	Reason                          string
	Candidates                      []string
}
type evaluation struct {
	recent             []observation
	samples            []observation
	epoch              time.Time
	checking, rollback bool
	result             comparison
	route              guidance
}

const evidence = 4

func (e *evaluation) baseline(now time.Time) window {
	if len(e.recent) < evidence || now.Sub(e.recent[len(e.recent)-1].end) > 10*time.Second {
		return window{}
	}
	return summarize(e.recent)
}
func (e *evaluation) add(o observation) {
	if len(e.recent) > 0 && o.start.Sub(e.recent[len(e.recent)-1].end) > time.Second {
		e.recent = nil
	}
	e.recent = append(e.recent, o)
	if len(e.recent) > evidence {
		e.recent = e.recent[1:]
	}
}
func compare(c comparison) bool {
	a, b := c.Before, c.After
	return b.RPS <= a.RPS*.90 || (b.Service > a.Service*1.25 && b.RPS < a.RPS*1.10)
}
func (l *traffic) observe(o observation) {
	e := &l.eval
	if o.start.Before(e.epoch) || l.phase == "증설 중" || e.rollback {
		return
	}
	e.add(o)
	if !e.checking {
		return
	}
	c := &e.result
	if o.units < c.Before.Units*.75 || o.units > c.Before.Units*1.25 {
		return
	}
	if len(e.samples) > 0 && o.start.Sub(e.samples[len(e.samples)-1].end) > time.Second {
		e.samples = nil
	}
	e.samples = append(e.samples, o)
	if len(e.samples) > evidence {
		e.samples = e.samples[1:]
	}
	c.After = summarize(e.samples)
	if len(e.samples) < evidence {
		return
	}
	seen := map[string]bool{}
	for _, r := range e.samples {
		seen[r.route] = true
	}
	if len(seen) < 2 {
		return
	}
	e.checking = false
	if compare(*c) {
		e.rollback = true
		l.phase = "성능 저하 · 진행 요청 종료 대기"
		c.Verdict = "성능 저하 · 추가 복제본 반환"
	} else {
		l.phase = ""
		c.Verdict = "증설 유지"
	}
	l.event(fmt.Sprintf("%s · %.3f → %.3f건/초 · 처리 P95 %.2f → %.2f초", c.Verdict, c.Before.RPS, c.After.RPS, c.Before.Service/1000, c.After.Service/1000))
}

func shared(item *fleetModel) bool {
	seen := map[string]bool{}
	for _, r := range item.runtimes() {
		s, _ := r.manager.Status()
		for _, key := range s.Group.Physical {
			if seen[key] {
				return true
			}
			seen[key] = true
		}
	}
	return false
}
