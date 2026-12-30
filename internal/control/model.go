package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kiki-llm-gatewayd/internal/gguf"
	"kiki-llm-gatewayd/internal/modelcache"
)

type ModelRequest struct {
	MaxReplicas int      `json:"max_replicas,omitempty"`
	GPULayers   int      `json:"gpu_layers,omitempty"`
	Workers     []string `json:"workers,omitempty"`
	Replicas    int      `json:"replicas,omitempty"`
	ID          string   `json:"id"`
	File        string   `json:"file"`
	Context     int      `json:"context"`
	AllowCPU    bool     `json:"allow_cpu"`
	OverheadMiB int64    `json:"overhead_mib"`
}

type ModelStatus struct {
	SHA256     string `json:"sha256,omitempty"`
	endpoint   string
	Phase      string          `json:"phase,omitempty"`
	Replicas   []ReplicaStatus `json:"replicas,omitempty"`
	Group      Group           `json:"group"`
	Estimate   gguf.Estimate   `json:"estimate"`
	Context    int             `json:"context"`
	State      string          `json:"state"`
	Recoveries int             `json:"recoveries"`
	Attempts   int             `json:"recovery_attempts"`
	Restored   bool            `json:"restored,omitempty"`
	LastError  string          `json:"last_error,omitempty"`
}

type modelSession struct {
	digest    string
	info      os.FileInfo
	id        string
	ctx       context.Context
	cancel    context.CancelFunc
	cachePath string
	prepared  bool
	served    bool
	unpin     func()
}

func (s *modelSession) gpuRecovery(alloc []Allocation) bool {
	if !s.served {
		return false
	}
	for _, a := range alloc {
		if a.Device != "" && !strings.EqualFold(a.Device, "CPU") {
			return true
		}
	}
	return false
}

type ModelManager struct {
	scaleTarget                    string
	scaleGuard                     scaleGuard
	profilePath                    string
	cpuOnly                        bool
	target                         string
	reservationID                  string
	mu                             sync.Mutex
	reg                            *Registry
	root, executable, address, key string
	current                        *ModelStatus
	process                        *exec.Cmd
	done                           chan struct{}
	session                        atomic.Pointer[modelSession]
	status                         atomic.Pointer[ModelStatus]
	runCtx                         context.Context
	cancelRun                      context.CancelFunc
	cache                          *modelcache.Cache
	intent                         *modelIntent
}

func NewModelManager(reg *Registry, root, executable, address, key string, cache *modelcache.Cache) (*ModelManager, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("invalid model directory")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" {
		return nil, fmt.Errorf("managed upstream must bind 127.0.0.1")
	}
	return &ModelManager{reg: reg, root: abs, executable: executable, address: address, key: key, cache: cache}, nil
}

func (m *ModelManager) resolve(file string) (string, error) {
	if file == "" || filepath.Base(file) != file || !strings.EqualFold(filepath.Ext(file), ".gguf") {
		return "", ErrInvalid
	}
	path, err := filepath.EvalSymlinks(filepath.Join(m.root, file))
	if err != nil {
		return "", fmt.Errorf("%w: model file unavailable", ErrInvalid)
	}
	rel, err := filepath.Rel(m.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalid
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrInvalid
	}
	return path, nil
}

func (m *ModelManager) Start(ctx context.Context, req ModelRequest) (ModelStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session.Load() != nil || (m.intent != nil && m.intent.request != nil) {
		return ModelStatus{}, ErrConflict
	}
	if req.Context == 0 {
		req.Context = 4096
	}
	if req.OverheadMiB == 0 {
		req.OverheadMiB = 512
	}
	if !validModelRequest(req) {
		return ModelStatus{}, ErrInvalid
	}
	sessionCtx, cancelSession := context.WithCancel(context.Background())
	session := &modelSession{id: req.ID, ctx: sessionCtx, cancel: cancelSession}
	m.session.Store(session)
	m.publish(ModelStatus{Group: Group{Request: Request{ID: req.ID, Model: req.File, AllowCPU: req.AllowCPU, OverheadMiB: req.OverheadMiB}, State: "released"}, Context: req.Context, State: "starting"})
	startCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(sessionCtx, cancel)
	defer stop()
	if err := m.prepareCache(startCtx, session, req); err != nil {
		cancelSession()
		m.session.Store(nil)
		m.status.Store(nil)
		return ModelStatus{}, err
	}
	result, err := m.startLocked(startCtx, req)
	if err == nil {
		if startCtx.Err() != nil {
			err = startCtx.Err()
		} else if m.intent != nil {
			err = m.intent.save(req)
		}
		if err != nil {
			m.stopLocked()
		}
	}
	if err != nil {
		if session.unpin != nil {
			session.unpin()
		}
		cancelSession()
		m.session.Store(nil)
		m.status.Store(nil)
		return ModelStatus{}, err
	}
	m.status.Store(&result)
	go m.supervise(session, req, m.done, result)
	return result, nil
}

