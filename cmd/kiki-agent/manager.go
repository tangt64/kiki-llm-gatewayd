package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/nodecache"
)

type child struct {
	control.ManagedWorker
	rpc   string
	cmd   *exec.Cmd
	done  chan error
	retry time.Time
}
type manager struct {
	cache                                    string
	cacheLimit, reserve                      int64
	serve                                    int
	disk                                     *nodecache.Cache
	host, gateway, bin, bind, allow, exclude string
	base                                     int
	children                                 []*child
}

func listed(csv, device, id string) bool {
	for _, v := range strings.Split(csv, ",") {
		v = strings.TrimSpace(v)
		if v != "" && (v == "*" || strings.EqualFold(v, device) || (id != "" && strings.EqualFold(v, id))) {
			return true
		}
	}
	return false
}

func (m *manager) add(device, uuid string) {
	if device == "" || len(m.children) >= 129 {
		return
	}
	for _, c := range m.children {
		if c.Device == device || (uuid != "" && uuid == c.PhysicalID) {
			return
		}
	}
	locked := device != "CPU" && (!listed(m.allow, device, uuid) || listed(m.exclude, device, uuid))
	if device != "CPU" && uuid == "" && strings.Contains(strings.ToUpper(m.exclude), "GPU-") {
		locked = true
	}
	id := strings.ToLower(m.host + "-" + device)
	c := &child{ManagedWorker: control.ManagedWorker{ID: id, Device: device, Locked: locked, PhysicalID: uuid}, rpc: net.JoinHostPort(m.bind, strconv.Itoa(m.base+len(m.children)))}
	m.children = append(m.children, c)
}

func (m *manager) inventory(n *control.Node) {
	if len(m.children) == 0 {
		m.add("CPU", "")
	}
	for _, d := range n.GPUs {
		if d.Description != "" && d.Description != "NVIDIA" && (d.VRAM == nil || d.VRAM.Source != "unavailable") {
			m.add(d.Description, d.PhysicalID)
		}
	}
	n.Managed = nil
	for _, c := range m.children {
		select {
		case err := <-c.done:
			log.Printf("%s exited: %v", c.ID, err)
			c.cmd = nil
			c.done = nil
			c.Running = false
			c.Restarts++
			c.retry = time.Now().Add(time.Second)
		default:
		}
		n.Managed = append(n.Managed, c.ManagedWorker)
	}
}
func (c *child) stop() {
	if c.cmd == nil {
		return
	}
	_ = c.cmd.Process.Kill()
	<-c.done
	c.done = nil
	c.cmd = nil
	c.Running = false
}
func (m *manager) close() {
	for _, c := range m.children {
		c.stop()
	}
}
func (m *manager) apply(ctx context.Context, slots []control.ManagedWorker) {
	for _, c := range m.children {
		for _, s := range slots {
			if s.ID != c.ID || s.Device != c.Device || s.PhysicalID != c.PhysicalID {
				continue
			}
			c.WorkerPolicy = s.WorkerPolicy
			if c.Locked || c.Excluded || c.Stopped {
				c.stop()
				continue
			}
			if c.cmd != nil || time.Now().Before(c.retry) {
				continue
			}
			if err := m.start(ctx, c); err != nil {
				log.Printf("%s start failed: %v", c.ID, err)
				c.Restarts++
				c.retry = time.Now().Add(5 * time.Second)
			}
		}
	}
}
func (m *manager) start(ctx context.Context, c *child) error {
	if os.Getenv("KIKI_DIRECT_ONLY") != "1" {
		listener, err := net.Listen("tcp", c.rpc)
		if err != nil {
			return fmt.Errorf("RPC port unavailable: %w", err)
		}
		listener.Close()
	}
	args := []string{"-agent-managed", "-gateway", m.gateway, "-host-id", m.host, "-id", c.ID, "-rpc", c.rpc, "-device", c.Device}
	_, rpcPort, _ := net.SplitHostPort(c.rpc)
	port, _ := strconv.Atoi(rpcPort)
	if !strings.HasPrefix(os.Getenv("KIKI_WORKER_TOKEN"), "node_") {
		args = append(args, "-serve", net.JoinHostPort(m.bind, strconv.Itoa(m.serve+port-m.base)), "-deploy-dir", m.cache, "-deploy-cache-mib", strconv.FormatInt(m.cacheLimit, 10), "-deploy-reserve-mib", strconv.FormatInt(m.reserve, 10))
	}
	if c.Device == "CPU" {
		args = append(args, "-rpc-threads", strconv.Itoa(c.Threads), "-cpu-quota-mib", strconv.FormatInt(c.Limit, 10))
	}
	if c.PhysicalID != "" {
		args = append(args, "-physical-id", c.PhysicalID)
	}
	cmd := exec.CommandContext(ctx, m.bin, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "KIKI_API_TOKEN", "KIKI_UPSTREAM_TOKEN", "HF_TOKEN", "HUGGING_FACE_HUB_TOKEN":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	release, err := control.StartOwned(cmd)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	c.done, c.cmd, c.Running = done, cmd, true
	go func() { err := cmd.Wait(); release(); done <- err }()
	log.Printf("started %s on %s", c.ID, c.rpc)
	return nil
}
func siblingWorker() string {
	exe, _ := os.Executable()
	file := "kiki-worker"
	if strings.EqualFold(filepath.Ext(exe), ".exe") {
		file += ".exe"
	}
	return filepath.Join(filepath.Dir(exe), file)
}
