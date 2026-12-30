// Package gpumem reconciles driver and llama.cpp memory reports.
package gpumem

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"kiki-llm-gatewayd/internal/control"
)

const wslSMI = "/usr/lib/wsl/lib/nvidia-smi"

// Read returns whether a driver measurement is required. An installed but
// failing probe must not silently promote the larger CUDA process budget.
func Read(ctx context.Context) ([]control.Device, bool) {
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		if runtime.GOOS != "linux" {
			return nil, false
		}
		if _, err = os.Stat(wslSMI); err != nil {
			_, dxg := os.Stat("/dev/dxg")
			return nil, dxg == nil
		}
		path = wslSMI
	}
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probe, path, "--query-gpu=uuid,name,memory.total,memory.free", "--format=csv,noheader,nounits")
	cmd.Env = []string{}
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if !strings.HasPrefix(strings.ToUpper(name), "KIKI_") {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, true
	}
	return Parse(out), true
}

func Parse(data []byte) []control.Device {
	rd := csv.NewReader(bytes.NewReader(data))
	rd.TrimLeadingSpace = true
	rd.FieldsPerRecord = 4
	var cards []control.Device
	for {
		r, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		for i := range r {
			r[i] = strings.TrimSpace(r[i])
		}
		total, e1 := strconv.ParseInt(r[2], 10, 64)
		free, e2 := strconv.ParseInt(r[3], 10, 64)
		if e1 != nil || e2 != nil || total <= 0 || free < 0 || free > total || !strings.HasPrefix(r[0], "GPU-") || r[1] == "" {
			continue
		}
		cards = append(cards, control.Device{Name: r[1], Description: "NVIDIA", PhysicalID: r[0], TotalMiB: total, FreeMiB: free, VRAM: &control.VRAMSample{Source: "nvidia-smi", HostMiB: free, BackendMiB: -1}})
	}
	return cards
}

// Match never assumes CUDA ordinals agree with the driver enumeration.
func Match(cards []control.Device, name, uuid string) int {
	match := -1
	for i, c := range cards {
		if !strings.EqualFold(strings.TrimSpace(name), c.Name) {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(uuid), "GPU-") && !strings.EqualFold(c.PhysicalID, uuid) {
			continue
		}
		if match >= 0 {
			return -2
		}
		match = i
	}
	return match
}

func Reconcile(d *control.Device, cards []control.Device, required bool) {
	raw := d.FreeMiB
	d.VRAM = &control.VRAMSample{Source: "llama.cpp", HostMiB: -1, BackendMiB: raw}
	i := Match(cards, d.Description, d.PhysicalID)
	if i < 0 {
		if required || len(cards) > 0 || strings.HasPrefix(strings.ToUpper(d.PhysicalID), "GPU-") {
			d.FreeMiB = 0
			d.VRAM.Source = "unavailable"
		}
		return
	}
	card := cards[i]
	d.PhysicalID = card.PhysicalID
	d.TotalMiB = card.TotalMiB
	d.FreeMiB = min(raw, card.FreeMiB)
	d.VRAM.Source = "nvidia-smi"
	d.VRAM.HostMiB = card.FreeMiB
}
