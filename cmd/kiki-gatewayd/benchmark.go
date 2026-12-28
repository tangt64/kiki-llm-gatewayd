package main

import (
	"context"
	"encoding/json"
	"errors"
	"kiki-llm-gatewayd/internal/control"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func registerBench(parent context.Context, mux *http.ServeMux, fleet *control.ModelFleet, token, dir string) func() {
	var mu sync.Mutex
	var wg sync.WaitGroup
	monitor, end := context.WithCancel(parent)
	if fleet != nil {
		wg.Add(1)
		go func() { defer wg.Done(); fleet.MonitorLoad(monitor) }()
	}
	if fleet != nil && dir != "" {
		wg.Add(1)
		go func() { defer wg.Done(); fleet.MonitorMoves(monitor) }()
	}
	var cancel context.CancelFunc
	var message string
	var data json.RawMessage
	path := filepath.Join(dir, "benchmark.json")
	if dir != "" {
		if buf, err := os.ReadFile(path); err == nil && json.Valid(buf) {
			data = buf
		}
	}
	save := func(b control.BenchReport) {
		buf, _ := json.Marshal(b)
		mu.Lock()
		defer mu.Unlock()
		data = buf
		if dir != "" {
			tmp, err := os.CreateTemp(dir, ".bench-*")
			if err == nil {
				defer os.Remove(tmp.Name())
				_, err = tmp.Write(buf)
				closeErr := tmp.Close()
				if err == nil {
					err = closeErr
				}
				if err == nil {
					err = os.Rename(tmp.Name(), path)
				}
			}
			if err != nil {
				log.Printf("save benchmark: %v", err)
			}
		}
	}
	mux.HandleFunc("/internal/ui/benchmark", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, token) {
			http.Error(w, "unauthorized", 401)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PATCH":
			var in struct {
				At     time.Time
				Action string
			}
			if fleet == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.At.IsZero() || (in.Action != "release" && in.Action != "retest") {
				http.Error(w, "잘못된 증설 이력 요청입니다", 400)
				return
			}
			if err := fleet.ScaleAction(in.At, in.Action); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "GET":
			var moves, traffic, hardware, profiles, scale any
			if fleet != nil {
				moves = fleet.Moves()
				traffic = fleet.Traffic()
				hardware = fleet.Hardware()
				profiles = fleet.Profiles()
				scale = fleet.ScaleHistory()
			}
			control.JSON(w, 200, map[string]any{"running": cancel != nil, "message": message, "report": data, "moves": moves, "traffic": traffic, "hardware": hardware, "profiles": profiles, "scale_history": scale})
		case "PUT":
			var in struct {
				Headroom *int64 `json:"headroom"`
			}
			if fleet == nil || dir == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.Headroom == nil || *in.Headroom < 0 || *in.Headroom > 1048576 {
				http.Error(w, "invalid headroom", 400)
				return
			}
			fleet.SetHeadroom(*in.Headroom)
			w.WriteHeader(204)
		case "DELETE":
			if cancel != nil {
				cancel()
			}
			w.WriteHeader(204)
		case "POST":
			if fleet == nil || dir == "" || cancel != nil || parent.Err() != nil {
				http.Error(w, "benchmark unavailable", 409)
				return
			}
			var input struct{ ID string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || input.ID == "" {
				http.Error(w, "model ID required", 400)
				return
			}
			ctx, stop := context.WithTimeout(parent, 24*time.Hour)
			cancel = stop
			message = ""
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer stop()
				err := fleet.Benchmark(ctx, input.ID, save)
				mu.Lock()
				defer mu.Unlock()
				cancel = nil
				if errors.Is(err, context.Canceled) {
					message = "측정 중지 · 기존 설정 복원 요청"
				} else if err != nil {
					message = err.Error()
				} else {
					message = "측정 종료 · 기존 설정 복원 요청"
				}
			}()
			w.WriteHeader(204)
		default:
			w.WriteHeader(405)
		}
	})
	return func() {
		end()
		mu.Lock()
		if cancel != nil {
			cancel()
		}
		mu.Unlock()
		wg.Wait()
	}
}
