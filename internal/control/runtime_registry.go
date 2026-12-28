package control

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type runtimeRegistry struct {
	ctx        context.Context
	history    []rolloutRecord
	canaryFile string
	manager    *RuntimeManager
	catalog    []bundle
	dir, epoch string
	changing   bool
	message    string
}

func NewRuntimeManager(root, catalog, gateway string) *RuntimeManager {
	return &RuntimeManager{root: root, catalog: catalog, gateway: gateway, path: os.Getenv("PATH"), libs: os.Getenv("LD_LIBRARY_PATH")}
}
func (m *RuntimeManager) Join(ctx context.Context) error {
	if m.gateway == "" {
		return m.Boot(ctx)
	}
	m.Status.Central = true
	m.Status.Message = "중앙 버전 대기"
	m.Status.CUDA, m.Status.Vulkan = hardware(ctx)
	return os.MkdirAll(m.root, 0700)
}
func (m *RuntimeManager) Central() bool    { return m.gateway != "" }
func (m *RuntimeManager) RetryReady() bool { return !m.Status.Busy && m.Status.Digest != "" }

func matchRuntime(entries []bundle, version, osName, arch string, cuda, vulkan bool) bundle {
	for _, backend := range []string{"cuda", "vulkan", "cpu"} {
		if backend == "cuda" && !cuda || backend == "vulkan" && !vulkan {
			continue
		}
		for _, b := range entries {
			if b.Version == version && b.OS == osName && b.Arch == arch && b.Backend == backend {
				return b
			}
		}
	}
	return bundle{}
}
func (rr *runtimeRegistry) target(n Node) bundle {
	if n.Runtime == nil || !n.Runtime.Central {
		return bundle{}
	}
	return matchRuntime(rr.catalog, rr.manager.Current.Version, n.OS, n.Arch, n.Runtime.CUDA, n.Runtime.Vulkan)
}
func (r *Registry) compatibleLocked(w Worker) bool {
	rr := r.runtime
	if rr == nil {
		return true
	}
	n := r.nodes[strings.ToLower(w.HostID)]
	b := rr.target(n)
	if rr.changing || b.SHA256 == "" || b.SHA256 != w.RuntimeSHA || n.Runtime.Busy || n.Runtime.Digest != b.SHA256 || time.Since(n.Seen) > 20*time.Second {
		return false
	}
	for _, s := range n.Managed {
		if s.ID == w.ID && s.Running && !s.Stopped && !s.Excluded && !s.Locked {
			return true
		}
	}
	return false
}
func (r *Registry) runtimeTaskLocked(n Node) *RuntimeTask {
	rr := r.runtime
	if rr == nil || n.Runtime == nil || !n.Runtime.Central {
		return nil
	}
	b := rr.target(n)
	if b.SHA256 == "" || n.Runtime.Digest == b.SHA256 {
		return nil
	}
	b.URL = "" // Agent only downloads from its configured gateway.
	return &RuntimeTask{ID: rr.epoch, Instance: n.Instance, Action: "sync", Package: b}
}
func (r *Registry) serverExecutable(fallback string) (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runtime == nil {
		return fallback, ""
	}
	dir := r.runtime.dir
	exe := "llama-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	return filepath.Join(dir, exe), dir
}

