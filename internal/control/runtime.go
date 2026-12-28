package control

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type bundle struct{ OS, Arch, Backend, Version, URL, SHA256 string }
type installed struct{ Current, Previous bundle }
type RuntimeManager struct {
	root, catalog, path, libs string
	gateway                   string
	installed
	Status RuntimeStatus
	done   chan installResult
}
type installResult struct {
	state installed
	dir   string
	err   error
}

func choose(entries []bundle, gpu bool, vulkan bool) (bundle, error) {
	for _, kind := range []string{"cuda", "vulkan", "cpu"} {
		if kind == "cuda" && !gpu || kind == "vulkan" && !vulkan {
			continue
		}
		for _, b := range entries {
			if b.OS == runtime.GOOS && b.Arch == runtime.GOARCH && b.Backend == kind {
				if !validBundle(b) {
					return bundle{}, errors.New("invalid runtime catalog entry")
				}
				return b, nil
			}
		}
	}
	return bundle{}, errors.New("no compatible runtime")
}
func validBundle(b bundle) bool {
	u, e := url.Parse(b.URL)
	digest, err := hex.DecodeString(b.SHA256)
	return b.Version != "" && len(b.Version) <= 80 && err == nil && len(digest) == 32 && e == nil && u.User == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}
func (r *RuntimeManager) candidate(ctx context.Context, cpuOnly bool) (bundle, error) {
	data, e := os.ReadFile(r.catalog)
	if e != nil {
		return bundle{}, e
	}
	var list []bundle
	if e = json.Unmarshal(data, &list); e != nil {
		return bundle{}, e
	}
	if cpuOnly {
		return choose(list, false, false)
	}
	nv, vk := hardware(ctx)
	return choose(list, nv, vk)
}
func hardware(ctx context.Context) (bool, bool) {
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	data, e := exec.CommandContext(c, "nvidia-smi", "-L").Output()
	nv := e == nil && strings.Contains(string(data), "GPU ")
	if _, err := os.Stat("/usr/lib/wsl/lib/libcuda.so.1"); err == nil {
		if _, err = os.Stat("/dev/dxg"); err == nil {
			nv = true
		}
	}
	_, dri := os.Stat("/dev/dri")
	return nv, nv || dri == nil || runtime.GOOS == "windows"
}
func fetch(ctx context.Context, root string, b bundle, auth ...string) (string, error) {
	if !validBundle(b) {
		return "", errors.New("bad package metadata")
	}
	dst := filepath.Join(root, b.SHA256+".zip")
	if f, e := os.Open(dst); e == nil {
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		if e == nil && hex.EncodeToString(h.Sum(nil)) == b.SHA256 {
			return dst, nil
		}
	}
	req, e := http.NewRequestWithContext(ctx, "GET", b.URL, nil)
	if e != nil {
		return "", e
	}
	client := http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 6 || req.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	if len(auth) > 0 && auth[0] != "" {
		req.Header.Set("Authorization", "Bearer "+auth[0])
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("runtime download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("runtime HTTP %d", res.StatusCode)
	}
	f, e := os.CreateTemp(root, "download-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, 2<<30+1))
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil || n > 2<<30 || hex.EncodeToString(h.Sum(nil)) != b.SHA256 {
		return "", errors.New("runtime SHA-256 or size mismatch")
	}
	return dst, os.Rename(f.Name(), dst)
}
func unpack(file, dir string) error {
	z, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer z.Close()
	left := int64(5 << 30)
	if len(z.File) > 1024 {
		return errors.New("too many files")
	}
	for _, entry := range z.File {
		name := entry.Name
		if !entry.Mode().IsRegular() || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || entry.UncompressedSize64 > uint64(left) {
			return errors.New("unsafe runtime ZIP")
		}
		left -= int64(entry.UncompressedSize64)
		src, e := entry.Open()
		if e != nil {
			return e
		}
		dst, e := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
		if e != nil {
			src.Close()
			return e
		}
		_, e = io.Copy(dst, src)
		src.Close()
		closeErr := dst.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
func (r *RuntimeManager) environment(dir string) []string {
	env := []string{"PATH=" + dir + string(os.PathListSeparator) + r.path, "LD_LIBRARY_PATH=" + dir + func() string {
		if r.libs != "" {
			return ":" + r.libs
		}
		return ""
	}()}
	for _, s := range os.Environ() {
		k, _, _ := strings.Cut(s, "=")
		k = strings.ToUpper(k)
		if k != "PATH" && k != "LD_LIBRARY_PATH" && !strings.HasPrefix(k, "KIKI_") {
			env = append(env, s)
		}
	}
	return env
}

var errBackend = errors.New("runtime backend unavailable")

func (r *RuntimeManager) install(ctx context.Context, state installed) (string, error) {
	dir, e := r.stage(ctx, state)
	if e != nil {
		return "", e
	}
	return dir, r.persist(state)
}
func (r *RuntimeManager) stage(ctx context.Context, state installed) (string, error) {
	b := state.Current
	token := ""
	if r.gateway != "" {
		b.URL = r.gateway + "/internal/runtimes/packages/" + b.SHA256
		token = os.Getenv("KIKI_WORKER_TOKEN")
	}
	file, e := fetch(ctx, r.root, b, token)
	if e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp(r.root, "stage-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	if e = unpack(file, dir); e != nil {
		return "", e
	}
	for _, exe := range []string{"llama-server", "rpc-server"} {
		name := exe
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		arg := "--list-devices"
		if exe == "rpc-server" {
			arg = "--help"
		}
		cmd := exec.CommandContext(c, filepath.Join(dir, name), arg)
		cmd.Env = r.environment(dir)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			return "", fmt.Errorf("%s probe failed: %w", exe, err)
		}
		if exe == "rpc-server" && !strings.Contains(string(out), "--device") {
			return "", errors.New("RPC device selection unavailable")
		}
		if exe == "llama-server" && b.Backend != "cpu" && !strings.Contains(strings.ToLower(string(out)), b.Backend+"0") {
			return "", fmt.Errorf("%w: %s missing %s device", errBackend, exe, b.Backend)
		}
	}
	target := filepath.Join(r.root, b.SHA256)
	// Windows may retain transient handles after the executable probes exit.
	for attempt := 0; ; attempt++ {
		if e = os.RemoveAll(target); e == nil {
			e = os.Rename(dir, target)
		}
		if e == nil {
			return target, nil
		}
		if runtime.GOOS != "windows" || attempt >= 8 {
			return "", fmt.Errorf("runtime activation: %w", e)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(1<<min(attempt, 4)) * 50 * time.Millisecond):
		}
	}
}
func (r *RuntimeManager) persist(state installed) error {
	data, _ := json.Marshal(state)
	tmp := filepath.Join(r.root, "state.tmp")
	if e := os.WriteFile(tmp, data, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(r.root, "state.json"))
}
func (r *RuntimeManager) activate(s installed, dir string) {
	r.installed = s
	for _, v := range r.environment(dir)[:2] {
		k, val, _ := strings.Cut(v, "=")
		os.Setenv(k, val)
	}
	os.Setenv("KIKI_DIRECT_ONLY", "0")
	r.Status.Digest = s.Current.SHA256
	os.Setenv("KIKI_RUNTIME_SHA", s.Current.SHA256)
	r.Status.Current = s.Current.Version + " · " + s.Current.Backend
	r.Status.Previous = s.Previous.Version
	r.Status.Message = "준비 완료"
}
func (r *RuntimeManager) Boot(ctx context.Context) error {
	if err := os.MkdirAll(r.root, 0700); err != nil {
		return err
	}
	data, e := os.ReadFile(filepath.Join(r.root, "state.json"))
	var s installed
	first := os.IsNotExist(e)
	if os.IsNotExist(e) {
		s.Current, e = r.candidate(ctx, false)
	} else if e == nil {
		e = json.Unmarshal(data, &s)
	}
	if e != nil {
		return e
	}
	dir, e := r.install(ctx, s)
	if first && errors.Is(e, errBackend) {
		if cpu, err := r.candidate(ctx, true); err == nil {
			s.Current = cpu
			dir, e = r.install(ctx, s)
		}
	}
	if e != nil {
		return e
	}
	r.activate(s, dir)
	return nil
}
func (r *RuntimeManager) Poll(ctx context.Context, t *RuntimeTask) {
	if r.done != nil {
		select {
		case result := <-r.done:
			r.done = nil
			r.Status.Busy = false
			if result.err != nil {
				r.Status.Message = result.err.Error()
			} else {
				r.activate(result.state, result.dir)
			}
		default:
		}
		return
	}
	if t == nil || t.ID == r.Status.Ack {
		return
	}
	r.Status.Ack = t.ID
	r.Status.Busy = true
	r.Status.Message = "런타임 검증 및 설치 중"
	r.done = make(chan installResult, 1)
	go func() {
		next := r.Previous
		var err error
		if r.gateway != "" {
			next = t.Package
		} else if t.Action == "update" {
			next, err = r.candidate(ctx, false)
		}
		if err == nil && next.SHA256 == r.Current.SHA256 {
			err = errors.New("이미 최신 버전입니다")
		}
		s := installed{next, r.Current}
		var dir string
		if err == nil {
			dir, err = r.install(ctx, s)
		}
		r.done <- installResult{s, dir, err}
	}()
}