func (m *ModelManager) startLocked(ctx context.Context, req ModelRequest) (ModelStatus, error) {
	var path string
	var err error
	if session := m.session.Load(); session != nil && session.cachePath != "" {
		path = session.cachePath
	} else {
		path, err = m.resolve(req.File)
	}
	if err != nil {
		return ModelStatus{}, err
	}
	estimate, err := gguf.Read(path, req.Context)
	if err != nil {
		return ModelStatus{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if ctx.Err() != nil {
		return ModelStatus{}, ctx.Err()
	}
	// Check the configured port before starting our own server.
	listener, err := net.Listen("tcp", m.address)
	if err != nil {
		return ModelStatus{}, fmt.Errorf("upstream port unavailable: %w", err)
	}
	_ = listener.Close()
	groupID := m.reservationID
	if groupID == "" {
		groupID = req.ID
	}
	digest := ""
	if m.target == "" {
		digest, err = m.session.Load().modelHash(ctx, path)
		if err != nil {
			return ModelStatus{}, err
		}
	}
	plan := Request{Embedding: estimate.Embedding, CPUOnly: m.cpuOnly, GPULayers: req.GPULayers, Target: m.target, ID: groupID, Model: req.File, Layers: estimate.Layers, LayerMiB: estimate.LayerMiB, OutputMiB: estimate.OutputMiB, OverheadMiB: req.OverheadMiB, AllowCPU: req.AllowCPU}
	var profile *BenchReport
	if m.profilePath != "" && plan.Target == "" && plan.GPULayers == 0 && !plan.CPUOnly {
		profile = readProfile(m.profilePath, req, digest)
	}
	group, err := m.reg.reserveTarget(plan, profile, m.scaleGuard, m.scaleTarget)
	m.scaleTarget = ""
	m.scaleGuard = nil // only enforce on initial automatic expansion, never on recovery
	if err != nil {
		return ModelStatus{}, err
	}
	m.current = &ModelStatus{SHA256: digest, Group: group, Estimate: estimate, Context: req.Context}
	defer func() {
		if err != nil {
			m.stopLocked()
		}
	}()
	if m.target != "" {
		var result ModelStatus
		result, err = m.deploy(ctx, req, path)
		return result, err
	}
	_, port, _ := net.SplitHostPort(m.address)
	args := []string{"--model", path, "--alias", req.ID, "--host", "127.0.0.1", "--port", port, "--ctx-size", strconv.Itoa(req.Context), "--parallel", "1", "-ctk", "f16", "-ctv", "f16", "--offline", "--no-ui", "--reasoning", "off", "--api-key", m.key}
	args = append(args, group.Args...)
	trace := os.Getenv("KIKI_LAYER_TRACE") == "1" && (req.GPULayers > 0 || group.Decision != nil)
	if trace {
		args = append(args, "--verbose")
	}
	exe, lib := m.reg.serverExecutable(m.executable)
	cmd := exec.Command(exe, args...)
	// The offline inference process has no use for the Hub download credential.
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if strings.EqualFold(name, "KIKI_COORD_RECOVERY") || strings.EqualFold(name, "HF_TOKEN") || strings.EqualFold(name, "HUGGING_FACE_HUB_TOKEN") {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	if lib != "" {
		cmd.Env = append(cmd.Env, "LD_LIBRARY_PATH="+lib+":"+os.Getenv("LD_LIBRARY_PATH"))
	}
	if os.Getenv("KIKI_REMOTE_COORDINATOR") == "1" {
		host, route := m.reg.chooseCoordinator(group.Allocations)
		if host == "" {
			err = ErrCapacity
			return ModelStatus{}, err
		}
		m.current.Group.Coordinator = host
		if m.session.Load().gpuRecovery(group.Allocations) {
			cmd.Env = append(cmd.Env, "KIKI_COORD_RECOVERY=1")
		}
		var ids []string
		for _, a := range group.Allocations {
			ids = append(ids, a.WorkerID)
		}
		cmd.Env = append(cmd.Env, "KIKI_COORD_WORKERS="+strings.Join(ids, ","), "KIKI_COORD_ADDR="+route.addr, "KIKI_COORD_SECRET="+route.secret, "KIKI_COORD_SHA="+digest)
	}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if trace {
		cmd.Stderr = &layerTrace{}
	}
	var releaseProcess func()
	releaseProcess, err = startModelProcess(cmd)
	if err != nil {
		return ModelStatus{}, err
	}
	m.process = cmd
	m.done = make(chan struct{})
	done := m.done
	go func() { _ = cmd.Wait(); releaseProcess(); close(done) }()
	// Include an allowance for transferring the GGUF over a TLS RPC link.
	budget := 90 * time.Second
	if info, e := os.Stat(path); e == nil {
		budget = modelStartupBudget(info.Size())
	}
	readyCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case <-readyCtx.Done():
			err = readyCtx.Err()
			return ModelStatus{}, err
		case <-done:
			err = fmt.Errorf("model server exited before readiness")
			return ModelStatus{}, err
		case <-ticker.C:
			if !m.groupAliveLocked() {
				err = fmt.Errorf("reserved worker lost")
				return ModelStatus{}, err
			}
			q, _ := http.NewRequestWithContext(readyCtx, "GET", "http://"+m.address+"/health", nil)
			res, e := client.Do(q)
			if e != nil {
				continue
			}
			_ = res.Body.Close()
			if res.StatusCode == 200 {
				select {
				case <-done:
					err = fmt.Errorf("model server exited")
					return ModelStatus{}, err
				default:
				}
				if !m.reg.MarkReady(groupID) {
					err = fmt.Errorf("reserved worker lost before readiness")
					return ModelStatus{}, err
				}
				m.session.Load().served = true
				m.current.Group.State = "ready"
				m.current.State = "ready"
				m.runCtx, m.cancelRun = context.WithCancel(context.Background())
				return *m.current, nil
			}
		}
	}
}

func (m *ModelManager) groupAliveLocked() bool {
	for _, g := range m.reg.Groups() {
		if g.Request.ID == m.current.Group.Request.ID {
			if m.target != "" && m.current.State == "ready" && m.reg.deploymentPhase(m.target) != "ready" {
				return false
			}
			return g.State != "lost"
		}
	}
	return false
}

func (m *ModelManager) supervise(session *modelSession, req ModelRequest, done chan struct{}, last ModelStatus) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		reason := ""
		select {
		case <-session.ctx.Done():
			return
		case <-done:
			reason = "model server exited"
		case <-ticker.C:
			m.mu.Lock()
			if m.session.Load() != session || m.done != done {
				m.mu.Unlock()
				return
			}
			if !m.groupAliveLocked() {
				reason = "reserved worker lost"
			}
			m.mu.Unlock()
		}
		if reason == "" {
			continue
		}
		m.mu.Lock()
		if m.session.Load() != session || session.ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		last.State = "recovering"
		last.Group.State = "lost"
		last.LastError = reason
		m.publish(last)
		m.stopLocked()
		m.mu.Unlock()
		// A broken RPC connection can make llama-server exit before heartbeat
		// expiry. Probe only after stopping inference, and retire the exact
		// failed incarnation so scheduling can choose a different worker now.
		for _, allocation := range last.Group.Allocations {
			dialer := net.Dialer{Timeout: 500 * time.Millisecond}
			conn, err := dialer.DialContext(session.ctx, "tcp", allocation.RPC)
			if err == nil {
				conn.Close()
				continue
			}
			if session.ctx.Err() == nil {
				m.reg.Retire(allocation.WorkerID, allocation.Instance, allocation.RPC)
			}
		}

		result, nextDone, ok := m.retry(session, req, last, false)
		if !ok {
			return
		}
		last, done = result, nextDone
	}
}