func (r *Registry) OpenRuntimeRegistry(ctx context.Context, file, state string, canary ...string) error {
	if file == "" {
		return nil
	}
	if state == "" {
		return errors.New("registry requires model state directory")
	}
	root, e := filepath.Abs(filepath.Join(state, "runtime-registry"))
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	rr := &runtimeRegistry{manager: NewRuntimeManager(root, file, ""), epoch: rand.Text()}
	rr.ctx = ctx
	if len(canary) > 0 && canary[0] != "" {
		rr.canaryFile, e = filepath.Abs(canary[0])
		if e != nil {
			return e
		}
	}
	if data, err := os.ReadFile(rr.journalPath()); err == nil {
		if e = json.Unmarshal(data, &rr.history); e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if e = json.Unmarshal(raw, &rr.catalog); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, b := range rr.catalog {
		k := strings.Join([]string{b.Version, b.OS, b.Arch, b.Backend}, "/")
		if !validBundle(b) || seen[k] || seen[b.SHA256] {
			return fmt.Errorf("invalid or duplicate registry entry %s", k)
		}
		seen[k] = true
		seen[b.SHA256] = true
	}
	m := rr.manager
	s := installed{}
	raw, e = os.ReadFile(filepath.Join(root, "state.json"))
	if os.IsNotExist(e) {
		s.Current, e = m.candidate(ctx, false)
	} else if e == nil {
		e = json.Unmarshal(raw, &s)
	}
	if e != nil {
		return e
	}
	if !seen[s.Current.SHA256] {
		return errors.New("active package absent from registry")
	}
	for _, b := range rr.catalog {
		if b.SHA256 == s.Current.SHA256 {
			s.Current = b
		}
	}
	rr.dir, e = m.install(ctx, s)
	if e != nil {
		return e
	}
	m.installed = s
	r.runtime = rr
	return nil
}
func (r *Registry) RuntimeRoutes(mux *http.ServeMux, token string) {
	rr := r.runtime
	mux.HandleFunc("GET /internal/runtimes", func(w http.ResponseWriter, q *http.Request) {
		if !Authorized(q, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if rr == nil {
			JSON(w, 200, map[string]bool{"enabled": false})
			return
		}
		r.mu.Lock()
		versions := []string{}
		seen := map[string]bool{}
		for _, b := range rr.catalog {
			if b.OS == runtime.GOOS && b.Arch == runtime.GOARCH && !seen[b.Version] {
				versions = append(versions, b.Version)
				seen[b.Version] = true
			}
		}
		m := rr.manager
		result := map[string]any{"enabled": true, "history": rr.history, "canary": rr.canaryFile != "", "current": m.Current.Version, "previous": m.Previous.Version, "backend": m.Current.Backend, "versions": versions, "busy": rr.changing, "reserved": len(r.groups), "message": rr.message}
		r.mu.Unlock()
		JSON(w, 200, result)
	})
	if rr == nil {
		return
	}
	mux.HandleFunc("GET /internal/runtimes/packages/{hash}", func(w http.ResponseWriter, q *http.Request) {
		if !Authorized(q, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		for _, b := range rr.catalog {
			if b.SHA256 != q.PathValue("hash") {
				continue
			}
			p, e := fetch(q.Context(), rr.manager.root, b)
			if e != nil {
				http.Error(w, "package unavailable", 502)
				return
			}
			http.ServeFile(w, q, p)
			return
		}
		http.NotFound(w, q)
	})
	mux.HandleFunc("POST /internal/runtimes", func(w http.ResponseWriter, q *http.Request) {
		if !Authorized(q, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var req struct{ Version, Current, Action string }
		if json.NewDecoder(http.MaxBytesReader(w, q.Body, 1024)).Decode(&req) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		cuda, vk := hardware(q.Context())
		r.mu.Lock()
		m := rr.manager
		if rr.changing || len(r.groups) > 0 || req.Current != m.Current.Version {
			r.mu.Unlock()
			http.Error(w, "version changed or reservations active", 409)
			return
		}
		if req.Action == "retry" {
			rr.epoch = rand.Text()
			r.mu.Unlock()
			w.WriteHeader(204)
			return
		}
		if req.Action != "activate" && req.Action != "check" && req.Action != "rollback" {
			r.mu.Unlock()
			http.Error(w, "invalid action", 400)
			return
		}
		if req.Action == "rollback" {
			req.Version = m.Previous.Version
		}
		next := matchRuntime(rr.catalog, req.Version, runtime.GOOS, runtime.GOARCH, cuda, vk)
		if next.SHA256 == "" || next.Version == m.Current.Version {
			r.mu.Unlock()
			http.Error(w, "invalid target", 400)
			return
		}
		for _, n := range r.nodes {
			if time.Since(n.Seen) < 20*time.Second && n.Runtime != nil && n.Runtime.Central && matchRuntime(rr.catalog, req.Version, n.OS, n.Arch, n.Runtime.CUDA, n.Runtime.Vulkan).SHA256 == "" {
				r.mu.Unlock()
				http.Error(w, "missing node package", 409)
				return
			}
		}
		s := installed{next, m.Current}
		rr.changing = true
		rr.message = "RPC 양방향 사전 검사 중"
		nodes := r.rolloutNodesLocked()
		r.mu.Unlock()
		go r.rollout(req.Action, s, nodes)
		JSON(w, 202, map[string]bool{"accepted": true})
	})
}
