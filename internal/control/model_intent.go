package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"kiki-llm-gatewayd/internal/filelock"
	"kiki-llm-gatewayd/internal/modelcache"
)

// modelIntent stores only the requested model configuration, never a worker
// allocation or process identity. A new gateway must schedule from fresh reports.
type modelIntent struct {
	root    string
	owner   *os.File
	request *ModelRequest
}

func openModelIntent(root string) (*modelIntent, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	owner, err := os.OpenFile(filepath.Join(abs, ".model.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.Lock(owner); err != nil {
		owner.Close()
		return nil, fmt.Errorf("model state directory already in use: %w", err)
	}
	store := &modelIntent{root: abs, owner: owner}
	data, err := os.ReadFile(store.path())
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		owner.Close()
		return nil, err
	}
	var req ModelRequest
	if len(data) > 64<<10 || json.Unmarshal(data, &req) != nil || !validModelRequest(req) {
		owner.Close()
		return nil, fmt.Errorf("invalid persisted model request")
	}
	store.request = &req
	return store, nil
}

func validModelRequest(req ModelRequest) bool {
	if req.MaxReplicas != 0 && (req.MaxReplicas < max(1, req.Replicas) || req.MaxReplicas > 100 || len(req.Workers) > 0) {
		return false
	}
	if len(req.Workers) > 0 {
		if req.Replicas != len(req.Workers) {
			return false
		}
		seen := map[string]bool{}
		for _, id := range req.Workers {
			if id == "" || len(id) > 128 || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return req.GPULayers >= 0 && req.GPULayers <= 4096 && (req.GPULayers == 0 || len(req.Workers) == 0) && req.Replicas >= 0 && req.Replicas <= 100 && req.ID != "" && len(req.ID) <= 128 && !strings.ContainsAny(req.ID, "/\\") &&
		req.File != "" && filepath.Base(req.File) == req.File && strings.EqualFold(filepath.Ext(req.File), ".gguf") &&
		req.Context > 0 && req.OverheadMiB >= 0 && req.OverheadMiB <= 1<<30
}
func (s *modelIntent) path() string { return filepath.Join(s.root, "model.json") }
func (s *modelIntent) save(req ModelRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(s.root, ".model-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(file.Name(), s.path()); err != nil {
		return err
	}
	s.request = &req
	return nil
}
func (s *modelIntent) clear(id string) error {
	if s.request == nil {
		return nil
	}
	if id != "" && s.request.ID != id {
		return ErrConflict
	}
	if err := os.Remove(s.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.request = nil
	return nil
}

// Restore enables durable model intent and starts a waiting session if one
// exists. Call before registering HTTP handlers, so cached weights are pinned.
func (m *ModelManager) Restore(root string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.intent != nil || m.session.Load() != nil {
		return ErrConflict
	}
	store, err := openModelIntent(root)
	if err != nil {
		return err
	}
	m.intent = store
	if store.request == nil {
		return nil
	}
	m.resume(*store.request, true)
	return nil
}

func (m *ModelManager) resume(req ModelRequest, restored bool) {
	ctx, cancel := context.WithCancel(context.Background())
	session := &modelSession{id: req.ID, ctx: ctx, cancel: cancel}
	m.session.Store(session)
	last := ModelStatus{Group: Group{Request: Request{ID: req.ID, Model: req.File, AllowCPU: req.AllowCPU, OverheadMiB: req.OverheadMiB}, State: "released"}, Context: req.Context, State: "waiting", Restored: restored, LastError: "waiting for available workers"}
	if err := m.prepareCache(ctx, session, req); err != nil {
		last.LastError = err.Error()
	}
	m.publish(last)
	go func() {
		result, done, ok := m.retry(session, req, last, !restored)
		if ok {
			m.supervise(session, req, done, result)
		}
	}()
}

func (m *ModelManager) prepareCache(ctx context.Context, session *modelSession, req ModelRequest) error {
	if session.prepared {
		return nil
	}
	if m.cache != nil {
		path, unpin, err := m.cache.Acquire(ctx, req.File)
		if err == nil {
			session.cachePath = path
			session.unpin = unpin
		} else if !errors.Is(err, modelcache.ErrNotFound) && !errors.Is(err, modelcache.ErrInvalid) {
			return err
		}
	}
	session.prepared = true
	return nil
}
