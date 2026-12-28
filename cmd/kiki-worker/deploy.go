package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/nodecache"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func verifyFile(reader io.Reader, out io.Writer, job control.Deployment) error {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(reader, job.Size+1))
	if err != nil {
		return err
	}
	if n != job.Size || hex.EncodeToString(h.Sum(nil)) != job.Hash {
		return fmt.Errorf("model integrity mismatch")
	}
	return nil
}

type agent struct {
	threads                               int
	base, token, root, serve, bin, device string
	disk                                  *nodecache.Cache
}

func (a agent) get(ctx context.Context, suffix string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", a.base+suffix, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("assignment HTTP %d", res.StatusCode)
	}
	return res, nil
}

func (a agent) fetch(ctx context.Context, job control.Deployment) (string, error) {
	if _, err := hex.DecodeString(job.Hash); err != nil || len(job.Hash) != 64 || job.Size <= 0 {
		return "", fmt.Errorf("invalid model digest or size")
	}
	path := filepath.Join(a.root, job.Hash+".gguf")
	if f, err := os.Open(path); err == nil {
		err = verifyFile(f, io.Discard, job)
		f.Close()
		if err == nil {
			if a.disk != nil {
				trimErr := a.disk.TrimExisting()
				if trimErr != nil {
					return "", trimErr
				}
			}
			log.Printf("deployment cache hit sha256=%s", job.Hash)
			return path, nil
		}
	}
	if a.disk != nil {
		if err := a.disk.Admit(job.Size); err != nil {
			return "", err
		}
	}
	res, err := a.get(ctx, "&file="+url.QueryEscape(job.ID))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	tmp, err := os.CreateTemp(a.root, ".transfer-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	err = verifyFile(res.Body, tmp, job)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	log.Printf("deployment downloaded sha256=%s bytes=%d", job.Hash, job.Size)
	return path, nil
}

func (a agent) run(ctx context.Context, job control.Deployment, updates chan<- string) error {
	unpin, err := a.disk.Acquire(ctx, job.Hash)
	if err != nil {
		return err
	}
	defer unpin()
	path, err := a.fetch(ctx, job)
	if err != nil {
		return err
	}
	if err = a.disk.Ready(path); err != nil {
		return err
	}
	updates <- "loading"
	host, port, _ := net.SplitHostPort(a.serve)
	listener, err := net.Listen("tcp", a.serve)
	if err != nil {
		return err
	}
	listener.Close()
	args := []string{"--model", path, "--alias", job.Model, "--host", host, "--port", port, "--ctx-size", strconv.Itoa(job.Context), "--parallel", "1", "-ctk", "f16", "-ctv", "f16", "--offline", "--no-ui", "--reasoning", "off", "--api-key", job.Key, "--fit", "off"}
	if a.device == "CPU" {
		args = append(args, "--device", "none", "--gpu-layers", "0")
		if a.threads > 0 {
			args = append(args, "--threads", strconv.Itoa(a.threads))
		}
	} else {
		args = append(args, "--device", a.device, "--gpu-layers", "all")
	}
	cmd := exec.CommandContext(ctx, a.bin, args...)
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(item), "=")
		if strings.HasPrefix(key, "KIKI_") || key == "HF_TOKEN" || key == "HUGGING_FACE_HUB_TOKEN" {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.Stderr = os.Stderr
	release, err := control.StartOwned(cmd)
	if err != nil {
		return err
	}
	defer release()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	client := http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case err := <-done:
			return fmt.Errorf("local model exited: %v", err)
		case <-tick.C:
			q, _ := http.NewRequestWithContext(ctx, "GET", "http://"+a.serve+"/health", nil)
			res, err := client.Do(q)
			if err == nil {
				res.Body.Close()
				if res.StatusCode == 200 {
					updates <- "ready"
					return <-done
				}
			}
		}
	}
}

func (a agent) poll(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var cancel context.CancelFunc
	var done chan struct{}
	var updates chan string
	var current, phase string
	stop := func() {
		if cancel != nil {
			cancel()
			<-done
			cancel = nil
		}
		current = ""
		phase = ""
		updates = nil
	}
	defer stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case phase = <-updates:
		case <-tick.C:
			if ctx.Err() != nil {
				return
			}
		}
		query, end := context.WithTimeout(ctx, 4*time.Second)
		res, err := a.get(query, "&job="+url.QueryEscape(current)+"&phase="+phase)
		var job control.Deployment
		if err == nil {
			err = json.NewDecoder(res.Body).Decode(&job)
			res.Body.Close()
		}
		end()
		if err != nil {
			if time.Since(last) > 30*time.Second {
				stop()
			}
			continue
		}
		last = time.Now()
		if current == job.ID {
			continue
		}
		stop()
		if job.ID == "" {
			continue
		}
		current = job.ID
		phase = "copying"
		runCtx, stopRun := context.WithCancel(ctx)
		cancel = stopRun
		updates = make(chan string, 3)
		done = make(chan struct{})
		go func(out chan string, finished chan struct{}) {
			defer close(finished)
			err := a.run(runCtx, job, out)
			if runCtx.Err() == nil {
				log.Printf("deployment ended: %v", err)
				out <- "failed"
			}
		}(updates, done)
	}
}
