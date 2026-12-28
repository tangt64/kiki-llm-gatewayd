package control

import (
	"fmt"
	"time"
)

type NetworkPlan struct {
	Millis   float64 `json:"ms"`
	Payload  uint64  `json:"payload"`
	Paths    int     `json:"paths"`
	Measured bool    `json:"measured"`
	Detail   string  `json:"detail"`
}

// Compare only memory-feasible paths. The output tensor stays on the last worker.
func (r *Registry) networkPlan(req Request, cs []candidate, base []Allocation, flexible bool, free, reserved map[string]int64) ([]Allocation, *NetworkPlan) {
	if len(base) < 2 {
		return base, nil
	}
	payload := req.Embedding * 4
	if req.Embedding == 0 || req.Embedding > 1<<24 {
		payload = 16384
	}
	result := &NetworkPlan{Payload: payload, Detail: "경로 측정값 부족 · 메모리 기준 유지"}
	best := base
	now := time.Now()
	consider := func(p []Allocation) {
		ms := 0.0
		for i := 1; i < len(p); i++ {
			link, ok := r.workers[p[i-1].WorkerID].Links[p[i].WorkerID]
			age := now.Sub(link.At)
			if !ok || age < -5*time.Second || age > 2*time.Minute || link.RTT <= 0 || link.MBps <= 0 {
				return
			}
			ms += link.RTT + float64(payload)*1000/(1048576*link.MBps)
		}
		result.Paths++
		if !result.Measured || ms < result.Millis {
			result.Measured = true
			result.Millis = ms
			best = append([]Allocation(nil), p...)
		}
	}
	if flexible && len(base) == 2 {
		for _, a := range cs {
			for id, link := range r.workers[a.id].Links {
				if link.MBps <= 0 {
					continue
				}
				for _, b := range cs {
					if a.id == b.id || b.id != id {
						continue
					}
					capacity := (b.free - req.OverheadMiB - req.OutputMiB) / req.LayerMiB
					if capacity < 0 || b.free < req.OverheadMiB+req.OutputMiB || capacity >= int64(req.Layers) {
						continue
					}
					first := req.Layers - int(capacity)
					m1 := int64(first)*req.LayerMiB + req.OverheadMiB
					m2 := capacity*req.LayerMiB + req.OutputMiB + req.OverheadMiB
					if m1 > a.free {
						continue
					}
					if a.device == "CPU" && b.device == "CPU" && a.host == b.host {
						available := free[a.host] - reserved[a.host]
						if m1+m2 > available {
							continue
						}
					}
					consider([]Allocation{{a.id, a.instance, a.host, a.rpc, a.device, first, false, m1}, {b.id, b.instance, b.host, b.rpc, b.device, int(capacity), true, m2}})
				}
			}
		}
	} else if flexible && len(base) <= 7 {
		p := append([]Allocation(nil), base...)
		var walk func(int)
		walk = func(i int) {
			if i == len(p)-1 {
				consider(p)
				return
			}
			for j := i; j < len(p)-1; j++ {
				p[i], p[j] = p[j], p[i]
				walk(i + 1)
				p[i], p[j] = p[j], p[i]
			}
		}
		walk(0)
	} else {
		consider(base)
	}
	if result.Measured {
		result.Detail = fmt.Sprintf("측정 경로 %d개 · 전송 비용 추정 %.3f ms/토큰", result.Paths, result.Millis)
	}
	return best, result
}
