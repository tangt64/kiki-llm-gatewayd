package control

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrCapacity = errors.New("insufficient available memory")
var ErrConflict = errors.New("reservation ID already used")
var ErrInvalid = errors.New("invalid reservation request")

// All estimates are MiB. LayerMiB includes each layer's KV and weights.
// OverheadMiB is reserved separately on every participating device.
type Request struct {
	Embedding   uint64 `json:"embedding,omitempty"`
	CPUOnly     bool   `json:"cpu_only,omitempty"`
	GPULayers   int    `json:"gpu_layers,omitempty"`
	Target      string `json:"target,omitempty"`
	ID          string `json:"id"`
	Model       string `json:"model"`
	Layers      int    `json:"layers"`
	LayerMiB    int64  `json:"layer_mib"`
	OutputMiB   int64  `json:"output_mib"`
	OverheadMiB int64  `json:"overhead_mib"`
	AllowCPU    bool   `json:"allow_cpu"`
}

type Allocation struct {
	WorkerID    string `json:"worker_id"`
	Instance    string `json:"instance,omitempty"`
	HostID      string `json:"host_id"`
	RPC         string `json:"rpc"`
	Device      string `json:"device"`
	Layers      int    `json:"layers"`
	Output      bool   `json:"output"`
	ReservedMiB int64  `json:"reserved_mib"`
}

type VRAMBudget struct {
	WorkerID    string `json:"worker_id"`
	HostMiB     int64  `json:"host_mib"`
	BackendMiB  int64  `json:"backend_mib"`
	BudgetMiB   int64  `json:"budget_mib"`
	ReservedMiB int64  `json:"reserved_mib"`
}

type Group struct {
	VRAM        []VRAMBudget `json:"vram,omitempty"`
	Coordinator string       `json:"coordinator_host,omitempty"`
	Network     *NetworkPlan `json:"network,omitempty"`
	Physical    []string     `json:"physical,omitempty"`
	Decision    *Decision    `json:"decision,omitempty"`
	Request     Request      `json:"request"`
	State       string       `json:"state"`
	Allocations []Allocation `json:"allocations"`
	Args        []string     `json:"llama_args"`
}

func (r *Registry) markLostLocked(id string) {
	for _, g := range r.groups {
		for _, a := range g.Allocations {
			if a.WorkerID == id {
				g.State = "lost"
				break
			}
		}
	}
}

func (r *Registry) expireLocked() {
	for id, w := range r.workers {
		if time.Since(w.Seen) > r.ttl {
			r.markLostLocked(id)
			delete(r.workers, id)
		}
	}
}

func copyGroup(g *Group) Group {
	out := *g
	out.VRAM = append([]VRAMBudget(nil), g.VRAM...)
	out.Physical = append([]string(nil), g.Physical...)
	out.Allocations = append([]Allocation(nil), g.Allocations...)
	out.Args = append([]string(nil), g.Args...)
	return out
}

func (r *Registry) Groups() []Group {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	out := make([]Group, 0, len(r.groups))
	for _, g := range r.groups {
		out = append(out, copyGroup(g))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Request.ID < out[j].Request.ID })
	return out
}

func (r *Registry) Release(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if g := r.groups[id]; g != nil && g.Request.Target != "" {
		delete(r.jobs, g.Request.Target)
	}
	delete(r.groups, id)
}

func (r *Registry) MarkReady(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	g, ok := r.groups[id]
	if !ok || g.State != "reserved" {
		return false
	}
	g.State = "ready"
	return true
}

type candidate struct {
	id, instance, host, rpc, device string
	free                            int64
}

// Reserve is atomic with worker updates, expiry and release.
// A worker exposes one RPC device. Each endpoint is exclusively reserved.
func (r *Registry) Reserve(req Request) (Group, error) {
	return r.reserve(req, nil)
}

func (r *Registry) reserve(req Request, profile *BenchReport) (Group, error) {
	return r.reserveGuarded(req, profile, nil)
}

