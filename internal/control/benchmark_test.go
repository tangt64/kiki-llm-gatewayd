package control

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBenchmarkRequest(t *testing.T) {
	for _, tokens := range []int{64, 63} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || r.URL.Path != "/v1/chat/completions" || !Authorized(r, "test") || body["seed"] != float64(42) || body["temperature"] != float64(0) || body["max_tokens"] != float64(64) || body["stream"] != false || body["cache_prompt"] != false || body["ignore_eos"] != true {
				t.Error("unexpected benchmark request")
			}
			JSON(w, 200, map[string]any{"usage": map[string]int{"completion_tokens": tokens, "prompt_tokens": 35}, "timings": map[string]int{"predicted_per_second": 12}})
		}))
		sample, err := measure(context.Background(), strings.TrimPrefix(srv.URL, "http://"), "test", "model")
		srv.Close()
		if tokens == 64 && (err != nil || sample.Speed != 12 || sample.Prompt != 35) || tokens != 64 && err == nil {
			t.Fatal(tokens, sample, err)
		}
	}
}

func TestBenchmarkSelection(t *testing.T) {
	a := []BenchSample{{Speed: 2, Millis: 40}, {Speed: 1, Millis: 30}, {Speed: 500, Millis: 10}}
	speed, ms := median(a)
	if speed != 2 || ms != 30 {
		t.Fatal(speed, ms)
	}
	report := BenchReport{Rows: []BenchRow{{GPU: 0, Speed: 2, Samples: a, Status: "done"}, {GPU: 9, Speed: 500, Status: "failed"}, {GPU: 18, Speed: 1, Samples: a, Status: "done"}}}
	report.recommend()
	if report.Best == nil || *report.Best != 0 {
		t.Fatal("wrong recommendation")
	}
	report.Rows = append(report.Rows, BenchRow{GPU: 27, Speed: 3, Samples: a, Status: "done"}, BenchRow{GPU: 36, Speed: 3, Samples: a, Status: "done"}, BenchRow{GPU: 9, Speed: 99, Samples: a[:2], Status: "done"})
	report.recommend()
	if report.Best == nil || *report.Best != 27 {
		t.Fatal("expected lower GPU allocation on tie")
	}
}
func TestBenchmarkPlacements(t *testing.T) {
	reg := NewRegistry(time.Minute)
	addTestWorker(reg, "CPU", "same", "a:1", "CPU", 12000)
	addTestWorker(reg, "GPU", "same", "a:2", "Vulkan0", 18000)
	for _, n := range []int{0, 9, 18, 27, 36} {
		req := exampleRequest("bench")
		req.AllowCPU = true
		req.CPUOnly = n == 0
		req.GPULayers = n
		g, err := reg.Reserve(req)
		if err != nil {
			t.Fatal(err)
		}
		gpu, cpu := 0, 0
		for _, a := range g.Allocations {
			if a.Device == "CPU" {
				cpu += a.Layers
			} else {
				gpu += a.Layers
			}
		}
		if gpu != n || cpu != 36-n {
			t.Fatal(g)
		}
		reg.Release(req.ID)
	}
}
