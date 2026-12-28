package control

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Deployment is visible only to the authenticated worker, never the UI.
type Deployment struct {
	ID, Model, Hash, Key  string
	Context               int
	Size                  int64
	path, instance, phase string
}

func (r *Registry) deploymentPhase(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if job := r.jobs[id]; job != nil {
		return job.phase
	}
	return ""
}

func (r *Registry) Assignment(id, instance, jobID, phase string) (Deployment, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked()
	job := r.jobs[id]
	if job == nil || instance == "" || job.instance != instance || r.workers[id].Instance != instance {
		return Deployment{}, ""
	}
	if job.ID == jobID {
		switch phase {
		case "copying", "loading", "ready", "failed":
			job.phase = phase
		}
	}
	return *job, job.path
}

func (m *ModelManager) deploy(ctx context.Context, req ModelRequest, path string) (ModelStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	m.current.State = "starting"
	m.current.Phase = "hashing"
	m.publish(*m.current)
	file, err := os.Open(path)
	if err != nil {
		return ModelStatus{}, err
	}
	h := sha256.New()
	n, err := io.Copy(h, file)
	file.Close()
	if err != nil {
		return ModelStatus{}, err
	}
	job := &Deployment{ID: rand.Text(), Model: req.ID, Hash: hex.EncodeToString(h.Sum(nil)), Size: n, Key: m.key, Context: req.Context, path: path, instance: m.current.Group.Allocations[0].Instance, phase: "queued"}
	m.current.SHA256 = job.Hash
	m.reg.mu.Lock()
	worker := m.reg.workers[m.target]
	if worker.Instance != job.instance || worker.Serve == "" {
		m.reg.mu.Unlock()
		return ModelStatus{}, ErrCapacity
	}
	m.reg.jobs[m.target] = job
	m.reg.mu.Unlock()
	m.current.endpoint = worker.Serve
	m.done = make(chan struct{})
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ModelStatus{}, ctx.Err()
		case <-tick.C:
			if !m.groupAliveLocked() {
				return ModelStatus{}, ErrCapacity
			}
			phase := m.reg.deploymentPhase(m.target)
			if phase != m.current.Phase {
				m.current.Phase = phase
				m.publish(*m.current)
			}
			switch phase {
			case "failed":
				return ModelStatus{}, fmt.Errorf("worker %s could not verify or start model", m.target)
			case "ready":
				client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
				q, err := http.NewRequestWithContext(ctx, "GET", "http://"+worker.Serve+"/health", nil)
				if err != nil {
					return ModelStatus{}, err
				}
				res, err := client.Do(q)
				if err != nil {
					continue
				}
				res.Body.Close()
				if res.StatusCode != 200 {
					continue
				}
				if !m.reg.MarkReady(m.current.Group.Request.ID) {
					return ModelStatus{}, ErrCapacity
				}
				m.current.State = "ready"
				m.current.Group.State = "ready"
				m.runCtx, m.cancelRun = context.WithCancel(context.Background())
				return *m.current, nil
			}
		}
	}
}
