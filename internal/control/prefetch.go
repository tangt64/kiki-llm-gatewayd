package control

import (
	"context"
	"fmt"
	"time"

	"kiki-llm-gatewayd/internal/remote"
)

type PrefetchRequest struct {
	File string `json:"file"`
	Host string `json:"host"`
}
type PrefetchResult struct {
	PrefetchRequest
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size_bytes"`
	Cached    bool   `json:"cached"`
	ElapsedMS int64  `json:"elapsed_ms"`
}

// Prefetch admits one bulk transfer at a time per gateway. It never reserves
// inference resources. Repeating the request rechecks the content on the node.
func (f *ModelFleet) Prefetch(ctx context.Context, req PrefetchRequest) (PrefetchResult, error) {
	var out PrefetchResult
	if req.Host == "" || len(req.Host) > 128 || req.File == "" {
		return out, ErrInvalid
	}
	if !f.prefetchMu.TryLock() {
		return out, fmt.Errorf("%w: prefetch busy", ErrConflict)
	}
	defer f.prefetchMu.Unlock()
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	getRoute := func() coordRoute {
		f.reg.mu.Lock()
		defer f.reg.mu.Unlock()
		return f.reg.coordinators[req.Host]
	}
	route := getRoute()
	if route.addr == "" {
		return out, fmt.Errorf("%w: coordinator unavailable", ErrCapacity)
	}
	m, err := NewModelManager(f.reg, f.root, f.executable, f.baseAddress, f.key, f.cache)
	if err != nil {
		return out, err
	}
	var session modelSession
	if err = m.prepareCache(ctx, &session, ModelRequest{File: req.File}); err != nil {
		return out, err
	}
	if session.unpin != nil {
		defer session.unpin()
	}
	path := session.cachePath
	if path == "" {
		path, err = m.resolve(req.File)
		if err != nil {
			return out, err
		}
	}
	digest, err := session.modelHash(ctx, path)
	if err != nil {
		return out, err
	}
	if getRoute() != route {
		return out, ErrConflict
	}
	size := session.info.Size()
	cached, err := remote.Prefetch(ctx, route.addr, route.secret, path, digest, size)
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if err != nil {
		return out, fmt.Errorf("%w: prefetch failed, check agent version, disk and connection", ErrCapacity)
	}
	if getRoute() != route {
		return out, ErrConflict
	}
	return PrefetchResult{req, digest, size, cached, time.Since(start).Milliseconds()}, nil
}
