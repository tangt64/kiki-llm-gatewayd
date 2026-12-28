package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type rolloutRecord struct {
	At      time.Time  `json:"at"`
	From    string     `json:"from"`
	To      string     `json:"to"`
	Outcome string     `json:"outcome"`
	Reason  string     `json:"reason"`
	Checks  []rpcCheck `json:"checks"`
}

func (rr *runtimeRegistry) journalPath() string {
	return filepath.Join(rr.manager.root, "rpc-history.json")
}
func (rr *runtimeRegistry) saveRecord(x rolloutRecord) error {
	x.At = time.Now().UTC()
	rr.history = append([]rolloutRecord{x}, rr.history...)
	if len(rr.history) > 50 {
		rr.history = rr.history[:50]
	}
	data, e := json.Marshal(rr.history)
	if e != nil {
		return e
	}
	p := rr.journalPath()
	if e = os.WriteFile(p+".tmp", data, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}

type rolloutNode struct {
	host    string
	workers []string
}

func (r *Registry) rolloutNodesLocked() []rolloutNode {
	var result []rolloutNode
	for host, n := range r.nodes {
		if n.Runtime == nil || !n.Runtime.Central || time.Since(n.Seen) >= 20*time.Second {
			continue
		}
		item := rolloutNode{host: host}
		for _, s := range n.Managed {
			if !s.Stopped && !s.Locked && !s.Excluded {
				item.workers = append(item.workers, s.ID)
			}
		}
		result = append(result, item)
	}
	return result
}
func (r *Registry) synced(nodes []rolloutNode) ([]string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rr := r.runtime
	var endpoints []string
	for _, item := range nodes {
		n := r.nodes[item.host]
		st := n.Runtime
		if st == nil || time.Since(n.Seen) > 20*time.Second {
			return nil, item.host, nil
		}
		b := rr.target(n)
		if b.SHA256 == "" {
			return nil, "", fmt.Errorf("%s: 호환 패키지 없음", item.host)
		}
		if st.Busy {
			return nil, item.host, nil
		}
		if st.Digest != b.SHA256 {
			if st.Ack == rr.epoch {
				msg := []rune(st.Message)
				if len(msg) > 180 {
					msg = msg[len(msg)-180:]
				}
				return nil, "", fmt.Errorf("%s: %s", item.host, string(msg))
			}
			return nil, item.host, nil
		}
		for _, id := range item.workers {
			w, ok := r.workers[id]
			if !ok || w.RuntimeSHA != b.SHA256 || !strings.EqualFold(w.HostID, item.host) || time.Since(w.Seen) > r.ttl || w.DirectOnly {
				return nil, id, nil
			}
			endpoints = append(endpoints, w.RPC)
		}
	}
	sort.Strings(endpoints)
	return endpoints, "", nil
}
func (r *Registry) verifyRollout(ctx context.Context, nodes []rolloutNode, dir string, canary bool) error {
	rr := r.runtime
	c, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	for {
		endpoints, waiting, e := r.synced(nodes)
		if e != nil {
			return e
		}
		if waiting == "" {
			for _, ep := range endpoints {
				if err := rr.manager.listRPC(c, dir, ep); err != nil {
					return fmt.Errorf("%s: %w", ep, err)
				}
			}
			if canary && rr.canaryFile != "" {
				if len(endpoints) == 0 {
					return errors.New("시험 추론용 RPC 워커 없음")
				}
				return rr.manager.canary(c, dir, endpoints[0], rr.canaryFile)
			}
			return nil
		}
		select {
		case <-c.Done():
			return fmt.Errorf("%s 동기화 시간 초과", waiting)
		case <-time.After(time.Second):
		}
	}
}
func (r *Registry) rollout(action string, next installed, nodes []rolloutNode) {
	rr := r.runtime
	m := rr.manager
	ctx := rr.ctx
	old, oldDir := m.installed, rr.dir
	record := rolloutRecord{From: old.Current.Version, To: next.Current.Version, Outcome: "blocked"}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		rr.changing = false
		rr.message = record.Outcome + " · " + record.Reason
		if err := rr.saveRecord(record); err != nil {
			rr.message += " · 이력 저장 실패"
		}
	}()
	dir, e := m.stage(ctx, next)
	if e != nil {
		record.Reason = e.Error()
		return
	}
	record.Checks = m.preflight(ctx, old.Current, next.Current, oldDir, dir)
	if !passed(record.Checks) {
		record.Reason = "RPC 사전 검사 실패 · 기존 버전 유지"
		return
	}
	if action == "check" {
		record.Outcome = "compatible"
		record.Reason = "양방향 RPC 호환 확인"
		return
	}
	// Keep state.json pointing to the last confirmed build until workers have passed verification.
	r.mu.Lock()
	rr.message = "워커 동기화 및 RPC 확인 중"
	m.installed = next
	rr.dir = dir
	rr.epoch = rand.Text()
	r.mu.Unlock()
	e = r.verifyRollout(ctx, nodes, dir, true)
	if e == nil {
		e = m.persist(next)
	}
	if e == nil {
		record.Outcome = "applied"
		if action == "rollback" {
			record.Outcome = "manual_rollback"
		}
		record.Reason = "RPC 확인 완료"
		if rr.canaryFile != "" {
			record.Reason += " · 시험 추론 1토큰 성공"
		}
		return
	}
	record.Reason = e.Error()
	r.mu.Lock()
	m.installed = old
	rr.dir = oldDir
	rr.epoch = rand.Text()
	rr.message = "자동 롤백 중 · " + record.Reason
	r.mu.Unlock()
	record.Outcome = "auto_rollback"
	if err := r.verifyRollout(ctx, nodes, oldDir, false); err != nil {
		record.Outcome = "rollback_incomplete"
		record.Reason += " · " + err.Error()
	}
}
