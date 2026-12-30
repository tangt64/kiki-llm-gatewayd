package cudaagent

import (
	"kiki-llm-gatewayd/internal/control"
	"path/filepath"
	"testing"
	"time"
)

func TestInventory(t *testing.T) {
	cards := []control.Device{{PhysicalID: "GPU-A", Name: "test", TotalMiB: 128}, {PhysicalID: "GPU-B", Name: "test", TotalMiB: 128}}
	if m := Match("GPU-b\nGPU-a", cards); len(m) != 2 || m[0].PhysicalID != "GPU-B" {
		t.Fatal(m)
	}
	for _, ids := range []string{"GPU-A GPU-C", "GPU-B GPU-b", ""} {
		if Match(ids, cards) != nil {
			t.Fatal(ids)
		}
	}
	if Match("GPU-A", append(cards, cards[0])) != nil {
		t.Fatal("ambiguous")
	}
	now := time.Now()
	path := filepath.Join(t.TempDir(), "cuda.json")
	sample := Report{Instance: "test", At: now, Devices: cards}
	if err := Publish(path, sample); err != nil {
		t.Fatal(err)
	}
	if Read(path, now) == nil || Read(path, now.Add(13*time.Second)) != nil || Read(path, now.Add(-4*time.Second)) != nil {
		t.Fatal("freshness")
	}
	sample.Devices[0].FreeMiB = 129
	if err := Publish(path, sample); err != nil || Read(path, now) != nil {
		t.Fatal("invalid memory")
	}
}
