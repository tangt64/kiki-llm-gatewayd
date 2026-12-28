package control

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"
)

type DiskEntry struct {
	Hash   string    `json:"hash"`
	Size   int64     `json:"size"`
	Last   time.Time `json:"last"`
	Pinned bool      `json:"pinned"`
}
type DiskStatus struct {
	Free    int64       `json:"free"`
	Total   int64       `json:"total"`
	Used    int64       `json:"used"`
	Limit   int64       `json:"limit"`
	Reserve int64       `json:"reserve"`
	Pending int64       `json:"pending"`
	Count   int         `json:"count"`
	Entries []DiskEntry `json:"entries"`
	Error   string      `json:"error,omitempty"`
	Ack     string      `json:"ack,omitempty"`
	Result  string      `json:"result,omitempty"`
	Evicted int         `json:"evicted"`
}
type DiskCommand struct {
	ID       string `json:"id"`
	Worker   string `json:"worker"`
	Instance string `json:"instance"`
	Action   string `json:"action"`
	LimitMiB int64  `json:"limit_mib,omitempty"`
	Hash     string `json:"hash,omitempty"`
	expires  time.Time
}

func (n Node) cacheWorker() Worker {
	return Worker{ID: "node:" + strings.ToLower(n.HostID), Instance: n.Instance, Disk: n.Disk}
}
func (r *Registry) QueueDisk(c DiskCommand) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	w, ok := r.workers[c.Worker]
	if strings.HasPrefix(c.Worker, "node:") {
		n, exists := r.nodes[strings.TrimPrefix(c.Worker, "node:")]
		w, ok = n.cacheWorker(), exists && time.Since(n.Seen) < 20*time.Second
	}
	if !ok || w.Instance != c.Instance || w.Disk == nil {
		return "", errors.New("워커를 다시 확인하세요")
	}
	if old, ok := r.commands[w.ID]; ok && old.Instance == w.Instance && time.Now().Before(old.expires) {
		return "", errors.New("이전 작업 처리 중")
	}
	switch c.Action {
	case "limit":
		if c.LimitMiB < 1 || c.LimitMiB > 1<<30 {
			return "", ErrInvalid
		}
	case "prune":
	case "delete":
		found := false
		for _, entry := range w.Disk.Entries {
			if entry.Hash == c.Hash && !entry.Pinned {
				found = true
			}
		}
		if !found {
			return "", errors.New("사용 중이거나 없는 파일입니다")
		}
	default:
		return "", ErrInvalid
	}
	c.ID = rand.Text()
	c.expires = time.Now().Add(30 * time.Second)
	if r.commands == nil {
		r.commands = map[string]DiskCommand{}
	}
	r.commands[w.ID] = c
	return c.ID, nil
}
func (r *Registry) DiskTask(w Worker) *DiskCommand {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.commands[w.ID]
	if !ok || c.Instance != w.Instance || w.Disk == nil {
		return nil
	}
	if w.Disk.Ack == c.ID || time.Now().After(c.expires) {
		delete(r.commands, w.ID)
		return nil
	}
	return &c
}
