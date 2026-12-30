package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"

	"kiki-llm-gatewayd/internal/modelcache"
)

type fleetModel struct {
	profiles    *profileStore
	load        traffic
	publicID    string
	retiring    *fleetModel
	preparing   bool
	move        moveState
	extra       []*fleetModel
	next        int
	requests    uint64
	stopping    bool
	manager     *ModelManager
	address     string
	limit       chan struct{}
	op          sync.Mutex
	cancelStart context.CancelFunc
}

// ModelFleet owns one independent runtime per model ID and shares the
// registry, cache and model directory across those runtimes.
type ModelFleet struct {
	prefetchMu                         sync.Mutex
	idleProbe                          context.CancelFunc
	scale                              scaleLog
	profiles                           profileStore
	history                            []MoveEvent
	benchmarking                       bool
	mu                                 sync.Mutex
	reg                                *Registry
	root, executable, baseAddress, key string
	cache                              *modelcache.Cache
	state                              *modelIntent
	models                             map[string]*fleetModel
	closed                             bool
}

func NewModelFleet(reg *Registry, root, executable, address, key string, cache *modelcache.Cache, stateDir string) (*ModelFleet, error) {
	if _, err := NewModelManager(reg, root, executable, address, key, cache); err != nil {
		return nil, err
	}
	f := &ModelFleet{reg: reg, root: root, executable: executable, baseAddress: address, key: key, cache: cache, models: make(map[string]*fleetModel)}
	if stateDir == "" {
		f.profiles.open("")
		return f, nil
	}
	state, err := openModelIntent(stateDir)
	if err != nil {
		return nil, err
	}
	f.state = state
	f.scale.open(state.root)
	f.profiles.open(state.root)
	f.loadMoves()
	if err = f.restoreAll(); err != nil {
		f.Shutdown()
		return nil, err
	}
	return f, nil
}

func stateKey(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
func (f *ModelFleet) statePath(id string) string {
	return filepath.Join(f.state.root, "models", stateKey(id))
}

func (f *ModelFleet) restoreAll() error {
	root := filepath.Join(f.state.root, "models")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	// Migrate the previous single-model file while holding its original lock.
	// Save the new record first, so interruption during migration is recoverable.
	if f.state.request != nil {
		req := *f.state.request
		migrated, err := openModelIntent(f.statePath(req.ID))
		if err != nil {
			return err
		}
		if migrated.request == nil {
			err = migrated.save(req)
		} else if !reflect.DeepEqual(*migrated.request, req) {
			err = ErrConflict
		}
		_ = migrated.owner.Close()
		if err != nil {
			return err
		}
		if err = f.state.clear(req.ID); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, entry.Name(), "model.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var req ModelRequest
		if len(data) > 64<<10 || json.Unmarshal(data, &req) != nil || !validModelRequest(req) || stateKey(req.ID) != entry.Name() {
			return fmt.Errorf("invalid persisted fleet model")
		}
		item, err := f.makeModel(req)
		if err != nil {
			return err
		}
		f.models[req.ID] = item
		item.resumeExtras(req, true)
	}
	return nil
}

// Caller holds f.mu, or is constructing the fleet before exposing it.

func (item *fleetModel) runtimes() []*fleetModel {
	return append([]*fleetModel{item}, item.extra...)
}

func (item *fleetModel) resumeExtras(req ModelRequest, restored bool) {
	for _, replica := range item.extra {
		replica.manager.resume(req, restored)
	}
}

func (f *ModelFleet) makeModel(req ModelRequest) (*fleetModel, error) {
	used := map[string]bool{}
	for _, model := range f.models {
		for _, runtime := range model.runtimes() {
			used[runtime.address] = true
		}
	}
	var primary *fleetModel
	for i := 0; i < max(1, req.Replicas); i++ {
		address := f.baseAddress
		for used[address] {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return nil, err
			}
			address = listener.Addr().String()
			listener.Close()
		}
		used[address] = true
		manager, err := NewModelManager(f.reg, f.root, f.executable, address, f.key, f.cache)
		if err != nil {
			return nil, err
		}
		if f.state != nil {
			manager.profilePath = filepath.Join(f.state.root, "benchmark.json")
		}
		if len(req.Workers) > 0 {
			manager.target = req.Workers[i]
		}
		runtime := &fleetModel{publicID: req.ID, manager: manager, address: address, limit: make(chan struct{}, 1)}
		if i == 0 {
			primary = runtime
			continue
		}
		// Slash is forbidden in public IDs, keeping internal group IDs disjoint.
		manager.reservationID = fmt.Sprintf("%s/%d", stateKey(req.ID), i+1)
		primary.extra = append(primary.extra, runtime)
	}
	if f.state != nil {
		if err := primary.manager.Restore(f.statePath(req.ID)); err != nil {
			return nil, err
		}
	}
	primary.profiles = &f.profiles
	primary.load.init(req)
	return primary, nil
}

