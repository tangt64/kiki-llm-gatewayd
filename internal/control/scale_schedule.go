package control

import "time"

// All scheduling decisions use the same fleet lock as admission and scaling.
func (f *ModelFleet) probeSchedule(r scaleRecord, now time.Time) (*time.Time, string) {
	if r.Pending {
		return nil, r.Probe
	}
	next := *r.Until
	if r.RetryAt != nil && r.RetryAt.After(next) {
		next = *r.RetryAt
	}
	if now.Before(next) {
		if next.After(*r.Until) {
			return &next, "재시도 대기"
		}
		return &next, "보류 중"
	}
	if f.closed || f.benchmarking {
		return nil, "게이트웨이 작업 종료 대기"
	}
	item := f.models[r.Model]
	if item == nil || len(item.extra)+1 != r.Result.From || item.load.request.MaxReplicas < r.Result.To || !r.matches(scaleIdentity(item, r.Result.From)) {
		return nil, "같은 모델과 장치 구성 대기"
	}
	for _, m := range f.models {
		l := &m.load
		if l.probeCancel != nil {
			return nil, "다른 재시험 종료 대기"
		}
		if len(l.queue) > 0 {
			return nil, "대기 요청 처리 중"
		}
		for _, run := range m.runtimes() {
			if len(run.limit) > 0 {
				return nil, "일반 요청 처리 중"
			}
		}
		if m.stopping || m.preparing || m.retiring != nil || m.move.count != 0 || l.phase != "" || l.eval.checking || l.eval.rollback {
			return nil, "모델 작업 종료 대기"
		}
		if ready := l.last.Add(idleWindow); ready.After(next) {
			next = ready
		}
	}
	if now.Before(next) {
		return &next, "연속 20초 유휴 대기"
	}
	return &next, "실행 준비"
}

func (f *ModelFleet) scheduleExpired(now time.Time) {
	if f.idleProbe != nil {
		return
	}
	for i := range f.scale.records {
		r := &f.scale.records[i]
		if r.Pending || r.Until == nil || now.Before(*r.Until) || !f.scale.active(i, now) {
			continue
		}
		next, _ := f.probeSchedule(*r, now)
		if next == nil || now.Before(*next) {
			continue
		}
		if err := f.beginProbe(f.models[r.Model], r, now, true); err == nil {
			return
		}
	}
}
