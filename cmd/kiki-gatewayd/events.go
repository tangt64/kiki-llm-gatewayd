package main

import (
	"context"
	"encoding/json"
	"fmt"
	"kiki-llm-gatewayd/internal/control"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type clusterEvent struct {
	At    time.Time `json:"at"`
	Node  string    `json:"node"`
	State string    `json:"state"`
	Tone  string    `json:"tone"`
}

type eventLog struct {
	mu       sync.Mutex
	path     string
	events   []clusterEvent
	workers  map[string]string
	replicas map[string]string
	dirty    bool
}

func openEvents(dir string) (*eventLog, error) {
	l := &eventLog{workers: map[string]string{}, replicas: map[string]string{}}
	if dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		l.path = filepath.Join(dir, "events.json")
		data, err := os.ReadFile(l.path)
		if err == nil {
			if err = json.Unmarshal(data, &l.events); err != nil {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return l, nil
}
func (l *eventLog) save() error {
	data, err := json.Marshal(l.events)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(l.path), ".events-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), l.path)
}

func (l *eventLog) sample(workers []control.Worker, models []control.ModelStatus) {
	l.mu.Lock()
	defer l.mu.Unlock()
	add := func(node, state, tone string) {
		l.events = append(l.events, clusterEvent{time.Now().UTC(), node, state, tone})
		if len(l.events) > 500 {
			l.events = l.events[len(l.events)-500:]
		}
		l.dirty = true
	}
	current := map[string]bool{}
	for _, w := range workers {
		current[w.ID] = true
		prev, known := l.workers[w.ID]
		instance := ":" + w.Instance
		if !known {
			add(w.ID, "온라인", "good")
		} else if prev != instance {
			if prev != "" {
				add(w.ID, "이전 인스턴스 종료", "bad")
			}
			add(w.ID, "재연결", "good")
		}
		l.workers[w.ID] = instance
	}
	for id, old := range l.workers {
		if old != "" && !current[id] {
			add(id, "연결 끊김", "bad")
			l.workers[id] = ""
		}
	}
	next := map[string]string{}
	for _, m := range models {
		for _, r := range m.Replicas {
			name := fmt.Sprintf("%s #%d", m.Group.Request.ID, r.Number)
			prev := l.replicas[name]
			next[name] = r.State
			if prev == r.State {
				continue
			}
			switch r.State {
			case "ready":
				status := "실행 중"
				if r.Recoveries > 0 {
					status = "복구 완료"
				}
				for i, a := range r.Allocations {
					if i == 0 {
						status += " · "
					} else {
						status += " → "
					}
					status += a.WorkerID
				}
				add(name, status, "good")
			case "recovering":
				add(name, "복구 중", "warn")
			case "waiting":
				add(name, "자원 대기", "warn")
			case "starting":
				add(name, "시작 중", "warn")
			}
		}
	}
	l.replicas = next
	if l.dirty && l.path != "" {
		if err := l.save(); err != nil {
			log.Printf("save cluster events: %v", err)
		} else {
			l.dirty = false
		}
	}
}

func (l *eventLog) monitor(ctx context.Context, reg *control.Registry, fleet *control.ModelFleet) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			var models []control.ModelStatus
			if fleet != nil {
				models = fleet.Statuses()
			}
			l.sample(reg.Active(), models)
		}
	}
}
func (l *eventLog) handler(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		l.mu.Lock()
		snapshot := append([]clusterEvent{}, l.events...)
		stored := l.path != "" && !l.dirty
		l.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		control.JSON(w, 200, map[string]any{"events": snapshot, "stored": stored})
	}
}
