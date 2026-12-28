package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

type BenchSample struct {
	Speed  float64 `json:"speed"`
	Millis float64 `json:"ms"`
	Prompt int     `json:"prompt"`
	Tokens int     `json:"tokens"`
}
type BenchRow struct {
	GPU       int           `json:"gpu"`
	Status    string        `json:"status"`
	Message   string        `json:"message,omitempty"`
	Samples   []BenchSample `json:"samples"`
	Speed     float64       `json:"speed"`
	Millis    float64       `json:"ms"`
	Placement []Allocation  `json:"placement,omitempty"`
}
type BenchReport struct {
	SHA256  string     `json:"sha256,omitempty"`
	Model   string     `json:"model"`
	File    string     `json:"file"`
	Context int        `json:"context"`
	Start   time.Time  `json:"start"`
	Rows    []BenchRow `json:"rows"`
	Best    *int       `json:"best"`
}

func (b *BenchReport) recommend() {
	b.Best = nil
	fastest := 0.0
	for _, row := range b.Rows {
		if row.Status == "done" && len(row.Samples) == 3 && row.Speed > fastest {
			fastest = row.Speed
			gpu := row.GPU
			b.Best = &gpu
		}
	}
}
func median(samples []BenchSample) (float64, float64) {
	speeds, times := []float64{}, []float64{}
	for _, s := range samples {
		speeds = append(speeds, s.Speed)
		times = append(times, s.Millis)
	}
	sort.Float64s(speeds)
	sort.Float64s(times)
	return speeds[len(samples)/2], times[len(samples)/2]
}

func measure(ctx context.Context, address, key, id string) (BenchSample, error) {
	return measureTokens(ctx, address, key, id, 64)
}
func measureTokens(ctx context.Context, address, key, id string, tokens int) (BenchSample, error) {
	body, _ := json.Marshal(map[string]any{"model": id, "messages": []map[string]string{{"role": "user", "content": "Explain how a CPU and a GPU cooperate during large language model inference in five detailed paragraphs. /no_think"}}, "max_tokens": tokens, "stream": false, "temperature": 0, "seed": 42, "cache_prompt": false, "ignore_eos": true})
	request, err := http.NewRequestWithContext(ctx, "POST", "http://"+address+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return BenchSample{}, err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 180 * time.Second}
	started := time.Now()
	res, err := client.Do(request)
	if err != nil {
		return BenchSample{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return BenchSample{}, fmt.Errorf("inference HTTP %d", res.StatusCode)
	}
	var output struct {
		Usage struct {
			Prompt int `json:"prompt_tokens"`
			Tokens int `json:"completion_tokens"`
		}
		Timings struct {
			Speed float64 `json:"predicted_per_second"`
		}
	}
	if err = json.NewDecoder(res.Body).Decode(&output); err != nil {
		return BenchSample{}, err
	}
	if output.Usage.Tokens != tokens || output.Timings.Speed <= 0 || output.Usage.Prompt <= 0 {
		return BenchSample{}, errors.New("incomplete inference or missing timings")
	}
	return BenchSample{output.Timings.Speed, float64(time.Since(started).Microseconds()) / 1000, output.Usage.Prompt, output.Usage.Tokens}, nil
}

// The saved intent stays on disk throughout the sweep. Trial managers have no intent.
func (f *ModelFleet) Benchmark(ctx context.Context, id string, notify func(BenchReport)) error {
	f.mu.Lock()
	item := f.models[id]
	if f.closed || f.benchmarking || item == nil || len(f.models) != 1 || item.stopping || item.retiring != nil || item.preparing || len(item.extra) > 0 || len(item.limit) > 0 || item.manager.target != "" || !item.op.TryLock() {
		f.mu.Unlock()
		return errors.New("단일 RPC 모델이 유휴 상태일 때 실행하세요")
	}
	m := item.manager
	if m.intent == nil || m.intent.request == nil {
		item.op.Unlock()
		f.mu.Unlock()
		return errors.New("저장된 모델 설정이 필요합니다")
	}
	orig := *m.intent.request
	item.stopping = true
	f.benchmarking = true
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		item.stopping = false
		f.benchmarking = false
		f.mu.Unlock()
		item.op.Unlock()
	}()
	if err := m.stop(id, true); err != nil {
		return err
	}
	defer func() { m.mu.Lock(); m.resume(orig, true); m.mu.Unlock() }()
	b := BenchReport{Model: id, File: orig.File, Context: orig.Context, Start: time.Now()}
	for _, gpu := range []int{0, 9, 18, 27, 36} {
		b.Rows = append(b.Rows, BenchRow{GPU: gpu, Status: "pending"})
	}
	for i := range b.Rows {
		row := &b.Rows[i]
		req := orig
		req.AllowCPU = true
		req.GPULayers = row.GPU
		trial, err := NewModelManager(f.reg, f.root, f.executable, item.address, f.key, f.cache)
		if err != nil {
			return err
		}
		trial.cpuOnly = row.GPU == 0
		row.Status = "loading"
		notify(b)
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			status, e := trial.Start(ctx, req)
			err = e
			if !errors.Is(err, ErrCapacity) {
				if err == nil {
					if b.SHA256 != "" && b.SHA256 != status.SHA256 {
						trial.Shutdown()
						return errors.New("benchmark model changed")
					}
					b.SHA256 = status.SHA256
					row.Placement = status.Group.Allocations
					if status.Estimate.Layers != 36 {
						trial.Shutdown()
						return errors.New("36층 모델 전용 벤치마크입니다")
					}
				}
				break
			}
			row.Status = "waiting"
			row.Message = err.Error()
			notify(b)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
			}
		}
		if err == nil {
			row.Message = ""
			for n := 0; n < 4; n++ {
				row.Status = "running"
				if n == 0 {
					row.Status = "warmup"
				}
				notify(b)
				var sample BenchSample
				sample, err = measure(ctx, item.address, f.key, id)
				if err != nil {
					break
				}
				if n > 0 {
					row.Samples = append(row.Samples, sample)
				}
			}
		}
		trial.Shutdown()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			row.Status = "failed"
			row.Message = err.Error()
		} else {
			row.Status = "done"
			row.Speed, row.Millis = median(row.Samples)
		}
		b.recommend()
		notify(b)
	}
	return nil
}
