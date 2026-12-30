// Package cudaagent exchanges device inventory only. No endpoint, model
// file, credential or inference request is shared with the observer.
package cudaagent

import (
	"encoding/json"
	"io"
	"kiki-llm-gatewayd/internal/control"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Report struct {
	Instance string           `json:"instance"`
	At       time.Time        `json:"at"`
	Devices  []control.Device `json:"devices"`
}

func Match(ids string, cards []control.Device) []control.Device {
	var devices []control.Device
	seen := map[string]bool{}
	for _, id := range strings.Fields(strings.ToLower(ids)) {
		if seen[id] {
			return nil
		}
		seen[id] = true
		var found []control.Device
		for _, c := range cards {
			if strings.EqualFold(c.PhysicalID, id) {
				found = append(found, c)
			}
		}
		if len(found) != 1 {
			return nil
		}
		devices = append(devices, found[0])
	}
	return devices
}

// Publish via rename so a reader never observes half a sample.
func Publish(path string, r Report) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".cuda-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func Read(path string, now time.Time) *Report {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	var r Report
	if err != nil || len(b) > 65536 || json.Unmarshal(b, &r) != nil || r.Instance == "" || len(r.Devices) == 0 || now.Sub(r.At) > 12*time.Second || r.At.After(now.Add(3*time.Second)) {
		return nil
	}
	for _, d := range r.Devices {
		if d.Name == "" || !strings.HasPrefix(d.PhysicalID, "GPU-") || d.TotalMiB <= 0 || d.FreeMiB < 0 || d.FreeMiB > d.TotalMiB {
			return nil
		}
	}
	return &r
}
