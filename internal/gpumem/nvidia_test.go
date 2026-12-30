package gpumem

import (
	"kiki-llm-gatewayd/internal/control"
	"testing"
)

func TestReconcile(t *testing.T) {
	for _, tc := range []struct {
		uuid, rows string
		required   bool
		free       int64
		source     string
	}{
		{"", "GPU-a, RTX, 8192, 1288", true, 1288, "nvidia-smi"},
		{"", "GPU-a, RTX, 8192, 6000", true, 4378, "nvidia-smi"},
		{"", "GPU-a, RTX, 8192, 0", true, 0, "nvidia-smi"},
		{"", "GPU-a, RTX, 8192, N/A", true, 0, "unavailable"},
		{"", "GPU-a, RTX, 8192, 9000", true, 0, "unavailable"},
		{"", "", false, 4378, "llama.cpp"},
		{"GPU-a", "", false, 0, "unavailable"},
		{"GPU-a", "GPU-b, RTX, 8192, 1288", true, 0, "unavailable"},
		{"", "GPU-b, RTX, 8192, 1288\nGPU-a, RTX, 8192, 900", true, 0, "unavailable"},
		{"GPU-a", "GPU-b, RTX, 8192, 1288\nGPU-a, RTX, 8192, 900", true, 900, "nvidia-smi"},
	} {
		d := control.Device{PhysicalID: tc.uuid, Name: "CUDA0", Description: "RTX", TotalMiB: 8191, FreeMiB: 4378}
		Reconcile(&d, Parse([]byte(tc.rows)), tc.required)
		if d.FreeMiB != tc.free || d.VRAM.Source != tc.source || d.VRAM.BackendMiB != 4378 {
			t.Fatalf("%+v -> %+v %+v", tc, d, d.VRAM)
		}
	}
}
