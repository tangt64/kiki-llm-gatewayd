package main

import (
	"context"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/gpumem"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func probe(ctx context.Context, bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !strings.HasPrefix(strings.ToUpper(key), "KIKI_") {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	return cmd.Output()
}

var devicePattern = regexp.MustCompile(`(?m)^\s*([A-Za-z]+[0-9]+): (.+) \(([0-9]+) MiB, ([0-9]+) MiB free\)`)

func parseBackend(data []byte, cards []control.Device, required bool) []control.Device {
	out := append([]control.Device(nil), cards...)
	for _, m := range devicePattern.FindAllStringSubmatch(string(data), -1) {
		if strings.HasPrefix(m[1], "RPC") || strings.HasPrefix(m[1], "CPU") {
			continue
		}
		total, e1 := strconv.ParseInt(m[3], 10, 64)
		free, e2 := strconv.ParseInt(m[4], 10, 64)
		if e1 != nil || e2 != nil || total <= 0 || free > total {
			continue
		}
		d := control.Device{Name: m[1], Description: m[2], TotalMiB: total, FreeMiB: free}
		if strings.HasPrefix(m[1], "CUDA") || strings.Contains(strings.ToUpper(m[2]), "NVIDIA") {
			idx := gpumem.Match(cards, d.Description, "")
			if idx < 0 && len(cards) > 0 {
				continue
			}
			gpumem.Reconcile(&d, cards, required)
			if idx >= 0 {
				if out[idx].Description == "NVIDIA" {
					d.Name, d.Description = d.Description, d.Name
					out[idx] = d
				}
				continue
			}
		}
		d.Name, d.Description = d.Description, d.Name
		out = append(out, d)
	}
	return out
}
func gpus(ctx context.Context) ([]control.Device, string) {
	cards, required := gpumem.Read(ctx)
	source := "unavailable"
	if len(cards) > 0 {
		source = "nvidia-smi"
	}
	if data, err := probe(ctx, "llama-server", "--list-devices"); err == nil {
		before := len(cards)
		cards = parseBackend(data, cards, required)
		if before == 0 {
			source = "llama.cpp"
			for _, d := range cards {
				if d.VRAM != nil && d.VRAM.Source == "unavailable" {
					source = "nvidia-smi unavailable"
					break
				}
			}
		} else if len(cards) > before {
			source += "+llama.cpp"
		}
	}
	return cards, source
}
