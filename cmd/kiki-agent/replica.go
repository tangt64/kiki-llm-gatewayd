package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kiki-llm-gatewayd/internal/nodecache"
	"kiki-llm-gatewayd/internal/remote"
)

// Only verified files in operator-controlled storage are reused. The index
// lives for one agent lifetime. Node cache leases survive until server exit.
type replicas struct {
	root, models   string
	limit, reserve int64
	mu             sync.Mutex
	verified       map[string]stamp
}
type stamp struct {
	digest string
	info   os.FileInfo
}

func (r *replicas) remember(path, digest string, info os.FileInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.verified) >= 512 || r.verified == nil {
		r.verified = make(map[string]stamp)
	}
	r.verified[path] = stamp{digest, info}
}
func (r *replicas) valid(ctx context.Context, path string, s remote.Spec) bool {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() != s.Size {
		return false
	}
	r.mu.Lock()
	old, ok := r.verified[path]
	r.mu.Unlock()
	if ok && old.digest == s.Digest && os.SameFile(old.info, st) && old.info.Size() == st.Size() && old.info.ModTime() == st.ModTime() {
		return true
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, reader{ctx, f})
	end, err := f.Stat()
	if e != nil || n != s.Size || err != nil || !os.SameFile(st, end) || st.ModTime() != end.ModTime() || fmt.Sprintf("%x", h.Sum(nil)) != s.Digest {
		return false
	}
	r.remember(path, s.Digest, end)
	return true
}

type reader struct {
	ctx context.Context
	src io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.src.Read(p)
}
func (r *replicas) resolve(ctx context.Context, s remote.Spec, fetch func() (io.ReadCloser, error)) (string, func(), error) {
	start := time.Now()
	if !s.Valid() || s.Size < 1 || s.Size > 1<<50 {
		return "", nil, errors.New("invalid replica specification")
	}
	mounted := filepath.Join(r.models, s.File)
	if r.valid(ctx, mounted, s) {
		log.Printf("coordinator mounted GGUF verified in %v", time.Since(start))
		return mounted, func() {}, nil
	}
	cache := nodecache.Shared(r.root, r.limit, r.reserve)
	release, e := cache.Acquire(ctx, s.Digest)
	if e != nil {
		return "", nil, e
	}
	success := false
	defer func() {
		if !success {
			release()
		}
	}()
	path := filepath.Join(r.root, s.Digest+".gguf")
	hit := r.valid(ctx, path, s)
	if !hit {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		if _, err := os.Lstat(path); err == nil {
			return "", nil, errors.New("node cache integrity error; remove damaged entry")
		}
		if e = cache.Admit(s.Size); e != nil {
			return "", nil, e
		}
		src, e := fetch()
		if e != nil {
			return "", nil, e
		}
		defer src.Close()
		stop := context.AfterFunc(ctx, func() { src.Close() })
		defer stop()
		f, e := os.CreateTemp(r.root, ".transfer-")
		if e != nil {
			return "", nil, e
		}
		defer os.Remove(f.Name())
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(reader{ctx, src}, s.Size))
		if e == nil && (n != s.Size || fmt.Sprintf("%x", h.Sum(nil)) != s.Digest) {
			e = errors.New("GGUF size or SHA-256 mismatch")
		}
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e != nil {
			return "", nil, e
		}
		if closeErr != nil {
			return "", nil, closeErr
		}
		if e = ctx.Err(); e != nil {
			return "", nil, e
		}
		if e = os.Rename(f.Name(), path); e != nil {
			return "", nil, e
		}
	}
	if e = cache.Ready(path); e != nil {
		return "", nil, e
	}
	st, e := os.Stat(path)
	if e != nil {
		return "", nil, e
	}
	r.remember(path, s.Digest, st)
	success = true
	log.Printf("coordinator GGUF cache_hit=%t bytes=%d elapsed=%v", hit, s.Size, time.Since(start))
	return path, release, nil
}