func (r *Registry) reserveGuarded(req Request, profile *BenchReport, guard scaleGuard) (Group, error) {
	return r.reserveTarget(req, profile, guard, "")
}
func (r *Registry) reserveTarget(req Request, profile *BenchReport, guard scaleGuard, target string) (Group, error) {
	if req.GPULayers < 0 || req.GPULayers > req.Layers || (req.GPULayers > 0 && (req.Target != "" || (!req.AllowCPU && req.GPULayers < req.Layers))) || req.ID == "" || len(req.ID) > 128 || req.Model == "" || req.Layers < 1 || req.Layers > 4096 ||
		req.LayerMiB < 1 || req.LayerMiB > 1<<30 || req.OutputMiB < 1 || req.OutputMiB > 1<<30 ||
		req.OverheadMiB < 0 || req.OverheadMiB > 1<<30 {
		return Group{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	if old, ok := r.groups[req.ID]; ok {
		if old.Request != req {
			return Group{}, ErrConflict
		}
		return copyGroup(old), nil
	}
	excluded := map[string]bool{}
	if target != "" {
		for _, w := range r.workers {
			key := physicalKey(w)
			if !strings.Contains(" + "+target+" + ", " + "+key+" + ") {
				excluded[key] = true
			}
		}
	}
	reason := ""
	for {
		group, err := r.planLocked(req, profile, excluded)
		if err != nil {
			if reason != "" {
				return Group{}, errors.New(reason)
			}
			return Group{}, err
		}
		if target != "" && scaleDevices(group.Physical) != target {
			return Group{}, ErrCapacity
		}
		block := guard[scaleDevices(group.Physical)]
		if block == "" {
			r.groups[req.ID] = &group
			return copyGroup(&group), nil
		}
		reason = block
		for _, key := range group.Physical {
			excluded[key] = true
		}
	}
}

// Driver UUIDs identify the same physical GPU even when multiple agents
// on a host advertise it using different logical host names.
func reservationKey(key string) string {
	if i := strings.LastIndex(key, "/gpu/gpu-"); i >= 0 {
		return key[i:]
	}
	return key
}

func (r *Registry) planLocked(req Request, profile *BenchReport, excluded map[string]bool) (Group, error) {
	busyID, busyRPC, busyDevice := map[string]bool{}, map[string]bool{}, map[string]bool{}
	cpuReserved := map[string]int64{}
	for _, g := range r.groups {
		for i, key := range g.Physical {
			if i < len(g.Allocations) && g.Allocations[i].Device != "CPU" {
				busyDevice[reservationKey(key)] = true
			}
		}
		for _, a := range g.Allocations {
			busyID[a.WorkerID] = true
			busyRPC[a.RPC] = true
			if strings.EqualFold(a.Device, "CPU") {
				cpuReserved[strings.ToLower(a.HostID)] += a.ReservedMiB
			} else {
				busyDevice[a.HostID+"\x00"+a.Device] = true
			}
		}
	}
	cpuFree := map[string]int64{}
	gpuFree := map[string]int64{}
	for _, w := range r.workers {
		if len(w.Devices) != 1 || time.Since(w.Measured) > TelemetryTTL {
			continue
		}
		d := w.Devices[0]
		if !strings.EqualFold(d.Name, "CPU") {
			key := reservationKey(physicalKey(w))
			if prev, ok := gpuFree[key]; !ok || d.FreeMiB < prev {
				gpuFree[key] = d.FreeMiB
			}
			continue
		}
		if d.FreeMiB < 0 || d.FreeMiB > d.TotalMiB {
			continue
		}
		host := w.HostID
		if host == "" {
			host = w.ID
		}
		host = strings.ToLower(host)
		if free, ok := cpuFree[host]; !ok || d.FreeMiB < free {
			cpuFree[host] = d.FreeMiB
		}
	}
	var candidates []candidate
	for _, w := range r.workers {
		if excluded[physicalKey(w)] {
			continue
		}
		if !r.compatibleLocked(w) {
			continue
		}
		if w.DirectOnly && req.Target == "" {
			continue
		}
		if req.Target != "" && (w.ID != req.Target || w.Serve == "") {
			continue
		}
		if req.CPUOnly && (len(w.Devices) != 1 || !strings.EqualFold(w.Devices[0].Name, "CPU")) {
			continue
		}
		if busyID[w.ID] || busyRPC[w.RPC] || len(w.Devices) != 1 || time.Since(w.Measured) > TelemetryTTL {
			continue
		}
		d := w.Devices[0]
		host := w.HostID
		if host == "" {
			host = w.ID
		}
		if busyDevice[host+"\x00"+d.Name] || (!strings.EqualFold(d.Name, "CPU") && busyDevice[reservationKey(physicalKey(w))]) {
			continue
		}
		if d.FreeMiB < 0 || d.FreeMiB > d.TotalMiB || (!req.AllowCPU && strings.EqualFold(d.Name, "CPU")) {
			continue
		}
		var headroom int64
		if !strings.EqualFold(d.Name, "CPU") {
			d.FreeMiB = min(d.FreeMiB, gpuFree[reservationKey(physicalKey(w))])
			headroom = r.headroom
		}
		free, device := r.nodeCapacityLocked(w, d.FreeMiB, headroom), d.Name
		if free <= 0 {
			continue
		}
		if strings.EqualFold(device, "CPU") {
			device = "CPU"
			hostKey := strings.ToLower(host)
			cpuFree[hostKey] = min(cpuFree[hostKey], free)
			free = cpuFree[hostKey] - cpuReserved[hostKey]
			cpuFree[host], cpuReserved[host] = cpuFree[hostKey], cpuReserved[hostKey]
			if w.CPUQuotaMiB > 0 && free > w.CPUQuotaMiB {
				free = w.CPUQuotaMiB
			}
			if free < req.OverheadMiB {
				continue
			}
		}
		candidates = append(candidates, candidate{w.ID, w.Instance, host, w.RPC, device, free})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].free != candidates[j].free {
			return candidates[i].free > candidates[j].free
		}
		return candidates[i].id < candidates[j].id
	})
	// Deduplicate aliases for one RPC endpoint.
	unique := candidates[:0]
	for _, c := range candidates {
		key := reservationKey(physicalKey(r.workers[c.id]))
		// Only explicitly budgeted CPU processes may split a single model on one host.
		if c.device == "CPU" && r.workers[c.id].CPUQuotaMiB > 0 {
			key += "\x00" + c.id
		}
		if !busyRPC[c.rpc] && !busyDevice[key] {
			unique = append(unique, c)
			busyRPC[c.rpc] = true
			busyDevice[reservationKey(key)] = true
		}
	}
	candidates = unique
	var best []Allocation
	var decision *Decision
	if profile != nil {
		best, decision = chooseMeasured(req, profile, candidates)
	}
	flexible := best == nil && req.GPULayers == 0
	fit := candidates[:0]
	for _, c := range candidates {
		if c.free >= req.OverheadMiB {
			fit = append(fit, c)
		}
	}
	candidates = fit
	var maxLayers int
	// An explicit GPU count is exact. Assign the CPU prefix first, then GPU and output.
	if req.GPULayers > 0 {
		for _, part := range []struct {
			cpu    bool
			layers int
		}{{true, req.Layers - req.GPULayers}, {false, req.GPULayers}} {
			if part.layers == 0 {
				continue
			}
			need := req.OverheadMiB + int64(part.layers)*req.LayerMiB
			if !part.cpu {
				need += req.OutputMiB
			}
			found := false
			for _, d := range candidates {
				if (d.device == "CPU") != part.cpu || d.free < need {
					continue
				}
				best = append(best, Allocation{d.id, d.instance, d.host, d.rpc, d.device, part.layers, !part.cpu, need})
				found = true
				break
			}
			if !found {
				return Group{}, fmt.Errorf("%w: exact split needs CPU %d layers and GPU %d layers plus output", ErrCapacity, req.Layers-req.GPULayers, req.GPULayers)
			}
		}
	} else {
		if best == nil {
			// Try each feasible output owner, then fill other devices largest first.
			// The output owner is placed last to match llama.cpp layer ordering.
			for last, c := range candidates {
				if c.free-req.OverheadMiB < req.OutputMiB {
					continue
				}
				capacity := 0
				for i, d := range candidates {
					available := d.free - req.OverheadMiB
					if i == last {
						available -= req.OutputMiB
					}
					n := available / req.LayerMiB
					if n > int64(req.Layers) {
						n = int64(req.Layers)
					}
					capacity += int(n)
				}
				if capacity > maxLayers {
					maxLayers = capacity
				}
				if capacity < req.Layers {
					continue
				}
				lastLayers := int((c.free - req.OverheadMiB - req.OutputMiB) / req.LayerMiB)
				if lastLayers > req.Layers {
					lastLayers = req.Layers
				}
				left := req.Layers - lastLayers
				var plan []Allocation
				for i, d := range candidates {
					if i == last || left == 0 {
						continue
					}
					n := int((d.free - req.OverheadMiB) / req.LayerMiB)
					if n > left {
						n = left
					}
					if n == 0 {
						continue
					}
					plan = append(plan, Allocation{d.id, d.instance, d.host, d.rpc, d.device, n, false, int64(n)*req.LayerMiB + req.OverheadMiB})
					left -= n
				}
				if left != 0 {
					continue
				}
				plan = append(plan, Allocation{c.id, c.instance, c.host, c.rpc, c.device, lastLayers, true, int64(lastLayers)*req.LayerMiB + req.OutputMiB + req.OverheadMiB})
				// Worker budgets partition RAM, never multiply the physical host budget.
				used := make(map[string]int64)
				fits := true
				for _, a := range plan {
					if a.Device == "CPU" {
						key := strings.ToLower(a.HostID)
						used[key] += a.ReservedMiB
						if used[key] > cpuFree[key]-cpuReserved[key] {
							fits = false
							break
						}
					}
				}
				// Among equally small placements prefer a verified GPU for the
				// output when it can also hold at least one repeating layer.
				verified := r.workers[c.id].Devices[0].VRAM
				preferGPU := len(plan) == len(best) && len(best) > 0 && best[len(best)-1].Device == "CPU" && c.device != "CPU" && lastLayers > 0 && verified != nil && verified.Source == "nvidia-smi"
				if fits && (best == nil || len(plan) < len(best) || preferGPU) {
					best = plan
				}
			}
		}
	}
	if best == nil {
		return Group{}, fmt.Errorf("%w: requested %d layers, available capacity %d layers with output", ErrCapacity, req.Layers, maxLayers)
	}
	best, network := r.networkPlan(req, candidates, best, flexible, cpuFree, cpuReserved)
	rpc, devices, split := []string{}, []string{}, []string{}
	for i, a := range best {
		rpc = append(rpc, a.RPC)
		devices = append(devices, "RPC"+strconv.Itoa(i))
		slots := a.Layers
		if a.Output {
			slots++
		}
		split = append(split, strconv.Itoa(slots))
	}
	g := &Group{Request: req, State: "reserved", Allocations: best, Args: []string{"--rpc", strings.Join(rpc, ","), "--device", strings.Join(devices, ","), "--split-mode", "layer", "--tensor-split", strings.Join(split, ","), "--gpu-layers", "all", "--fit", "off"}}
	for _, a := range best {
		w := r.workers[a.WorkerID]
		g.Physical = append(g.Physical, physicalKey(w))
		if v := w.Devices[0].VRAM; v != nil && a.Device != "CPU" {
			for _, c := range candidates {
				if c.id == a.WorkerID {
					g.VRAM = append(g.VRAM, VRAMBudget{a.WorkerID, v.HostMiB, v.BackendMiB, c.free, a.ReservedMiB})
					break
				}
			}
		}
	}
	g.Network = network
	g.Decision = decision
	return *g, nil
}
