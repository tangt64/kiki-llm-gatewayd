package nodecache

import (
	"errors"
	"fmt"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/filelock"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const unit int64 = 1 << 20

var ownedFile = regexp.MustCompile("^[a-f0-9]{64}[.]gguf$")

type Cache struct {
	shared                    bool
	transfer, lease           *os.File
	mu                        sync.Mutex
	root                      string
	lock                      *os.File
	limit, reserve, pending   int64
	pin, ack, result, warning string
	evicted                   int
	space                     func(string) (int64, int64, error)
}

func Open(root string, limit, reserve int64) (*Cache, error) {
	if limit < 1 || limit > 1<<30 || reserve < 0 || reserve > 1<<30 {
		return nil, errors.New("invalid deploy cache budget")
	}
	lock, err := os.OpenFile(filepath.Join(root, ".cache.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.Lock(lock); err != nil {
		lock.Close()
		return nil, err
	}
	if b, e := os.ReadFile(filepath.Join(root, ".limit-mib")); e == nil {
		limit, err = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || limit < 1 || limit > 1<<30 {
			lock.Close()
			return nil, errors.New("invalid saved quota")
		}
	} else if !os.IsNotExist(e) {
		lock.Close()
		return nil, e
	}
	return &Cache{root: root, lock: lock, limit: limit * unit, reserve: reserve * unit, space: diskSpace}, nil
}
func (c *Cache) scan() (control.DiskStatus, error) {
	s := control.DiskStatus{Limit: c.limit, Reserve: c.reserve, Pending: c.pending, Ack: c.ack, Result: c.result, Evicted: c.evicted, Error: c.warning}
	var err error
	s.Free, s.Total, err = c.space(c.root)
	if err != nil {
		return s, err
	}
	files, err := os.ReadDir(c.root)
	if err != nil {
		return s, err
	}
	pins := map[string]bool{}
	if c.shared {
		for _, f := range files {
			name := f.Name()
			if f.Type().IsRegular() && strings.HasPrefix(name, ".pin-") && len(name) > 69 {
				if c.pinActive(name) {
					pins[name[5:69]] = true
				} else if c.transfer != nil {
					_ = os.Remove(filepath.Join(c.root, name))
				}
			}
		}
	}
	for _, f := range files {
		if !ownedFile.MatchString(f.Name()) || !f.Type().IsRegular() {
			continue
		}
		info, e := f.Info()
		if e != nil {
			return s, e
		}
		hash := strings.TrimSuffix(f.Name(), ".gguf")
		s.Entries = append(s.Entries, control.DiskEntry{Hash: hash, Last: info.ModTime(), Size: info.Size(), Pinned: c.pin == hash || pins[hash]})
		s.Used += info.Size()
	}
	sort.Slice(s.Entries, func(i, j int) bool { return s.Entries[i].Last.Before(s.Entries[j].Last) })
	s.Count = len(s.Entries)
	return s, nil
}
func (c *Cache) Report() *control.DiskStatus {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.scan()
	if err != nil {
		s.Error = "디스크 조회 실패"
	}
	if len(s.Entries) > 100 {
		s.Entries = s.Entries[:100]
	}
	return &s
}

// Plan before deleting: do not evict anything for an impossible request.
func (c *Cache) trim(limit, need int64, action, hash string) (int, error) {
	s, err := c.scan()
	if err != nil {
		return 0, err
	}
	var plan []control.DiskEntry
	used, free := s.Used, s.Free
	for _, e := range s.Entries {
		if e.Pinned {
			continue
		}
		switch action {
		case "delete":
			if e.Hash != hash {
				continue
			}
		case "prune":
		case "limit":
			if used+need <= limit {
				continue
			}
		case "auto":
			if used+need <= limit && free >= need+c.reserve {
				continue
			}
		default:
			return 0, errors.New("invalid cache action")
		}
		plan = append(plan, e)
		used -= e.Size
		free += e.Size
	}
	if action == "delete" && len(plan) == 0 {
		return 0, errors.New("실행 중이거나 없는 파일입니다")
	}
	if (action == "limit" || action == "auto") && used+need > limit {
		return 0, errors.New("캐시 한도가 모델 또는 보호 중인 용량보다 작습니다")
	}
	if action == "auto" && free < need+c.reserve {
		return 0, errors.New("디스크 여유 공간 부족")
	}
	for i, e := range plan {
		if err := os.Remove(filepath.Join(c.root, e.Hash+".gguf")); err != nil {
			return i, err
		}
	}
	return len(plan), nil
}
func (c *Cache) Begin(hash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pin = hash
	c.warning = ""
}
func (c *Cache) End() { c.mu.Lock(); defer c.mu.Unlock(); c.pin = ""; c.pending = 0 }
func (c *Cache) Admit(size int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.trim(c.limit, size, "auto", "")
	c.evicted += n
	if err == nil {
		free, _, e := c.space(c.root)
		if e != nil || free < size+c.reserve {
			err = errors.New("디스크 여유 공간 부족")
		}
	}
	if err != nil {
		c.warning = err.Error()
		return err
	}
	c.pending = size
	return nil
}
func (c *Cache) Apply(task control.DiskCommand) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if task.ID == "" || task.ID == c.ack {
		return
	}
	c.ack = task.ID
	if c.shared {
		gate, e := c.gate()
		if e != nil {
			c.result = "전송 중에는 변경할 수 없습니다"
			return
		}
		defer gate.Close()
	}
	limit := c.limit
	if task.Action == "limit" {
		if task.LimitMiB < 1 || task.LimitMiB > 1<<30 {
			c.result = "잘못된 한도"
			return
		}
		limit = task.LimitMiB * unit
	} else if task.Action != "prune" && task.Action != "delete" {
		c.result = "지원하지 않는 작업"
		return
	}
	if c.pending != 0 {
		c.result = "전송 중에는 변경할 수 없습니다"
		return
	}
	n, err := c.trim(limit, 0, task.Action, task.Hash)
	if err != nil {
		c.result = err.Error()
		return
	}
	if task.Action == "limit" {
		p := filepath.Join(c.root, ".limit-mib")
		f, e := os.CreateTemp(c.root, ".limit-*")
		if e != nil {
			c.result = "한도 저장 실패"
			return
		}
		defer os.Remove(f.Name())
		_, e = fmt.Fprint(f, task.LimitMiB)
		closeErr := f.Close()
		if e != nil || closeErr != nil || os.Rename(f.Name(), p) != nil {
			c.result = "한도 저장 실패"
			return
		}
		c.limit = limit
		c.warning = ""
	}
	c.result = fmt.Sprintf("완료 · %d개 정리", n)
}
