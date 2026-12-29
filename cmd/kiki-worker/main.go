package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/nodecache"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"kiki-llm-gatewayd/internal/control"
)

var deviceLine = regexp.MustCompile(`^\s*([^:]+): (.+) \(([0-9]+) MiB, ([0-9]+) MiB free\)`)

func discover(ctx context.Context, executable string, args ...string) ([]control.Device, error) {
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	data, err := exec.CommandContext(probe, executable, append(args, "--list-devices")...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("device discovery: %w", err)
	}
	var out []control.Device
	for _, line := range strings.Split(string(data), "\n") {
		m := deviceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		total, _ := strconv.ParseInt(m[3], 10, 64)
		free, _ := strconv.ParseInt(m[4], 10, 64)
		out = append(out, control.Device{Name: strings.TrimSpace(m[1]), Description: m[2], TotalMiB: total, FreeMiB: free})
	}
	return out, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	host, _ := os.Hostname()
	id := flag.String("id", host, "unique worker ID")
	physical := flag.String("physical-id", "", "stable GPU UUID or PCI ID shared by all backend aliases")
	hostID := flag.String("host-id", host, "stable physical host identity")
	managed := flag.Bool("agent-managed", false, "require live agent inventory for reservations")
	linkListen := flag.String("link-listen", "", "optional private link measurement IP:port")
	linkPeers := flag.String("link-peers", "", "comma-separated worker=IP:port measurement targets")
	gateway := flag.String("gateway", "http://127.0.0.1:8080", "gateway URL")
	rpc := flag.String("rpc", "127.0.0.1:50052", "RPC listen and advertised endpoint")
	executable := flag.String("rpc-bin", "rpc-server", "RPC executable (or ggml-rpc-server)")
	probe := flag.String("llama-bin", "llama-server", "llama-server executable")
	device := flag.String("device", "CPU", "one explicitly selected device")
	threads := flag.Int("rpc-threads", 0, "CPU RPC threads (0 reserves host capacity, max 2)")
	heartbeatInterval := flag.Duration("heartbeat", 2*time.Second, "worker heartbeat interval")
	quota := flag.Int64("cpu-quota-mib", 0, "optional per-worker CPU reservation budget (MiB)")
	supervise := flag.Bool("supervise", false, "restart this worker and its RPC after unexpected exit")
	serve := flag.String("serve", "", "worker llama-server IP:port for full replicas")
	root := flag.String("deploy-dir", "", "dedicated directory for verified GGUF copies")
	diskLimit := flag.Int64("deploy-cache-mib", 20480, "default cache quota before UI override")
	diskReserve := flag.Int64("deploy-reserve-mib", 1024, "free disk space to retain on download")
	flag.Parse()
	if *threads < 0 || (*threads > 0 && *device != "CPU") {
		return fmt.Errorf("rpc-threads must be nonnegative and is only supported on CPU")
	}
	if *device == "CPU" && *threads == 0 {
		*threads = min(2, max(1, runtime.GOMAXPROCS(0)/2))
	}
	if *quota < 0 || (*quota > 0 && *device != "CPU") {
		log.Fatal("invalid CPU quota")
	}
	if *heartbeatInterval <= 0 {
		return fmt.Errorf("heartbeat interval must be positive")
	}
	token := os.Getenv("KIKI_WORKER_TOKEN")
	if token == "" {
		return fmt.Errorf("set KIKI_WORKER_TOKEN")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	instance := hex.EncodeToString(nonce[:])
	addr, port, err := net.SplitHostPort(*rpc)
	if err != nil || addr == "" || addr == "0.0.0.0" || addr == "::" {
		return fmt.Errorf("use a specific RPC address")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *supervise {
		return watchWorker(ctx)
	}
	links, closeLinks, err := runLinks(ctx, *linkListen, *linkPeers)
	if err != nil {
		return err
	}
	defer closeLinks()
	var disk *nodecache.Cache
	if *serve != "" || *root != "" {
		h, port, e := net.SplitHostPort(*serve)
		n, _ := strconv.Atoi(port)
		if e != nil || net.ParseIP(h) == nil || net.ParseIP(h).IsUnspecified() || n < 1 || n > 65535 || *root == "" || *serve == *rpc {
			return fmt.Errorf("invalid -serve or -deploy-dir")
		}
		if err := os.MkdirAll(*root, 0700); err != nil {
			return err
		}
		base := strings.TrimRight(*gateway, "/") + "/internal/deployment?worker=" + url.QueryEscape(*id) + "&instance=" + url.QueryEscape(instance)
		if *managed {
			disk = nodecache.Shared(*root, *diskLimit, *diskReserve)
		} else {
			disk, err = nodecache.Open(*root, *diskLimit, *diskReserve)
		}
		if err != nil {
			return err
		}
		defer disk.Close()
		a := agent{threads: *threads, base: base, token: token, root: *root, serve: *serve, bin: *probe, device: *device, disk: disk}
		finished := make(chan struct{})
		go func() { defer close(finished); a.poll(ctx) }()
		defer func() { stop(); <-finished }()
	}
	args := []string{"--host", addr, "--port", port, "--device", *device}
	if *threads > 0 {
		args = append(args, "--threads", strconv.Itoa(*threads))
	}
	direct := os.Getenv("KIKI_DIRECT_ONLY") == "1"
	var exited chan error
	if direct {
		if *serve == "" {
			return fmt.Errorf("direct-only worker requires -serve")
		}
		// Use the unique serving address for reservation and departure identity.
		*rpc = *serve
	} else {
		cmd := exec.CommandContext(ctx, *executable, args...)
		// rpc-server is a separate process and needs no control-plane credentials.
		for _, entry := range os.Environ() {
			k, _, _ := strings.Cut(entry, "=")
			switch strings.ToUpper(k) {
			case "KIKI_WORKER_TOKEN", "KIKI_API_TOKEN", "KIKI_JOIN_TOKEN", "KIKI_NODE_FILE", "HF_TOKEN", "HUGGING_FACE_HUB_TOKEN", "KIKI_UPSTREAM_TOKEN":
				continue
			}
			cmd.Env = append(cmd.Env, entry)
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		release, err := control.StartOwned(cmd)
		if err != nil {
			return err
		}
		defer release()
		exited = make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
	}
	client := &http.Client{Timeout: 5 * time.Second}
	if strings.HasPrefix(token, "node_") {
		if !*managed || direct || !net.ParseIP(addr).IsLoopback() || !strings.HasPrefix(*gateway, "https://") || *serve != "" {
			return fmt.Errorf("invalid secure worker settings")
		}
		client, err = control.NodeClient()
		if err != nil {
			return err
		}
		go control.ReverseRPC(ctx, client, *gateway, *id, instance, token, *rpc)
	}
	defer func() {
		stop()
		if exited != nil {
			<-exited
		}
		body, _ := json.Marshal(control.Worker{CPUQuotaMiB: *quota, ID: *id, Instance: instance, RPC: *rpc})
		departCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(departCtx, "POST", strings.TrimRight(*gateway, "/")+"/internal/workers/departure", bytes.NewReader(body))
		if err != nil {
			return
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err == nil {
			response.Body.Close()
		}
	}()
	lastID := ""
	measure := func() ([]control.Device, error) {
		if *device == "CPU" {
			total, free, err := systemRAM()
			if err == nil {
				return []control.Device{{Name: "CPU", Description: "CPU system RAM", TotalMiB: total, FreeMiB: free}}, nil
			}
		}
		// An occupied RPC endpoint can reject new connections. Probe the local device directly.
		devices, err := discover(ctx, *probe)
		if err != nil {
			return nil, err
		}
		var selected []control.Device
		for _, d := range devices {
			if d.Name == *device {
				if strings.Contains(strings.ToUpper(d.Description), "NVIDIA") {
					probeNvidia(ctx, &d)
				}
				if *physical != "" {
					d.PhysicalID = *physical
				}
				if d.PhysicalID != "" {
					lastID = d.PhysicalID
				} else {
					d.PhysicalID = lastID
				}
				selected = append(selected, d)
			}
		}
		if *device == "CPU" && len(selected) == 0 {
			remote, err := discover(ctx, *probe, "--rpc", *rpc)
			if err != nil {
				return nil, err
			}
			for _, d := range remote {
				if d.Name == "RPC0" {
					d.Name = "CPU"
					d.Description = "CPU system RAM via RPC"
					selected = append(selected, d)
					break
				}
			}
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("selected device %q absent", *device)
		}
		return selected, nil
	}
	type sample struct {
		devices []control.Device
		at      time.Time
	}
	var latest atomic.Pointer[sample]
	measuredDone := make(chan struct{})
	go func() {
		defer close(measuredDone)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			if devices, err := measure(); err == nil {
				latest.Store(&sample{devices, time.Now()})
			} else if ctx.Err() == nil {
				log.Printf("telemetry: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	defer func() { stop(); <-measuredDone }()
	heartbeat := func() error {
		s := latest.Load()
		if s == nil {
			return nil
		}
		var status *control.DiskStatus
		if !*managed {
			status = disk.Report()
		}
		body, _ := json.Marshal(control.Worker{RuntimeSHA: os.Getenv("KIKI_RUNTIME_SHA"), DirectOnly: direct, Managed: *managed, Links: links(), CPUQuotaMiB: *quota, ID: *id, Disk: status, Serve: *serve, HostID: *hostID, Instance: instance, RPC: *rpc, Devices: s.devices, TelemetryAgeMS: time.Since(s.at).Milliseconds()})
		req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(*gateway, "/")+"/internal/workers/heartbeat", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return fmt.Errorf("heartbeat status %d", res.StatusCode)
		}
		if disk == nil {
			_, err := io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
			return err
		}
		if disk != nil {
			var reply struct {
				Task *control.DiskCommand `json:"disk_task"`
			}
			if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
				return err
			}
			if t := reply.Task; t != nil && t.Instance == instance && t.Worker == *id {
				disk.Apply(*t)
			}
		}
		return nil
	}
	ticker := time.NewTicker(*heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-exited:
			exited <- err
			return fmt.Errorf("RPC exited: %v", err)
		case <-ticker.C:
			if err := heartbeat(); err != nil && ctx.Err() == nil {
				log.Printf("heartbeat: %v", err)
			}
		}
	}
}

// Reconstruct only explicitly supplied flags. Never include -supervise in the child.
func watchWorker(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var args []string
	flag.Visit(func(f *flag.Flag) {
		if f.Name != "supervise" {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	delay := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		child := exec.CommandContext(ctx, exe, args...)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		release, err := control.StartOwned(child)
		if err == nil {
			log.Printf("supervised worker pid=%d", child.Process.Pid)
			err = child.Wait()
			release()
		}
		if ctx.Err() != nil || err == nil {
			return nil
		}
		if time.Since(start) > time.Minute {
			delay = time.Second
		}
		log.Printf("worker exited: %v; restart in %s", err, delay)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
	}
	return nil
}

// Vulkan budgets can be process-local. Prefer a unique physical device match.
func probeNvidia(ctx context.Context, d *control.Device) {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(probe, "nvidia-smi", "--query-gpu=name,memory.total,memory.free,uuid", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return
	}
	var matched *control.Device
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, ",")
		if len(fields) != 4 || !strings.EqualFold(strings.TrimSpace(fields[0]), strings.TrimSpace(d.Description)) {
			continue
		}
		if matched != nil {
			return
		}
		total, e1 := strconv.ParseInt(strings.TrimSpace(fields[1]), 10, 64)
		free, e2 := strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64)
		if e1 != nil || e2 != nil || free < 0 || total <= 0 || free > total {
			return
		}
		copy := *d
		copy.PhysicalID = strings.TrimSpace(fields[3])
		copy.TotalMiB = total
		copy.FreeMiB = free
		matched = &copy
	}
	if matched != nil {
		*d = *matched
	}
}
