package main

import (
	"context"
	"encoding/csv"
	"kiki-llm-gatewayd/internal/control"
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

func parseNVIDIA(data []byte) []control.Device {
	out := []control.Device{}
	rd := csv.NewReader(strings.NewReader(string(data)))
	rd.TrimLeadingSpace = true
	rd.FieldsPerRecord = -1
	for {
		r, err := rd.Read()
		if err != nil {
			break
		}
		if len(r) != 4 {
			continue
		}
		total, e1 := strconv.ParseInt(r[2], 10, 64)
		free, e2 := strconv.ParseInt(r[3], 10, 64)
		if e1 != nil || e2 != nil || total <= 0 || free < 0 || free > total || r[0] == "" || r[1] == "" {
			continue
		}
		out = append(out, control.Device{Name: r[1], Description: "NVIDIA", PhysicalID: r[0], TotalMiB: total, FreeMiB: free})
	}
	return out
}

var devicePattern = regexp.MustCompile(`(?m)^\s*([A-Za-z]+[0-9]+): (.+) \(([0-9]+) MiB, ([0-9]+) MiB free\)`)

func parseBackend(data []byte, nvidia []control.Device) []control.Device {
	hasNvidia := len(nvidia) > 0
	for _, m := range devicePattern.FindAllStringSubmatch(string(data), -1) {
		if strings.HasPrefix(m[1], "RPC") || strings.HasPrefix(m[1], "CPU") {
			continue
		}
		if hasNvidia && (strings.HasPrefix(m[1], "CUDA") || strings.Contains(strings.ToUpper(m[2]), "NVIDIA")) {
			// Bind a UUID only when the device description identifies one card.
			match := -1
			for i, d := range nvidia {
				if strings.EqualFold(d.Name, m[2]) {
					if match >= 0 {
						match = -2
						break
					}
					match = i
				}
			}
			if match >= 0 {
				if nvidia[match].Description == "NVIDIA" {
					nvidia[match].Description = m[1]
				}
				continue
			}
			if match == -2 {
				for i, d := range nvidia {
					if d.Description == "NVIDIA" && strings.EqualFold(d.Name, m[2]) {
						nvidia[i].Description = m[1]
						nvidia[i].PhysicalID = ""
						break
					}
				}
			}
			continue
		}
		total, e1 := strconv.ParseInt(m[3], 10, 64)
		free, e2 := strconv.ParseInt(m[4], 10, 64)
		if e1 != nil || e2 != nil || total <= 0 || free > total {
			continue
		}
		nvidia = append(nvidia, control.Device{Name: m[2], Description: m[1], TotalMiB: total, FreeMiB: free})
	}
	return nvidia
}
func gpus(ctx context.Context) ([]control.Device, string) {
	data, err := probe(ctx, "nvidia-smi", "--query-gpu=uuid,name,memory.total,memory.free", "--format=csv,noheader,nounits")
	cards := []control.Device{}
	source := "unavailable"
	if err == nil {
		cards = parseNVIDIA(data)
		if len(cards) > 0 {
			source = "nvidia-smi"
		}
	}
	if data, err = probe(ctx, "llama-server", "--list-devices"); err == nil {
		before := len(cards)
		cards = parseBackend(data, cards)
		if before == 0 {
			source = "llama.cpp"
		} else if len(cards) > before {
			source += "+llama.cpp"
		}
	}
	return cards, source
}
