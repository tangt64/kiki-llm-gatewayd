package control

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// VRAMSample preserves both source readings. -1 denotes an unavailable
// source. Zero is a real measurement and must never trigger fallback.
type VRAMSample struct {
	Source     string `json:"source"`
	HostMiB    int64  `json:"host_mib"`
	BackendMiB int64  `json:"backend_mib"`
}

type Device struct {
	VRAM        *VRAMSample `json:"vram,omitempty"`
	PhysicalID  string      `json:"physical_id,omitempty"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	TotalMiB    int64       `json:"total_mib"`
	FreeMiB     int64       `json:"free_mib"`
}

func (d Device) measuredFree() int64 {
	free := d.FreeMiB
	if d.VRAM == nil {
		return free
	}
	v := d.VRAM
	switch v.Source {
	case "nvidia-smi":
		if v.HostMiB < 0 || v.HostMiB > d.TotalMiB || v.BackendMiB < -1 {
			return 0
		}
		free = min(free, v.HostMiB)
		if v.BackendMiB >= 0 {
			free = min(free, v.BackendMiB)
		}
	case "llama.cpp":
		if v.BackendMiB < 0 {
			return 0
		}
		free = min(free, v.BackendMiB)
	default:
		return 0
	}
	return free
}

type Link struct {
	RTT  float64   `json:"rtt_ms"`
	MBps float64   `json:"mib_s"`
	At   time.Time `json:"at"`
}
type Worker struct {
	RuntimeSHA     string          `json:"runtime_sha,omitempty"`
	Managed        bool            `json:"agent_managed,omitempty"`
	Links          map[string]Link `json:"links,omitempty"`
	Disk           *DiskStatus     `json:"disk,omitempty"`
	DirectOnly     bool            `json:"direct_only,omitempty"`
	Serve          string          `json:"serve,omitempty"`
	CPUQuotaMiB    int64           `json:"cpu_quota_mib,omitempty"`
	ID             string          `json:"id"`
	Instance       string          `json:"instance,omitempty"`
	HostID         string          `json:"host_id,omitempty"`
	RPC            string          `json:"rpc"`
	Devices        []Device        `json:"devices"`
	Seen           time.Time       `json:"seen"`
	TelemetryAgeMS int64           `json:"telemetry_age_ms,omitempty"`
	Measured       time.Time       `json:"measured"`
}

type Registry struct {
	coordinators map[string]coordRoute
	runtime      *runtimeRegistry
	policyFile   string
	nodes        map[string]Node
	policies     map[string]WorkerPolicy
	headroom     int64
	commands     map[string]DiskCommand
	jobs         map[string]*Deployment
	mu           sync.Mutex
	workers      map[string]Worker
	ttl          time.Duration
	groups       map[string]*Group
}

const TelemetryTTL = 30 * time.Second

// Retire removes only the exact worker incarnation which stopped.
func (r *Registry) Retire(id, instance, rpc string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.workers[id]
	if !ok || w.Instance != instance || w.RPC != rpc {
		return false
	}
	r.markLostLocked(id)
	delete(r.workers, id)
	return true
}

func NewRegistry(ttl time.Duration) *Registry {
	return &Registry{jobs: map[string]*Deployment{}, workers: make(map[string]Worker), ttl: ttl, groups: make(map[string]*Group)}
}

func (r *Registry) Update(w Worker) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	if old, ok := r.workers[w.ID]; ok && (old.DirectOnly != w.DirectOnly || old.Instance != w.Instance || old.Serve != w.Serve || old.RPC != w.RPC || old.HostID != w.HostID || !sameDevice(old.Devices, w.Devices)) {
		r.markLostLocked(w.ID)
	}
	w.Seen = time.Now().UTC()
	age := w.TelemetryAgeMS
	if age < 0 || age > int64((24*time.Hour)/time.Millisecond) {
		age = int64((24 * time.Hour) / time.Millisecond)
	}
	w.Measured = w.Seen.Add(-time.Duration(age) * time.Millisecond)
	if len(w.Devices) == 1 && w.Devices[0].VRAM != nil {
		d := w.Devices[0]
		d.FreeMiB = d.measuredFree()
		w.Devices = []Device{d}
	}
	r.workers[w.ID] = w
}

func sameDevice(a, b []Device) bool {
	return len(a) == 1 && len(b) == 1 && a[0].Name == b[0].Name
}

func (r *Registry) Active() []Worker {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	out := make([]Worker, 0, len(r.workers))
	for _, w := range r.workers {
		out = append(out, w)
	}
	return out
}

func Authorized(r *http.Request, token string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) == 1
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
