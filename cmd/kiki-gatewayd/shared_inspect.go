package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"kiki-llm-gatewayd/internal/gguf"
)

//go:embed shared_probe.ps1
var processProbe string

type processSample struct {
	PID       int    `json:"pid"`
	Started   int64  `json:"started"`
	CPU       bool   `json:"cpu"`
	Vulkan    bool   `json:"vulkan"`
	CUDA      bool   `json:"cuda"`
	CPUMS     int64  `json:"cpu_ms"`
	GPUMS     *int64 `json:"gpu_ms,omitempty"`
	Dedicated *int64 `json:"dedicated_mib,omitempty"`
	Shared    *int64 `json:"shared_mib,omitempty"`
}
type sharedPlacement struct {
	processSample
	At          time.Time `json:"at"`
	Assignments []string  `json:"assignments,omitempty"`
	Layers      int       `json:"layers,omitempty"`
	GPU         *int      `json:"gpu_layers,omitempty"`
	Output      string    `json:"output,omitempty"`
	Device      string    `json:"device,omitempty"`
	Log         bool      `json:"log_matched"`
	Backend     string    `json:"backend,omitempty"`
	CPUTime     *int64    `json:"cpu_interval_ms,omitempty"`
	GPUTime     *int64    `json:"gpu_interval_ms,omitempty"`
	Window      int64     `json:"window_ms,omitempty"`
}
type sharedInspector struct {
	sample            atomic.Pointer[sharedPlacement]
	logPath, ggufPath string
}

func (i *sharedInspector) current(now time.Time) *sharedPlacement {
	if i == nil {
		return nil
	}
	p := i.sample.Load()
	if p == nil || now.Sub(p.At) > 30*time.Second {
		return nil
	}
	return p
}

var (
	gpuLine    = regexp.MustCompile(`(?i) - (Vulkan|CUDA)[0-9]+\s*:\s*([^()]+?)\s*\([0-9]+ MiB`)
	assignment = regexp.MustCompile(`load_tensors: layer\s+([0-9]+) assigned to device (CPU|Vulkan[0-9]+|CUDA[0-9]+)(?:,|$)`)
	repeating  = regexp.MustCompile(`offloading ([0-9]+) repeating layers to GPU`)
	offloaded  = regexp.MustCompile(`offloaded ([0-9]+)/([0-9]+) layers to GPU`)
)

// A count of N+1 includes the output head. Only accept a complete load
// record for the same server, never infer offload from a VRAM reading.
func (p *sharedPlacement) parseStart(r io.Reader, modelPath, origin string) {
	scan := bufio.NewScanner(io.LimitReader(r, 512<<10))
	scan.Buffer(make([]byte, 4096), 128<<10)
	var devices []string
	assignments := map[int]string{}
	var backend string
	matched, loaded, output, conflict := false, false, false, false
	blocks, totalGPU, total := -1, -1, -1
	for scan.Scan() {
		line := scan.Text()
		if m := gpuLine.FindStringSubmatch(line); m != nil {
			devices = append(devices, strings.TrimSpace(m[2]))
			backend = m[1]
		}
		if strings.Contains(line, "load_model: loading model '") {
			if matched || !strings.HasSuffix(strings.ToLower(line), "'"+strings.ToLower(modelPath)+"'") {
				return
			}
			matched = true
		}
		if !matched {
			continue
		}
		if m := assignment.FindStringSubmatch(line); m != nil {
			n, e := strconv.Atoi(m[1])
			if e != nil || n < 0 || n > p.Layers || (assignments[n] != "" && assignments[n] != m[2]) {
				conflict = true
			} else {
				assignments[n] = m[2]
			}
		}
		if m := repeating.FindStringSubmatch(line); m != nil {
			n, e := strconv.Atoi(m[1])
			if e != nil || blocks >= 0 && blocks != n {
				conflict = true
			}
			blocks = n
		}
		if strings.Contains(line, "offloading output layer to GPU") {
			output = true
		}
		if m := offloaded.FindStringSubmatch(line); m != nil {
			n, e := strconv.Atoi(m[1])
			t, err := strconv.Atoi(m[2])
			if e != nil || err != nil || total >= 0 && (total != t || totalGPU != n) {
				conflict = true
			}
			totalGPU, total = n, t
		}
		if strings.Contains(line, "llama_server: model loaded") {
			loaded = true
		}
		if loaded && strings.HasSuffix(strings.TrimSpace(line), "server is listening on "+origin) {
			p.Log = true
			if len(devices) == 1 && (backend == "Vulkan" && p.Vulkan && !p.CUDA || backend == "CUDA" && p.CUDA && !p.Vulkan) {
				p.Device = devices[0]
				p.Backend = backend
			}
			if conflict || p.Layers <= 0 {
				return
			}
			outputDevice := ""
			if total >= 0 {
				if total != p.Layers+1 || totalGPU > total {
					return
				}
				if totalGPU == total {
					output = true
				}
				n := totalGPU
				if output {
					n--
				}
				if n < 0 || n > p.Layers || blocks >= 0 && n != blocks {
					return
				}
				blocks = n
				outputDevice = "CPU"
			}
			if output {
				outputDevice = "GPU"
			}
			// Never draw a per-index map from aggregate counts.
			var mapped []string
			n := 0
			for idx := 0; idx < p.Layers; idx++ {
				d := assignments[idx]
				if d == "" {
					break
				}
				if d != "CPU" {
					n++
				}
				mapped = append(mapped, d)
			}
			if len(mapped) == p.Layers {
				if blocks >= 0 && n != blocks {
					return
				}
				blocks = n
			} else {
				mapped = nil
			}
			if head := assignments[p.Layers]; head != "" {
				if outputDevice != "" && (head == "CPU") != (outputDevice == "CPU") {
					return
				}
				outputDevice = head
			}
			if blocks > p.Layers {
				return
			}
			if blocks >= 0 {
				p.GPU = &blocks
			}
			p.Output = outputDevice
			p.Assignments = mapped
			return
		}
	}
}

