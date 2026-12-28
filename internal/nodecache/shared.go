package nodecache

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kiki-llm-gatewayd/internal/filelock"
)

// One node agent owns the directory. Its managed workers serialize admission,
// verification and commit with a short-lived cross-process lock.
func Shared(root string, limit, reserve int64) *Cache {
	return &Cache{root: root, limit: limit * unit, reserve: reserve * unit, space: diskSpace, shared: true}
}
func (c *Cache) Close() {
	if c.lock != nil {
		c.lock.Close()
	}
}
func (c *Cache) LockOwner() { c.shared = true }
func (c *Cache) gate() (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(c.root, ".admission"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = filelock.Lock(f); e != nil {
		f.Close()
		return nil, errBusy
	}
	return f, nil
}

var errBusy = errors.New("node cache busy")

func (c *Cache) Acquire(ctx context.Context, hash string) (func(), error) {
	if !ownedFile.MatchString(hash + ".gguf") {
		return nil, errors.New("invalid cache hash")
	}
	if !c.shared {
		c.Begin(hash)
		return c.End, nil
	}
	var gate *os.File
	for {
		var err error
		gate, err = c.gate()
		if err == nil {
			break
		}
		if err != errBusy {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if raw, e := os.ReadFile(filepath.Join(c.root, ".limit-mib")); e == nil {
		n, e := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if e != nil || n < 1 || n > 1<<30 {
			gate.Close()
			return nil, errors.New("invalid shared quota")
		}
		c.limit = n * unit
	} else if !os.IsNotExist(e) {
		gate.Close()
		return nil, e
	}
	// A transfer left by a crashed owner cannot be live while we hold the gate.
	files, err := os.ReadDir(c.root)
	if err != nil {
		gate.Close()
		return nil, err
	}
	for _, f := range files {
		if f.Type().IsRegular() && strings.HasPrefix(f.Name(), ".transfer-") {
			_ = os.Remove(filepath.Join(c.root, f.Name()))
		}
	}
	c.transfer = gate
	c.Begin(hash)
	return func() {
		if c.lease != nil {
			path := c.lease.Name()
			c.lease.Close()
			_ = os.Remove(path)
			c.lease = nil
		}
		if c.transfer != nil {
			c.transfer.Close()
			c.transfer = nil
		}
		c.End()
	}, nil
}
func (c *Cache) Ready(path string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = 0
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	if !c.shared {
		return nil
	}
	f, err := os.CreateTemp(c.root, ".pin-"+c.pin+"-")
	if err != nil {
		return err
	}
	if err = filelock.Lock(f); err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	c.lease = f
	c.transfer.Close()
	c.transfer = nil
	return nil
}
func (c *Cache) TrimExisting() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.trim(c.limit, 0, "limit", "")
	c.evicted += n
	if err != nil {
		c.warning = err.Error()
	}
	return err
}
func (c *Cache) pinActive(name string) bool {
	f, err := os.OpenFile(filepath.Join(c.root, name), os.O_RDWR, 0)
	if err != nil {
		return !os.IsNotExist(err)
	}
	defer f.Close()
	return filelock.Lock(f) != nil
}
