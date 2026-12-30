package main

import (
	"strings"
	"testing"
	"time"
)

func TestSharedLogPlacement(t *testing.T) {
	const origin = "http://127.0.0.1:19326"
	const model = "C:/models/sample.gguf"
	start := "I   - Vulkan0 : NVIDIA GeForce RTX 3070 (8232 MiB, 4739 MiB free)\nI srv    load_model: loading model '" + model + "'\n"
	ready := "I srv  llama_server: model loaded\nI srv  llama_server: server is listening on " + origin + "\n"
	tests := []struct {
		name, lines string
		gpu         int
		output      string
	}{
		{"missing", "", -1, ""},
		{"zero", "load_tensors: offloaded 0/37 layers to GPU", 0, "CPU"},
		{"partial", "load_tensors: offloading 12 repeating layers to GPU\nload_tensors: offloaded 12/37 layers to GPU", 12, "CPU"},
		{"full", "load_tensors: offloading output layer to GPU\nload_tensors: offloading 36 repeating layers to GPU\nload_tensors: offloaded 37/37 layers to GPU", 36, "GPU"},
		{"output counted", "load_tensors: offloading output layer to GPU\nload_tensors: offloaded 13/37 layers to GPU", 12, "GPU"},
		{"wrong total", "load_tensors: offloaded 18/42 layers to GPU", -1, ""},
		{"overflow", "load_tensors: offloaded 38/37 layers to GPU", -1, ""},
		{"conflicting", "load_tensors: offloading 6 repeating layers to GPU\nload_tensors: offloaded 8/37 layers to GPU", -1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := sharedPlacement{Layers: 36, processSample: processSample{Vulkan: true}}
			p.parseStart(strings.NewReader(start+tt.lines+"\n"+ready+"offloaded 30/37 layers to GPU"), model, origin)
			if !p.Log || p.Backend != "Vulkan" || p.Output != tt.output || (p.GPU == nil) != (tt.gpu < 0) || p.GPU != nil && *p.GPU != tt.gpu {
				t.Fatalf("%+v", p)
			}
		})
	}
	for _, s := range []string{start, strings.Replace(start, model, "other", 1) + ready, start + strings.Replace(ready, "19326", "19327", 1)} {
		var p sharedPlacement
		p.parseStart(strings.NewReader(s), model, origin)
		if p.Log || p.Backend != "" || p.GPU != nil {
			t.Fatal("untrusted log")
		}
	}
	p := sharedPlacement{Layers: 36, processSample: processSample{CUDA: true}}
	p.parseStart(strings.NewReader(strings.Replace(start, "Vulkan", "CUDA", 1)+ready), model, origin)
	if p.Backend != "CUDA" {
		t.Fatal(p)
	}
}
func TestStaleSharedSample(t *testing.T) {
	var i sharedInspector
	now := time.Now()
	i.sample.Store(&sharedPlacement{At: now})
	if i.current(now) == nil || i.current(now.Add(time.Minute)) != nil {
		t.Fatal("sample expiration")
	}
}

func TestSharedLayerMap(t *testing.T) {
	const origin = "http://127.0.0.1:19326"
	const start = "srv load_model: loading model 'q.gguf'\nload_tensors: layer   0 assigned to device CPU, is_swa = 0\nload_tensors: layer   1 assigned to device Vulkan0, is_swa = 0\nload_tensors: layer 2 assigned to device CPU, is_swa = 0\n"
	const ready = "llama_server: model loaded\nllama_server: server is listening on " + origin + "\n"
	for _, conflict := range []bool{true, false} {
		p := sharedPlacement{Layers: 2}
		data := start
		if conflict {
			data += "load_tensors: offloaded 2/3 layers to GPU\n"
		}
		p.parseStart(strings.NewReader(data+ready), "q.gguf", origin)
		if conflict {
			if p.GPU != nil || p.Assignments != nil {
				t.Fatal("contradictory counts")
			}
		} else if p.GPU == nil || *p.GPU != 1 || p.Output != "CPU" || strings.Join(p.Assignments, ",") != "CPU,Vulkan0" {
			t.Fatalf("%+v", p)
		}
	}
}