func (s sharedServer) inspect(ctx context.Context) {
	u, _ := url.Parse(s.origin)
	i := s.inspector
	if runtime.GOOS != "windows" || u.Hostname() != "127.0.0.1" {
		return
	}
	var cachedPath string
	var cachedLayers int
	var cachedPID int64
	for ctx.Err() == nil {
		p := &sharedPlacement{}
		probeCtx, stop := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(probeCtx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", processProbe)
		for _, pair := range os.Environ() {
			k, _, _ := strings.Cut(pair, "=")
			switch strings.ToUpper(k) {
			case "SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "PROGRAMFILES", "PROGRAMDATA", "USERPROFILE", "TEMP", "TMP", "LOCALAPPDATA", "APPDATA", "PATH":
				cmd.Env = append(cmd.Env, pair)
			}
		}
		cmd.Env = append(cmd.Env, "KIKI_PROBE_PORT="+u.Port())
		hideProbeWindow(cmd)
		data, err := cmd.Output()
		stop()
		if err == nil && json.Unmarshal(data, &p.processSample) == nil && p.PID > 0 && p.Started > 0 {
			p.At = time.Now().UTC()
			if old := i.current(p.At); old != nil && old.Started == p.Started && old.PID == p.PID {
				p.Window = p.At.Sub(old.At).Milliseconds()
				if d := p.CPUMS - old.CPUMS; d >= 0 {
					p.CPUTime = &d
				}
				if p.GPUMS != nil && old.GPUMS != nil {
					if d := *p.GPUMS - *old.GPUMS; d >= 0 {
						p.GPUTime = &d
					}
				}
			}
			var props struct {
				Path     string `json:"model_path"`
				Alias    string `json:"model_alias"`
				Sleeping bool   `json:"is_sleeping"`
			}
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			ok := s.get(c, "/props", &props)
			cancel()
			if ok && !props.Sleeping && props.Alias == s.model && props.Path != "" {
				// Never open a path furnished by an HTTP response.
				if i.ggufPath != "" && strings.EqualFold(filepath.Clean(i.ggufPath), filepath.Clean(props.Path)) {
					if cachedPath != props.Path || cachedPID != p.Started {
						cachedLayers = 0
						if est, e := gguf.Read(i.ggufPath, 8192); e == nil {
							cachedLayers = est.Layers
							cachedPath = props.Path
							cachedPID = p.Started
						}
					}
					p.Layers = cachedLayers
				}
				if i.logPath != "" {
					if f, e := os.Open(i.logPath); e == nil {
						if info, e := f.Stat(); e == nil && info.Mode().IsRegular() && sameStart(info, p.Started) {
							p.parseStart(f, props.Path, s.origin)
						}
						f.Close()
					}
				}
			}
			i.sample.Store(p)
		} else {
			i.sample.Store(nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (s sharedServer) get(ctx context.Context, path string, target any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.origin+path, nil)
	if err != nil {
		return false
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	res, err := sharedClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return err == nil && json.Unmarshal(b, target) == nil
}
