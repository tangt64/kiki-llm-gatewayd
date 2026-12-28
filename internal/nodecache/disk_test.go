package nodecache

import (
	"kiki-llm-gatewayd/internal/control"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkerDisk(t *testing.T) {
	root := t.TempDir()
	c, err := Open(root, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.lock.Close()
	c.space = func(string) (int64, int64, error) { return 20 * unit, 30 * unit, nil }
	for i, id := range []string{"a", "b", "c"} {
		path := filepath.Join(root, strings.Repeat(id, 64)+".gguf")
		if err := os.WriteFile(path, make([]byte, unit), 0600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(i-4) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(root, "other.gguf"), []byte("other"), 0600)
	c.Begin(strings.Repeat("a", 64))
	if c.Admit(4*unit) == nil || c.Report().Count != 3 {
		t.Fatal("impossible admission deleted data")
	}
	if err := c.Admit(unit); err != nil {
		t.Fatal(err)
	}
	s := c.Report()
	if s.Count != 2 || s.Evicted != 1 || !s.Entries[0].Pinned || s.Entries[1].Hash != strings.Repeat("c", 64) {
		t.Fatal(s)
	}
	c.Apply(control.DiskCommand{ID: "pending", Action: "prune"})
	if c.Report().Count != 2 {
		t.Fatal("pruned during transfer")
	}
	c.pending = 0
	c.Apply(control.DiskCommand{ID: "limit", Action: "limit", LimitMiB: 1})
	if c.Report().Count != 1 || c.Report().Limit != unit {
		t.Fatal(c.Report())
	}
	c.Apply(control.DiskCommand{ID: "del", Action: "delete", Hash: c.pin})
	if c.Report().Count != 1 {
		t.Fatal("deleted pinned model")
	}
	c.End()
	c.Apply(control.DiskCommand{ID: "prune", Action: "prune"})
	if c.Report().Count != 0 {
		t.Fatal("unused model left")
	}
	if _, err := os.Stat(filepath.Join(root, "other.gguf")); err != nil {
		t.Fatal("unrelated file deleted")
	}
	c.space = func(string) (int64, int64, error) { return unit, 100 * unit, nil }
	if c.Admit(1) == nil {
		t.Fatal("disk reserve ignored")
	}
	c.lock.Close()
	reopened, err := Open(root, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.lock.Close()
	if reopened.limit != unit {
		t.Fatal("limit not durable")
	}
}
