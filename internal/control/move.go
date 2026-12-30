package control

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type MoveEvent struct {
	At     time.Time `json:"at"`
	ID     string    `json:"id"`
	Phase  string    `json:"phase"`
	From   int       `json:"from"`
	To     int       `json:"to"`
	Detail string    `json:"detail"`
}
type moveState struct {
	target, count, from int
	loading, draining   bool
	until               time.Time
}
type routeView struct {
	ID       string `json:"id"`
	Stage    string `json:"stage"`
	Active   string `json:"active"`
	Previous string `json:"previous,omitempty"`
	Busy     bool   `json:"busy"`
	Requests uint64 `json:"requests"`
}
type moveLog struct {
	Routes   []routeView `json:"routes,omitempty"`
	Headroom int64       `json:"headroom"`
	History  []MoveEvent `json:"history"`
}

func (f *ModelFleet) loadMoves() {
	var data moveLog
	data.Headroom = 384
	if raw, err := os.ReadFile(filepath.Join(f.state.root, "moves.json")); err == nil {
		if json.Unmarshal(raw, &data) != nil || data.Headroom < 0 || data.Headroom > 1048576 {
			data = moveLog{Headroom: 384}
		}
	}
	f.reg.mu.Lock()
	f.reg.headroom = data.Headroom
	f.reg.mu.Unlock()
	f.history = data.History
}
func (f *ModelFleet) moveLogLocked() moveLog {
	f.reg.mu.Lock()
	defer f.reg.mu.Unlock()
	return moveLog{Headroom: f.reg.headroom, History: append([]MoveEvent(nil), f.history...)}
}
func (f *ModelFleet) Moves() moveLog {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.moveLogLocked()
	for id, r := range f.models {
		if len(r.extra) > 0 || r.manager.target != "" || r.stopping {
			continue
		}
		status, ok := r.manager.Status()
		if !ok {
			continue
		}
		view := routeView{ID: id, Active: routeName(status), Stage: status.State, Busy: len(r.limit) > 0, Requests: r.requests}
		if r.preparing {
			view.Stage = "새 복제본 준비 중"
		}
		if r.retiring != nil {
			prev, _ := r.retiring.manager.Status()
			view.Previous = routeName(prev)
			view.Stage = "기존 요청 마무리"
		}
		out.Routes = append(out.Routes, view)
	}
	return out
}
func (f *ModelFleet) SetHeadroom(n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reg.mu.Lock()
	f.reg.headroom = n
	f.reg.mu.Unlock()
	f.saveMoves()
}
func (f *ModelFleet) saveMoves() {
	if f.state == nil {
		return
	}
	buf, _ := json.Marshal(f.moveLogLocked())
	path := filepath.Join(f.state.root, "moves.json")
	err := os.WriteFile(path+".tmp", buf, 0600)
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		log.Print("moves: ", err)
	}
}
func (f *ModelFleet) record(id, phase string, s moveState, detail string) {
	f.history = append([]MoveEvent{{time.Now(), id, phase, s.from, s.target, detail}}, f.history...)
	if len(f.history) > 100 {
		f.history = f.history[:100]
	}
	f.saveMoves()
}

func gpuCount(g Group) int {
	n := 0
	for _, a := range g.Allocations {
		if a.Device != "CPU" {
			n += a.Layers
		}
	}
	return n
}

// Simulate releasing only this model. The real reservation remains intact.
func (r *Registry) preview(g Group, b *BenchReport) (Group, error) {
	r.mu.Lock()
	sim := NewRegistry(r.ttl)
	sim.headroom = r.headroom
	sim.nodes = maps.Clone(r.nodes)
	sim.policies = maps.Clone(r.policies)
	for id, w := range r.workers {
		w.Devices = append([]Device(nil), w.Devices...)
		sim.workers[id] = w
	}
	for id, other := range r.groups {
		if id != g.Request.ID {
			copy := copyGroup(other)
			sim.groups[id] = &copy
		}
	}
	r.mu.Unlock()
	for _, a := range g.Allocations {
		w := sim.workers[a.WorkerID]
		if w.Instance != a.Instance || len(w.Devices) != 1 || time.Since(w.Measured) > TelemetryTTL {
			return Group{}, ErrCapacity
		}
		d := &w.Devices[0]
		if d.FreeMiB < 0 || d.FreeMiB > d.TotalMiB {
			return Group{}, ErrCapacity
		}
		if d.VRAM != nil && d.VRAM.Source == "unavailable" {
			continue
		}
		d.FreeMiB = min(d.TotalMiB, d.FreeMiB+a.ReservedMiB)
		// Release the same allocation in the simulated node inventory only.
		if a.Device != "CPU" {
			key := strings.ToLower(w.HostID)
			n, ok := sim.nodes[key]
			if !ok {
				continue
			}
			n.GPUs = append([]Device(nil), n.GPUs...)
			for i := range n.GPUs {
				gpu := &n.GPUs[i]
				if gpu.VRAM != nil && gpu.VRAM.Source == "unavailable" {
					continue
				}
				if gpu.Description == a.Device || d.PhysicalID != "" && strings.EqualFold(d.PhysicalID, gpu.PhysicalID) {
					gpu.FreeMiB = min(gpu.TotalMiB, gpu.measuredFree()+a.ReservedMiB)
					gpu.VRAM = nil
				}
			}
			sim.nodes[key] = n
		}
	}
	return sim.reserve(g.Request, b)
}
func (f *ModelFleet) MonitorMoves(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			f.checkMoves(now)
		}
	}
}