// retry is shared by worker failure recovery and gateway startup restoration.
func (m *ModelManager) retry(session *modelSession, req ModelRequest, last ModelStatus, initial bool) (ModelStatus, chan struct{}, bool) {
	for {
		if session.ctx.Err() != nil {
			return ModelStatus{}, nil, false
		}
		m.mu.Lock()
		if m.session.Load() != session || session.ctx.Err() != nil {
			m.mu.Unlock()
			return ModelStatus{}, nil, false
		}
		if !initial {
			last.Attempts++
		}
		last.State = "recovering"
		m.publish(last)
		var result ModelStatus
		err := m.prepareCache(session.ctx, session, req)
		if err == nil {
			if len(m.reg.Active()) == 0 {
				err = ErrCapacity
			} else {
				result, err = m.startLocked(session.ctx, req)
			}
		}
		if err == nil && session.ctx.Err() == nil {
			if !initial {
				result.Recoveries = last.Recoveries + 1
			}
			result.Attempts = last.Attempts
			result.Restored = last.Restored
			done := m.done
			m.publish(result)
			m.mu.Unlock()
			return result, done, true
		}
		if session.ctx.Err() != nil {
			m.stopLocked()
			m.mu.Unlock()
			return ModelStatus{}, nil, false
		}
		if err != nil {
			last.LastError = err.Error()
		}
		last.State = "waiting"
		last.Group.State = "released"
		last.Group.Allocations = nil
		last.Group.Args = nil
		m.publish(last)
		m.mu.Unlock()
		timer := time.NewTimer(time.Second)
		select {
		case <-session.ctx.Done():
			timer.Stop()
			return ModelStatus{}, nil, false
		case <-timer.C:
		}
	}
}
func (m *ModelManager) publish(status ModelStatus) { m.status.Store(&status) }