func (f *ModelFleet) Start(ctx context.Context, req ModelRequest) (ModelStatus, error) {
	if req.Context == 0 {
		req.Context = 4096
	}
	if req.OverheadMiB == 0 {
		req.OverheadMiB = 512
	}
	if !validModelRequest(req) {
		return ModelStatus{}, ErrInvalid
	}
	f.mu.Lock()
	if f.benchmarking || f.closed || f.models[req.ID] != nil {
		f.mu.Unlock()
		return ModelStatus{}, ErrConflict
	}
	item, err := f.makeModel(req)
	if err != nil {
		f.mu.Unlock()
		return ModelStatus{}, err
	}
	startCtx, cancel := context.WithCancel(ctx)
	item.cancelStart = cancel
	item.op.Lock()
	f.models[req.ID] = item
	f.mu.Unlock()
	defer item.op.Unlock()
	defer cancel()
	result, err := item.manager.Start(startCtx, req)
	if err == nil {
		item.resumeExtras(req, false)
		f.mu.Lock()
		result, _ = item.snapshot()
		f.mu.Unlock()
	}
	if err != nil {
		item.manager.Shutdown()
		f.mu.Lock()
		delete(f.models, req.ID)
		f.mu.Unlock()
	}
	return result, err
}

func (f *ModelFleet) Stop(id string) error {
	f.mu.Lock()
	if f.benchmarking {
		f.mu.Unlock()
		return ErrConflict
	}
	item := f.models[id]
	if item != nil {
		item.stopping = true
		if item.load.probeCancel != nil {
			item.load.probeCancel()
		}
	}
	f.mu.Unlock()
	if item == nil {
		return nil
	}
	if item.cancelStart != nil {
		item.cancelStart()
	}
	item.op.Lock()
	defer item.op.Unlock()
	if item.retiring != nil {
		item.retiring.manager.Shutdown()
	}
	for _, replica := range item.extra {
		replica.manager.Shutdown()
	}
	if err := item.manager.Stop(id); err != nil {
		return err
	}
	item.manager.Shutdown()
	f.mu.Lock()
	if f.models[id] == item {
		delete(f.models, id)
	}
	f.mu.Unlock()
	return nil
}

func (f *ModelFleet) Statuses() []ModelStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := make([]ModelStatus, 0, len(f.models))
	for _, item := range f.models {
		if status, ok := item.snapshot(); ok {
			result = append(result, status)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Group.Request.ID < result[j].Group.Request.ID })
	return result
}
func (f *ModelFleet) ReadyIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	ids := make([]string, 0, len(f.models))
	for id, item := range f.models {
		if item.stopping {
			continue
		}
		for _, replica := range item.runtimes() {
			if _, ok := replica.manager.ReadyContext(); ok {
				ids = append(ids, id)
				break
			}
		}
	}
	sort.Strings(ids)
	return ids
}

type ReplicaStatus struct {
	Worker      string       `json:"worker,omitempty"`
	Phase       string       `json:"phase,omitempty"`
	Number      int          `json:"number"`
	State       string       `json:"state"`
	Busy        bool         `json:"busy"`
	Requests    uint64       `json:"requests"`
	Recoveries  int          `json:"recoveries"`
	Attempts    int          `json:"attempts"`
	LastError   string       `json:"last_error,omitempty"`
	Allocations []Allocation `json:"allocations"`
	GroupID     string       `json:"group_id"`
}

func (item *fleetModel) snapshot() (ModelStatus, bool) {
	result, ok := item.manager.Status()
	if !ok {
		return result, false
	}
	for i, r := range item.runtimes() {
		status, exists := r.manager.Status()
		if !exists {
			status.State = "starting"
		}
		id := r.manager.reservationID
		if id == "" {
			id = result.Group.Request.ID
		}
		result.Replicas = append(result.Replicas, ReplicaStatus{Worker: r.manager.target, Phase: status.Phase, Number: i + 1, State: status.State, Busy: len(r.limit) > 0, Requests: r.requests, Recoveries: status.Recoveries, Attempts: status.Attempts, LastError: status.LastError, Allocations: status.Group.Allocations, GroupID: id})
		if i > 0 {
			result.Recoveries += status.Recoveries
			result.Attempts += status.Attempts
		}
		if status.State == "ready" {
			result.State = "ready"
			result.LastError = ""
		}
	}
	if item.publicID != "" {
		result.Group.Request.ID = item.publicID
	}
	return result, true
}

func (r *fleetModel) endpoint() string {
	if r.manager.target != "" {
		if s, ok := r.manager.Status(); ok {
			return s.endpoint
		}
		return ""
	}
	return r.address
}
func (f *ModelFleet) ReplicaNumber(id, address string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if item := f.models[id]; item != nil && len(item.extra) > 0 {
		for i, r := range item.runtimes() {
			if address == "" || address == r.endpoint() {
				return i + 1
			}
		}
	}
	return 0
}

func (f *ModelFleet) Shutdown() {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	f.closed = true
	items := make([]*fleetModel, 0, len(f.models))
	for _, item := range f.models {
		items = append(items, item)
		if item.load.probeCancel != nil {
			item.load.probeCancel()
		}
		if item.cancelStart != nil {
			item.cancelStart()
		}
	}
	f.mu.Unlock()
	for _, item := range items {
		item.op.Lock()
		if item.retiring != nil {
			item.retiring.manager.Shutdown()
		}
		for _, r := range item.extra {
			r.manager.Shutdown()
		}
		item.manager.Shutdown()
		item.op.Unlock()
	}
	if f.state != nil {
		_ = f.state.owner.Close()
	}
}
