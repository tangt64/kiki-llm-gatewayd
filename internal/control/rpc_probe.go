package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type rpcCheck struct {
	Client string `json:"client"`
	Server string `json:"server"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func loopbackPort() (string, error) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return "", e
	}
	_, port, e := net.SplitHostPort(l.Addr().String())
	l.Close()
	return port, e
}
func (m *RuntimeManager) probeCmd(ctx context.Context, dir, exe string, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, exe), args...)
	cmd.Dir = dir
	cmd.Env = m.environment(dir)
	return cmd
}
func runProbe(cmd *exec.Cmd, fn func() error) error {
	release, e := StartOwned(cmd)
	if e != nil {
		return e
	}
	defer release()
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	return fn()
}
func (m *RuntimeManager) listRPC(ctx context.Context, dir, addr string) error {
	c, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, e := m.probeCmd(c, dir, "llama-server", "--rpc", addr, "--list-devices").CombinedOutput()
	for _, line := range strings.Split(string(data), "\n") {
		if e == nil && strings.HasPrefix(strings.TrimSpace(line), "RPC0:") && strings.Contains(line, addr) {
			return nil
		}
	}
	if c.Err() != nil {
		return c.Err()
	}
	return errors.New("RPC0 장치 조회 실패")
}
func (m *RuntimeManager) pair(ctx context.Context, client, server string) error {
	port, e := loopbackPort()
	if e != nil {
		return e
	}
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := m.probeCmd(c, server, "rpc-server", "--host", "127.0.0.1", "--port", port, "--device", "CPU", "--threads", "1")
	return runProbe(cmd, func() error {
		addr := "127.0.0.1:" + port
		for {
			conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
			if err == nil {
				conn.Close()
				break
			}
			select {
			case <-c.Done():
				return c.Err()
			case <-time.After(120 * time.Millisecond):
			}
		}
		return m.listRPC(c, client, addr)
	})
}
func (m *RuntimeManager) preflight(ctx context.Context, from, to bundle, oldDir, newDir string) []rpcCheck {
	var checks []rpcCheck
	for _, p := range [][4]string{
		{to.Version, to.Version, newDir, newDir},
		{to.Version, from.Version, newDir, oldDir},
		{from.Version, to.Version, oldDir, newDir},
	} {
		check := rpcCheck{Client: p[0], Server: p[1], OK: true, Detail: "RPC0 확인"}
		if e := m.pair(ctx, p[2], p[3]); e != nil {
			check.OK = false
			check.Detail = e.Error()
		}
		checks = append(checks, check)
		if ctx.Err() != nil {
			break
		}
	}
	return checks
}
func passed(checks []rpcCheck) bool {
	if len(checks) != 3 {
		return false
	}
	for _, x := range checks {
		if !x.OK {
			return false
		}
	}
	return true
}

// Use a private loopback server and a single generated token. Never route user traffic to it.
func (m *RuntimeManager) canary(ctx context.Context, dir, addr, model string) error {
	port, e := loopbackPort()
	if e != nil {
		return e
	}
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := m.probeCmd(c, dir, "llama-server", "--host", "127.0.0.1", "--port", port, "--model", model, "--rpc", addr, "--device", "RPC0", "--gpu-layers", "all", "--fit", "off", "--ctx-size", "512", "--parallel", "1", "--offline")
	release, e := StartOwned(cmd)
	if e != nil {
		return e
	}
	defer release()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		select {
		case <-c.Done():
			return c.Err()
		case <-done:
			return errors.New("시험 모델 서버 조기 종료")
		case <-time.After(300 * time.Millisecond):
		}
		req, _ := http.NewRequestWithContext(c, "POST", "http://127.0.0.1:"+port+"/completion", strings.NewReader(`{"prompt":"Once","n_predict":1,"temperature":0,"ignore_eos":true}`))
		req.Header.Set("Content-Type", "application/json")
		res, e := client.Do(req)
		if e != nil {
			continue
		}
		var out struct {
			Tokens int `json:"tokens_predicted"`
		}
		err := json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if res.StatusCode == 503 {
			continue
		}
		if err != nil || res.StatusCode != 200 || out.Tokens != 1 {
			return fmt.Errorf("시험 추론 실패 HTTP %d", res.StatusCode)
		}
		return nil
	}
}
