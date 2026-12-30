package control

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type WorkerPolicy struct {
	Threads  int   `json:"threads"`
	Limit    int64 `json:"limit_mib"`
	Stopped  bool  `json:"stopped"`
	Excluded bool  `json:"excluded"`
}

type ManagedWorker struct {
	WorkerPolicy
	RuntimeTask  *RuntimeTask `json:"runtime_task,omitempty"`
	CacheCommand *DiskCommand `json:"cache_command,omitempty"`
	ID           string       `json:"id"`
	Device       string       `json:"device"`
	PhysicalID   string       `json:"physical_id,omitempty"`
	Locked       bool         `json:"locked"`
	Running      bool         `json:"running"`
	Restarts     int          `json:"restarts"`
	Reserved     int64        `json:"reserved_mib"`
}

func policyKey(host string, s ManagedWorker) string {
	return strings.ToLower(host) + "\x00" + s.ID + "\x00" + s.PhysicalID
}

// Upgrading a node that previously lacked nvidia-smi must not lift a
// stop, exclusion or memory limit when the worker first reports a UUID.
func (r *Registry) workerPolicy(host string, s ManagedWorker) (WorkerPolicy, bool) {
	p, ok := r.policies[policyKey(host, s)]
	if !ok && s.PhysicalID != "" {
		s.PhysicalID = ""
		p, ok = r.policies[policyKey(host, s)]
	}
	return p, ok
}

func (r *Registry) nodeViewLocked(n Node) Node {
	n.Managed = append([]ManagedWorker(nil), n.Managed...)
	n.RAMReserved, n.VRAMReserved = 0, 0
	used := map[string]int64{}
	for _, g := range r.groups {
		for _, a := range g.Allocations {
			if !strings.EqualFold(a.HostID, n.HostID) {
				continue
			}
			if a.Device == "CPU" {
				n.RAMReserved += a.ReservedMiB
			} else {
				n.VRAMReserved += a.ReservedMiB
			}
			used[a.WorkerID] += a.ReservedMiB
		}
	}
	for i, s := range n.Managed {
		if p, ok := r.workerPolicy(n.HostID, s); ok {
			s.WorkerPolicy = p
		}
		s.Reserved = used[s.ID]
		n.Managed[i] = s
	}
	return n
}

func (r *Registry) LoadPolicies(dir string) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	r.policyFile = filepath.Join(dir, "node-policies-v1.json")
	data, err := os.ReadFile(r.policyFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var policies map[string]WorkerPolicy
	if json.Unmarshal(data, &policies) != nil || policies == nil {
		return errors.New("invalid node policies")
	}
	for _, p := range policies {
		if p.Limit < 0 || p.Limit > 1<<30 || p.Threads < 0 || p.Threads > 4096 {
			return errors.New("invalid worker settings")
		}
	}
	r.policies = policies
	return nil
}
func (r *Registry) setPolicyLocked(host, id, action string) int {
	return r.changePolicyLocked(host, id, action, WorkerPolicy{})
}
func (r *Registry) changePolicyLocked(host, id, action string, settings WorkerPolicy) int {
	n, ok := r.nodes[host]
	if !ok {
		return 404
	}
	for _, s := range r.nodeViewLocked(n).Managed {
		if s.ID != id {
			continue
		}
		if s.Locked {
			return 403
		}
		if (action == "stop" || action == "exclude") && s.Reserved > 0 {
			return 409
		}
		switch action {
		case "configure":
			if !s.Stopped || s.Running || s.Reserved > 0 {
				return 409
			}
			if settings.Limit < 0 || settings.Limit > 1<<30 || settings.Threads < 0 || settings.Threads > min(n.Threads, 4096) || (s.Device != "CPU" && settings.Threads != 0) {
				return 400
			}
			s.Threads, s.Limit = settings.Threads, settings.Limit
		case "start":
			if s.Excluded {
				return 409
			}
			s.Stopped = false
		case "stop":
			s.Stopped = true
		case "allow", "exclude":
			if s.Device == "CPU" {
				return 400
			}
			s.Excluded = action == "exclude"
		default:
			return 400
		}
		next := maps.Clone(r.policies)
		next[policyKey(host, s)] = s.WorkerPolicy
		if r.policyFile != "" && writeStateJSON(r.policyFile, next) != nil {
			return 500
		}
		r.policies = next
		return 204
	}
	return 404
}

// The scheduler holds the registry lock from policy checks through commit.
func (r *Registry) nodeCapacityLocked(w Worker, free, headroom int64) int64 {
	n, ok := r.nodes[strings.ToLower(w.HostID)]
	if !ok || time.Since(n.Seen) >= 20*time.Second || len(n.Managed) == 0 {
		if w.Managed {
			return 0
		}
		return max(int64(0), free-headroom)
	}
	d := w.Devices[0]
	matched := false
	var limit int64
	for _, s := range n.Managed {
		if p, ok := r.workerPolicy(n.HostID, s); ok {
			s.WorkerPolicy = p
		}
		if s.ID == w.ID {
			matched = true
			limit = s.Limit
			if s.PhysicalID != "" && d.PhysicalID != "" && !strings.EqualFold(s.PhysicalID, d.PhysicalID) {
				return 0
			}
			if s.Device != d.Name || s.Stopped || s.Excluded || s.Locked || !s.Running {
				return 0
			}
		}
	}
	if w.Managed && !matched {
		return 0
	}
	if d.Name == "CPU" {
		free = min(free, n.Free)
		if n.RAMLimit > 0 {
			free = min(free, n.RAMLimit)
		}
		return free
	}
	seen := false
	for _, gpu := range n.GPUs {
		if gpu.PhysicalID != "" && d.PhysicalID != "" {
			if !strings.EqualFold(gpu.PhysicalID, d.PhysicalID) {
				if gpu.Description == d.Name {
					return 0
				}
				continue
			}
		} else if gpu.Description != d.Name {
			continue
		}
		seen = true
		free = min(free, gpu.measuredFree())
	}
	// A failed inventory cannot elevate an old WSL/CUDA budget.
	if w.Managed && d.VRAM != nil && d.VRAM.Source == "nvidia-smi" && !seen {
		return 0
	}
	free = max(int64(0), free-headroom)
	if n.VRAMLimit > 0 {
		free = min(free, n.VRAMLimit)
	}
	if limit > 0 {
		free = min(free, limit)
	}
	return free
}
