package control

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

// A node is inventory only. It never constitutes a schedulable RPC endpoint.
type RuntimeStatus struct {
	Digest     string `json:"digest,omitempty"`
	Central    bool   `json:"central,omitempty"`
	CUDA       bool   `json:"cuda,omitempty"`
	Vulkan     bool   `json:"vulkan,omitempty"`
	Target     string `json:"target,omitempty"`
	Compatible bool   `json:"compatible"`
	Current    string `json:"current"`
	Previous   string `json:"previous"`
	Message    string `json:"message"`
	Busy       bool   `json:"busy"`
	Ack        string `json:"ack"`
}
type RuntimeTask struct {
	ID, Action, Instance string
	Package              bundle
}
type Node struct {
	Runtime      *RuntimeStatus  `json:"runtime,omitempty"`
	Disk         *DiskStatus     `json:"disk,omitempty"`
	Instance     string          `json:"instance,omitempty"`
	Managed      []ManagedWorker `json:"managed,omitempty"`
	RAMLimit     int64           `json:"ram_limit_mib,omitempty"`
	VRAMLimit    int64           `json:"vram_limit_mib,omitempty"`
	RAMReserved  int64           `json:"ram_reserved_mib"`
	VRAMReserved int64           `json:"vram_reserved_mib"`
	HostID       string          `json:"host_id"`
	OS           string          `json:"os"`
	Arch         string          `json:"arch"`
	CPU          string          `json:"cpu"`
	Threads      int             `json:"logical_cpus"`
	Total        int64           `json:"ram_total_mib"`
	Free         int64           `json:"ram_available_mib"`
	GPUs         []Device        `json:"gpus"`
	Probe        string          `json:"gpu_probe"`
	Seen         time.Time       `json:"seen"`
}

func (n Node) valid() bool {
	if n.RAMLimit < 0 || n.VRAMLimit < 0 || len(n.Managed) > 129 {
		return false
	}
	ids := map[string]bool{}
	for _, s := range n.Managed {
		if s.ID == "" || len(s.ID) > 128 || s.Device == "" || ids[s.ID] {
			return false
		}
		ids[s.ID] = true
	}
	if strings.TrimSpace(n.HostID) == "" || len(n.HostID) > 128 || n.CPU == "" || n.OS == "" || n.Arch == "" || n.Threads < 1 || n.Total <= 0 || n.Free < 0 || n.Free > n.Total || len(n.GPUs) > 128 {
		return false
	}
	for _, d := range n.GPUs {
		if d.Name == "" || d.TotalMiB <= 0 || d.FreeMiB < 0 || d.FreeMiB > d.TotalMiB {
			return false
		}
	}
	return true
}

func (reg *Registry) RegisterNodes(mux *http.ServeMux, token string, now func() time.Time) {
	mu := &reg.mu
	reg.nodes = map[string]Node{}
	reg.policies = map[string]WorkerPolicy{}
	pending := map[string]*RuntimeTask{}
	nodes := reg.nodes
	expire := func(t time.Time) {
		for id, n := range nodes {
			if t.Sub(n.Seen) >= 20*time.Second {
				delete(pending, id)
				delete(nodes, id)
			}
		}
	}
	mux.HandleFunc("POST /internal/nodes/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if !Authorized(r, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var n Node
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		if dec.Decode(&n) != nil || !n.valid() {
			http.Error(w, "invalid inventory", 400)
			return
		}
		mu.Lock()
		n.Seen = now().UTC()
		expire(n.Seen)
		n = reg.nodeViewLocked(n)
		// A deliberately stopped child cannot send a final heartbeat on Windows.
		// Retire only an agent-owned endpoint after the agent confirms shutdown.
		for _, s := range n.Managed {
			if !s.Running && (s.Stopped || s.Excluded || s.Locked) && s.Reserved == 0 {
				if old, ok := reg.workers[s.ID]; ok && old.Managed && strings.EqualFold(old.HostID, n.HostID) {
					reg.markLostLocked(s.ID)
					delete(reg.workers, s.ID)
				}
			}
		}
		key := strings.ToLower(n.HostID)
		task := pending[key]
		if task != nil && (task.Instance != n.Instance || n.Runtime == nil || n.Runtime.Ack == task.ID) {
			delete(pending, key)
			task = nil
		}
		if reg.runtime != nil && n.Runtime != nil && n.Runtime.Central {
			task = reg.runtimeTaskLocked(n)
		}
		nodes[key] = n
		mu.Unlock()
		if len(n.Managed) > 0 {
			n.Managed = append([]ManagedWorker(nil), n.Managed...)
			n.Managed[0].RuntimeTask = task
			n.Managed[0].CacheCommand = reg.DiskTask(n.cacheWorker())
			JSON(w, 200, n.Managed)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /internal/nodes", func(w http.ResponseWriter, r *http.Request) {
		if !Authorized(r, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		mu.Lock()
		expire(now())
		list := make([]Node, 0, len(nodes))
		for _, n := range nodes {
			if rr := reg.runtime; rr != nil && n.Runtime != nil {
				status := *n.Runtime
				n.Runtime = &status
				status.Target = rr.manager.Current.Version
				b := rr.target(n)
				status.Compatible = b.SHA256 != "" && b.SHA256 == status.Digest && !status.Busy && !rr.changing
				if b.SHA256 == "" {
					status.Message = "호환 패키지 없음 또는 중앙 관리 미설정"
				}
			}
			list = append(list, reg.nodeViewLocked(n))
		}
		mu.Unlock()
		sort.Slice(list, func(i, j int) bool { return list[i].HostID < list[j].HostID })
		JSON(w, 200, list)
	})
	mux.HandleFunc("POST /internal/nodes/control", func(w http.ResponseWriter, r *http.Request) {
		if !Authorized(r, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var cmd struct {
			WorkerPolicy
			Host   string `json:"host_id"`
			Worker string `json:"worker"`
			Action string `json:"action"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&cmd) != nil {
			http.Error(w, "invalid command", 400)
			return
		}
		mu.Lock()
		expire(now())
		key := strings.ToLower(cmd.Host)
		n := reg.nodeViewLocked(nodes[key])
		if pending[key] != nil || n.Runtime != nil && n.Runtime.Busy {
			mu.Unlock()
			http.Error(w, "runtime busy", 409)
			return
		}
		if cmd.Action == "update" || cmd.Action == "rollback" {
			ok := n.Runtime != nil && !n.Runtime.Central && len(n.Managed) > 0 && n.Instance != "" && cmd.Worker == n.Instance && (cmd.Action != "rollback" || n.Runtime.Previous != "")
			for _, s := range n.Managed {
				if s.Running || s.Reserved > 0 || !(s.Stopped || s.Excluded || s.Locked) {
					ok = false
				}
			}
			if ok {
				pending[key] = &RuntimeTask{ID: rand.Text(), Action: cmd.Action, Instance: n.Instance}
			}
			mu.Unlock()
			if !ok {
				http.Error(w, "stop workers before changing runtime", 409)
				return
			}
			w.WriteHeader(202)
			return
		}
		status := reg.changePolicyLocked(strings.ToLower(cmd.Host), cmd.Worker, cmd.Action, cmd.WorkerPolicy)
		mu.Unlock()
		if status != 204 {
			http.Error(w, http.StatusText(status), status)
			return
		}
		w.WriteHeader(status)
	})
}

// ForgetNode removes inventory immediately when a node credential is revoked.
func (reg *Registry) ForgetNode(host string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	delete(reg.nodes, strings.ToLower(host))
}
