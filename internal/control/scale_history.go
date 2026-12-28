package control

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxScaleHold = 48 * time.Hour
const scaleLimit = 256

type scaleRecord struct {
	AutoAttempt                 bool       `json:",omitempty"`
	Automatic                   bool       `json:",omitempty"`
	RetryAt                     *time.Time `json:",omitempty"`
	NextProbe                   *time.Time `json:",omitempty"`
	Schedule                    string     `json:",omitempty"`
	Failures                    int
	Probe                       string `json:",omitempty"`
	Tokens                      int    `json:",omitempty"`
	Synthetic                   bool   `json:",omitempty"`
	Released, Retest, Attempted *time.Time
	Active, Pending             bool `json:",omitempty"`
	At                          time.Time
	Model, SHA256               string
	Context                     int
	Base                        []string
	Added                       string
	Result                      comparison
	Until                       *time.Time
}
type scaleLog struct {
	write   sync.Mutex
	path    string
	records []scaleRecord
	failure string
}
type scaleView struct {
	Persistent bool
	Error      string
	Records    []scaleRecord
}

func (f *ModelFleet) ScaleHistory() scaleView {
	f.mu.Lock()
	defer f.mu.Unlock()
	records := slices.Clone(f.scale.records)
	now := time.Now()
	for i := range records {
		r := &records[i]
		r.Active = f.scale.active(i, now)
		if r.Active {
			r.NextProbe, r.Schedule = f.probeSchedule(*r, now)
		}
	}
	return scaleView{f.scale.path != "", f.scale.failure, records}
}

func (s *scaleLog) open(root string) {
	s.path = filepath.Join(root, "scale-history-v1.json")
	raw, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return
	}
	var entries []scaleRecord
	if err == nil {
		err = json.Unmarshal(raw, &entries)
	}
	if err != nil || len(entries) > scaleLimit {
		s.failure = "증설 이력 읽기 실패 · 원본 보호를 위해 저장 중지"
		s.path = ""
		return
	}
	// Recompute legacy fixed durations, oldest first.
	for i := len(entries) - 1; i >= 0; i-- {
		r := entries[i]
		if r.Pending {
			r.Probe = "게이트웨이 재시작으로 중단 · 기존 보류 유지"
		}
		r.Active, r.Pending = false, false
		if r.Failures == 0 && r.Until != nil && compare(r.Result) {
			s.setHold(&r, r.At)
		}
		s.records = append([]scaleRecord{r}, s.records...)
	}
}

