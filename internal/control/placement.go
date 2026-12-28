package control

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type Decision struct {
	Reason  string   `json:"reason"`
	Options []Option `json:"options,omitempty"`
}
type Option struct {
	GPU      int     `json:"gpu"`
	Speed    float64 `json:"speed"`
	Detail   string  `json:"detail"`
	Eligible bool    `json:"eligible"`
	Selected bool    `json:"selected"`
}

func readProfile(path string, req ModelRequest, digest string) *BenchReport {
	var b BenchReport
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &b) != nil || b.File != req.File || b.Context != req.Context || b.SHA256 != digest || digest == "" {
		return &BenchReport{}
	}
	return &b
}

// Called under the reservation lock after expiry, quota and exclusivity checks.
func chooseMeasured(req Request, b *BenchReport, devices []candidate) ([]Allocation, *Decision) {
	d := &Decision{Reason: "일치하는 실측 기록이 없어 가용 메모리로 배치했습니다."}
	if b.File != req.Model || req.Layers != 36 {
		return nil, d
	}
	var selected []Allocation
	rows := append([]BenchRow(nil), b.Rows...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].GPU < rows[j].GPU })
	var fastest float64
	winner := -1
	for _, row := range rows {
		if row.Status != "done" || len(row.Samples) != 3 || row.GPU < 0 || row.GPU > req.Layers {
			continue
		}
		speed, _ := median(row.Samples)
		if speed <= 0 {
			continue
		}
		opt := Option{GPU: row.GPU, Speed: speed}
		plan, detail := matchSplit(req, row, devices)
		opt.Detail = detail
		opt.Eligible = plan != nil
		if plan != nil && speed > fastest {
			fastest = speed
			winner = len(d.Options)
			selected = plan
		}
		d.Options = append(d.Options, opt)
	}
	if winner >= 0 {
		d.Options[winner].Selected = true
		d.Reason = fmt.Sprintf("예약 가능한 실측 조합 중 가장 빠른 CPU %d층 · GPU %d층을 선택했습니다. 생성 속도 중앙값 %.2f tok/s", req.Layers-d.Options[winner].GPU, d.Options[winner].GPU, fastest)
	} else if len(d.Options) > 0 {
		d.Reason = "실측 조합을 예약할 수 없어 가용 메모리로 배치했습니다."
	}
	return selected, d
}

func matchSplit(req Request, row BenchRow, devices []candidate) ([]Allocation, string) {
	var plan []Allocation
	detail := ""
	for _, part := range []struct {
		cpu bool
		n   int
	}{{true, req.Layers - row.GPU}, {false, row.GPU}} {
		if part.n == 0 {
			continue
		}
		if part.cpu && !req.AllowCPU {
			return nil, "CPU 사용 비허용"
		}
		if len(plan) >= len(row.Placement) {
			return nil, "배치 기록 없음"
		}
		prev := row.Placement[len(plan)]
		output := !part.cpu || row.GPU == 0
		if (prev.Device == "CPU") != part.cpu || prev.Layers != part.n || prev.Output != output {
			return nil, "배치 기록 불일치"
		}
		need := req.OverheadMiB + int64(part.n)*req.LayerMiB
		if output {
			need += req.OutputMiB
		}
		found := false
		for _, c := range devices {
			if c.id != prev.WorkerID || c.host != prev.HostID || c.device != prev.Device {
				continue
			}
			found = true
			if c.free < need {
				return nil, fmt.Sprintf("%s 부족 · 필요 %d / 가용 %d MiB", c.id, need, c.free)
			}
			if detail != "" {
				detail += " · "
			}
			detail += fmt.Sprintf("%s %d / %d MiB", c.id, need, c.free)
			plan = append(plan, Allocation{c.id, c.instance, c.host, c.rpc, c.device, part.n, output, need})
			break
		}
		if !found {
			return nil, prev.WorkerID + " 사용 불가 · 연결, 점유 또는 장치 확인"
		}
	}
	if len(plan) != len(row.Placement) {
		return nil, "배치 기록 불일치"
	}
	return plan, detail
}