func (m *ModelManager) stopLocked() {
	if m.current == nil {
		return
	}
	if m.cancelRun != nil {
		m.cancelRun()
		m.cancelRun = nil
		m.runCtx = nil
	}
	if m.process != nil {
		_ = m.process.Process.Kill()
		<-m.done
	}
	m.reg.Release(m.current.Group.Request.ID)
	m.process = nil
	m.done = nil
	m.current = nil
}

func (m *ModelManager) Stop(id string) error { return m.stop(id, false) }

// Shutdown stops inference and releases runtime resources while keeping the
// desired model for the next gateway process.
func (m *ModelManager) Shutdown() {
	_ = m.stop("", true)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.intent != nil {
		_ = m.intent.owner.Close()
		m.intent = nil
	}
}

func (m *ModelManager) stop(id string, preserve bool) error {
	session := m.session.Load()
	if session != nil {
		if id != "" && id != session.id {
			return ErrConflict
		}
		session.cancel()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if active := m.session.Load(); active != session && active != nil {
		return ErrConflict
	}
	var err error
	if !preserve && m.intent != nil {
		err = m.intent.clear(id)
	}
	m.stopLocked()
	if session != nil && session.unpin != nil {
		session.unpin()
	}
	m.session.Store(nil)
	m.status.Store(nil)
	return err
}

func (m *ModelManager) Status() (ModelStatus, bool) {
	status := m.status.Load()
	if status == nil {
		return ModelStatus{}, false
	}
	return *status, true
}

func (m *ModelManager) ReadyContext() (context.Context, bool) {
	status := m.status.Load()
	if status == nil || status.State != "ready" || !m.mu.TryLock() {
		return nil, false
	}
	defer m.mu.Unlock()
	if m.status.Load() != status || m.current == nil || m.session.Load() == nil || m.session.Load().ctx.Err() != nil || !m.groupAliveLocked() {
		return nil, false
	}
	select {
	case <-m.done:
		return nil, false
	default:
		return m.runCtx, true
	}
}

func ModelErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, ErrCapacity):
		return http.StatusServiceUnavailable
	case errors.Is(err, modelcache.ErrBusy), errors.Is(err, modelcache.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, modelcache.ErrIntegrity):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

// StartOwned starts a child with the same parent-death policy as model servers.
// Call release after Wait returns.
func StartOwned(cmd *exec.Cmd) (release func(), err error) { return startModelProcess(cmd) }

func (s *modelSession) modelHash(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return "", err
	}
	if s != nil && s.info != nil && os.SameFile(st, s.info) && st.Size() == s.info.Size() && st.ModTime() == s.info.ModTime() {
		return s.digest, nil
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		n, e := file.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(st, after) || st.Size() != after.Size() || !st.ModTime().Equal(after.ModTime()) {
		return "", fmt.Errorf("model changed while hashing")
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if s != nil {
		s.info = st
		s.digest = digest
	}
	return digest, nil
}

func modelStartupBudget(size int64) time.Duration {
	return 90*time.Second + time.Duration(min(int64(510), max(int64(0), size)/(24<<20)))*time.Second
}