func (f *ModelFleet) checkMoves(now time.Time) {
	f.mu.Lock()
	if f.closed || f.benchmarking {
		f.mu.Unlock()
		return
	}
	defer f.mu.Unlock()
	for id, item := range f.models {
		if item.stopping || len(item.extra) > 0 || item.manager.target != "" || !item.op.TryLock() {
			continue
		}
		m := item.manager
		s := &item.move
		status, ok := m.Status()
		if old := item.retiring; old != nil {
			if len(old.limit) == 0 {
				f.mu.Unlock()
				old.manager.Shutdown()
				f.mu.Lock()
				item.retiring = nil
				f.record(id, "이전 복제본 해제", *s, "진행 중 요청 0건 · 프로세스 종료 및 예약 반환")
				*s = moveState{until: now.Add(20 * time.Second)}
			}
			item.op.Unlock()
			continue
		}
		if !ok || status.State != "ready" || m.intent == nil || m.intent.request == nil || now.Before(s.until) {
			item.op.Unlock()
			continue
		}
		req := *m.intent.request
		if req.GPULayers != 0 || !req.AllowCPU || status.Group.Request.Layers != 36 {
			item.op.Unlock()
			continue
		}
		next, err := f.reg.preview(status.Group, readProfile(m.profilePath, req, status.SHA256))
		from, to := gpuCount(status.Group), gpuCount(next)
		if err != nil || next.Decision == nil || len(next.Decision.Options) == 0 || from == to {
			if s.count > 0 {
				f.record(id, "취소", *s, "메모리 또는 후보 변경")
				*s = moveState{}
			}
			item.op.Unlock()
			continue
		}
		if s.count == 0 || s.target != to || s.from != from {
			*s = moveState{target: to, from: from}
			f.record(id, "후보 확인", *s, next.Decision.Reason)
		}
		s.count++
		if s.count < 3 {
			item.op.Unlock()
			continue
		}
		item.preparing = true
		f.record(id, "복제본 준비", *s, "기존 경로 유지 · "+routeName(status))
		f.mu.Unlock()
		shadow, err := f.prepareShadow(m, req, to)
		f.mu.Lock()
		item.preparing = false
		if err == nil && (item.stopping || f.closed) {
			err = ErrConflict
		}
		if err == nil {
			if _, ready := shadow.ReadyContext(); !ready {
				err = fmt.Errorf("새 복제본 상태 변경")
			}
		}
		if err != nil {
			if shadow != nil {
				f.mu.Unlock()
				shadow.Shutdown()
				f.mu.Lock()
			}
			f.record(id, "전환 보류", *s, "기존 경로 유지 · "+err.Error())
			*s = moveState{until: time.Now().Add(20 * time.Second)}
		} else {
			fresh, _ := shadow.Status()
			f.record(id, "상태 확인", *s, "health 200 · "+routeName(fresh))
			item.promote(shadow)
			f.record(id, "신규 요청 전환", *s, fmt.Sprintf("%s · 이전 요청 %d건 유지", routeName(fresh), len(item.retiring.limit)))
		}
		item.op.Unlock()
		return
	}
}

func releaseSlot(slot chan struct{}) func() { return func() { <-slot } }

func routeName(s ModelStatus) string {
	label := ""
	for _, a := range s.Group.Allocations {
		if label != "" {
			label += " + "
		}
		label += fmt.Sprintf("%s %d층", a.WorkerID, a.Layers)
	}
	return label
}

// The original release closure still owns its original slot after promotion.
func (item *fleetModel) promote(next *ModelManager) {
	old := item.manager
	item.retiring = &fleetModel{manager: old, address: item.address, limit: item.limit}
	next.intent, old.intent = old.intent, nil
	item.manager = next
	item.address = next.address
	item.limit = make(chan struct{}, 1)
	item.move.count = 0
}

func (f *ModelFleet) prepareShadow(old *ModelManager, req ModelRequest, target int) (*ModelManager, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := listener.Addr().String()
	listener.Close()
	shadow, err := NewModelManager(f.reg, f.root, f.executable, addr, f.key, f.cache)
	if err != nil {
		return nil, err
	}
	if old.reservationID == "" {
		shadow.reservationID = stateKey(req.ID) + "/next"
	}
	shadow.profilePath = old.profilePath
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	status, err := shadow.Start(ctx, req)
	if err != nil {
		return shadow, err
	}
	if gpuCount(status.Group) != target {
		return shadow, fmt.Errorf("목표 배치를 동시에 예약할 수 없습니다")
	}
	return shadow, nil
}