// Serialize snapshots outside the inference lock. Always snapshot after acquiring write.
func (f *ModelFleet) saveScale() {
	s := &f.scale
	if s.path == "" {
		return
	}
	s.write.Lock()
	defer s.write.Unlock()
	f.mu.Lock()
	snapshot := slices.Clone(s.records)
	f.mu.Unlock()
	err := writeScale(s.path, snapshot)
	f.mu.Lock()
	defer f.mu.Unlock()
	s.failure = ""
	if err != nil {
		s.failure = "증설 이력 저장 실패 · " + err.Error()
	}
}
func writeScale(path string, entries []scaleRecord) error {
	return writeStateJSON(path, entries)
}
func writeStateJSON(path string, entries any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(entries)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

// Worker IDs and RPC ports can change on restart. Keep replica boundaries and
// multiplicity but canonicalize device ordering within each replica.
func scaleDevices(keys []string) string {
	keys = slices.Clone(keys)
	sort.Strings(keys)
	return strings.Join(keys, " + ")
}
func scaleIdentity(item *fleetModel, n int) scaleRecord {
	var r scaleRecord
	runs := item.runtimes()
	if n < 1 || len(runs) < n {
		return r
	}
	for i, run := range runs[:n] {
		st, ok := run.manager.Status()
		if !ok || st.State != "ready" || st.SHA256 == "" || len(st.Group.Physical) == 0 {
			return scaleRecord{}
		}
		if i == 0 {
			r.SHA256 = st.SHA256
			r.Context = st.Context
		}
		if r.SHA256 != st.SHA256 || r.Context != st.Context {
			return scaleRecord{}
		}
		r.Base = append(r.Base, scaleDevices(st.Group.Physical))
	}
	sort.Strings(r.Base)
	return r
}
func (r scaleRecord) matches(other scaleRecord) bool {
	return r.SHA256 != "" && r.SHA256 == other.SHA256 && r.Context == other.Context && slices.Equal(r.Base, other.Base)
}
func (s *scaleLog) record(r scaleRecord, now time.Time) {
	r.At = now
	if compare(r.Result) {
		s.setHold(&r, now)
	}
	s.records = append([]scaleRecord{r}, s.records...)
	if len(s.records) > scaleLimit {
		s.records = s.records[:scaleLimit]
	}
}

func (r scaleRecord) similar(base scaleRecord, units float64) bool {
	b := r.Result.Before
	return r.matches(base) && r.Result.From == len(base.Base) && r.Result.To == len(base.Base)+1 && b.N >= evidence && r.Result.After.N >= evidence && units >= b.Units*.75 && units <= b.Units*1.25
}
func (s *scaleLog) setHold(r *scaleRecord, now time.Time) {
	b, a := r.Result.Before, r.Result.After
	duration := 30 * time.Minute
	switch {
	case a.RPS <= b.RPS*.6 || a.Service >= 2*b.Service && b.Service > 0:
		duration = 6 * time.Hour
	case a.RPS <= b.RPS*.8 || a.Service >= 1.5*b.Service && b.Service > 0:
		duration = 2 * time.Hour
	}
	r.Failures = 1
	for _, prev := range s.records {
		if prev.Added != r.Added || !prev.similar(*r, b.Units) {
			continue
		}
		if now.Sub(prev.At) <= 7*24*time.Hour && compare(prev.Result) {
			r.Failures += prev.Failures
		}
		break
	}
	for i := 1; i < r.Failures && duration < maxScaleHold; i++ {
		duration *= 2
	}
	until := now.Add(min(duration, maxScaleHold))
	r.Until = &until
}
func (s *scaleLog) active(i int, now time.Time) bool {
	r := s.records[i]
	if r.Until == nil || r.Released != nil || !compare(r.Result) {
		return false
	}
	for _, prev := range s.records[:i] {
		if prev.Added == r.Added && prev.similar(r, r.Result.Before.Units) {
			return false
		}
	}
	return true
}

func (f *ModelFleet) ScaleAction(at time.Time, action string) error {
	f.mu.Lock()
	err := f.scaleActionLocked(at, action, time.Now())
	f.mu.Unlock()
	if err == nil {
		f.saveScale()
	}
	return err
}
func (f *ModelFleet) scaleActionLocked(at time.Time, action string, now time.Time) error {
	for i := range f.scale.records {
		r := &f.scale.records[i]
		if !r.At.Equal(at) || !f.scale.active(i, now) {
			continue
		}
		item := f.models[r.Model]
		if r.Pending {
			return fmt.Errorf("재시험 진행 중입니다")
		}
		if action == "retest" {
			return f.beginProbe(item, r, now, false)
		}
		if action != "release" {
			return ErrInvalid
		}
		r.Released = &now
		if item != nil {
			l := &item.load
			l.retry = time.Time{}
			if !l.eval.checking && !l.eval.rollback && l.phase == "" {
				l.eval.result = comparison{}
			}
			l.event("수동 보류 해제 · " + r.Added)
		}
		return nil
	}
	return fmt.Errorf("활성 보류가 만료되었거나 이미 변경됐습니다")
}

type scaleGuard map[string]string

func (s *scaleLog) guard(base scaleRecord, units float64, now time.Time) scaleGuard {
	var out scaleGuard
	seen := map[string]bool{}
	for _, r := range s.records {
		if !r.similar(base, units) || seen[r.Added] {
			continue
		}
		b := r.Result.Before
		seen[r.Added] = true
		if r.Released != nil || r.Until == nil || !compare(r.Result) {
			continue
		}
		if out == nil {
			out = scaleGuard{}
		}
		reason := r.Until.Local().Format("2006-01-02 15:04:05 MST") + "까지"
		if !now.Before(*r.Until) {
			reason = "기한 만료 · 유휴 재시험 판정 대기"
		}
		out[r.Added] = fmt.Sprintf("재증설 보류 · %s · %.3f → %.3f건/초 · 처리 P95 %.0f → %.0fms · %s", r.Added, b.RPS, r.Result.After.RPS, b.Service, r.Result.After.Service, reason)
	}
	return out
}

func (f *ModelFleet) finishScale(item *fleetModel) bool {
	l := &item.load
	r := l.trial
	c := l.eval.result
	if r.Added == "" || !r.matches(scaleIdentity(item, c.From)) || len(item.extra)+1 != c.To {
		return false
	}
	st, ok := item.extra[len(item.extra)-1].manager.Status()
	if !ok || st.State != "ready" || st.SHA256 != r.SHA256 || scaleDevices(st.Group.Physical) != r.Added {
		return false
	}
	r.Result = c
	r.Model = l.request.ID
	f.scale.record(r, time.Now())
	return true
}
