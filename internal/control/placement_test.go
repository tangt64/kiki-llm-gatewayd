package control

import (
	"errors"
	"testing"
	"time"
)

func TestMeasuredPlacement(t *testing.T) {
	r := NewRegistry(time.Minute)
	addTestWorker(r, "cpu", "h", "a:1", "CPU", 12000)
	addTestWorker(r, "gpu", "h", "a:2", "Vulkan0", 12000)
	req := exampleRequest("m")
	req.AllowCPU = true
	b := &BenchReport{File: req.Model}
	for _, gpu := range []int{0, 9, 18, 27, 36} {
		q := req
		q.GPULayers = gpu
		q.CPUOnly = gpu == 0
		g, err := r.Reserve(q)
		if err != nil {
			t.Fatal(err)
		}
		r.Release(q.ID)
		sample := BenchSample{Speed: float64(gpu + 1)}
		b.Rows = append(b.Rows, BenchRow{GPU: gpu, Status: "done", Placement: g.Allocations, Samples: []BenchSample{sample, sample, sample}})
	}
	for _, tc := range []struct {
		free int64
		gpu  int
	}{{5790, 36}, {5789, 27}, {3270, 18}, {2010, 9}, {2009, 0}} {
		addTestWorker(r, "gpu", "h", "a:2", "Vulkan0", tc.free)
		g, err := r.reserve(req, b)
		if err != nil {
			t.Fatal(err)
		}
		selected := -1
		for _, o := range g.Decision.Options {
			if o.Selected {
				selected = o.GPU
			}
		}
		actual := 0
		for _, a := range g.Allocations {
			if a.Device != "CPU" {
				actual += a.Layers
			}
		}
		if selected != tc.gpu || actual != selected {
			t.Fatal(tc, g)
		}
		r.Release(req.ID)
	}
	req.AllowCPU = false
	if _, err := r.reserve(req, b); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	req.AllowCPU = true
	addTestWorker(r, "gpu", "h", "a:2", "Vulkan0", 12000)
	b.Rows[4].Samples = b.Rows[4].Samples[:2]
	for i := range b.Rows[3].Samples {
		b.Rows[3].Samples[i].Speed = 1
	}
	g, err := r.reserve(req, b)
	if err != nil || !g.Decision.Options[2].Selected {
		t.Fatal(g, err)
	}
	q := req
	q.ID = "other"
	if _, err := r.reserve(q, b); !errors.Is(err, ErrCapacity) {
		t.Fatal(err)
	}
	r.Release(req.ID)
	b.File = "wrong"
	g, err = r.reserve(req, b)
	if err != nil || len(g.Decision.Options) != 0 {
		t.Fatal(g, err)
	}
}
