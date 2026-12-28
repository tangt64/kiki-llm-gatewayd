package modelcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/filelock"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalid     = errors.New("invalid cache request")
	ErrNotFound    = errors.New("model not cached")
	ErrBusy        = errors.New("model is pinned or downloading")
	ErrConflict    = errors.New("cached model has a different hash or size")
	ErrCapacity    = errors.New("cache capacity exceeded")
	ErrIntegrity   = errors.New("model integrity check failed")
	ErrAuth        = errors.New("Hugging Face authorization failed; check read token and repository access")
	ErrInterrupted = errors.New("model download interrupted; retry to resume")
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,119}\.[gG][gG][uU][fF]$`)

type DownloadRequest struct {
	File      string `json:"file"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Evict     bool   `json:"evict"`
}

type Entry struct {
	File             string    `json:"file"`
	SHA256           string    `json:"sha256"`
	SizeBytes        int64     `json:"size_bytes"`
	LastUsed         time.Time `json:"last_used"`
	Pinned           bool      `json:"pinned"`
	ResumedFromBytes int64     `json:"resumed_from_bytes,omitempty"`
}

type Snapshot struct {
	LimitBytes   int64     `json:"limit_bytes"`
	UsedBytes    int64     `json:"used_bytes"`
	PendingBytes int64     `json:"pending_bytes"`
	Entries      []Entry   `json:"entries"`
	Partials     []Partial `json:"partials"`
}

type Partial struct {
	Entry
	ReceivedBytes int64 `json:"received_bytes"`
	Active        bool  `json:"active"`
}

type Cache struct {
	mu       sync.Mutex
	root     string
	limit    int64
	client   *http.Client
	allow    func(*url.URL) bool
	entries  map[string]Entry
	pins     map[string]int
	pending  map[string]int64
	owner    *os.File
	hfToken  string
	partials map[string]Partial
}

func New(root string, limit int64, allowLocal bool) (*Cache, error) {
	if limit <= 0 {
		return nil, ErrInvalid
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	owner, err := os.OpenFile(filepath.Join(abs, ".cache.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.Lock(owner); err != nil {
		owner.Close()
		return nil, fmt.Errorf("cache directory already locked or unavailable")
	}
	success := false
	defer func() {
		if !success {
			owner.Close()
		}
	}()
	token := strings.TrimSpace(os.Getenv("HF_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("HUGGING_FACE_HUB_TOKEN"))
	}
	c := &Cache{root: abs, limit: limit, entries: map[string]Entry{}, pins: map[string]int{}, pending: map[string]int64{}, owner: owner, hfToken: token, partials: map[string]Partial{}}
	c.allow = func(u *url.URL) bool {
		if u.User != nil || u.Host == "" {
			return false
		}
		host := strings.ToLower(u.Hostname())
		if allowLocal && u.Scheme == "http" && host == "127.0.0.1" {
			return true
		}
		return u.Scheme == "https" && (u.Port() == "" || u.Port() == "443") && (host == "huggingface.co" || strings.HasSuffix(host, ".huggingface.co") || host == "hf.co" || strings.HasSuffix(host, ".hf.co"))
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	c.client = &http.Client{Transport: transport, Timeout: 2 * time.Hour, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !c.allow(req.URL) {
			return ErrInvalid
		}
		c.authorize(req)
		req.Header.Del("Referer")
		return nil
	}}
	dirs, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		name := d.Name()
		if strings.HasPrefix(name, ".partial-") && d.IsDir() {
			// Only staging directories created by this cache are recoverable.
			if err = os.RemoveAll(filepath.Join(abs, name)); err != nil {
				return nil, err
			}
			continue
		}
		if strings.HasPrefix(name, ".resume-") && d.IsDir() {
			key := strings.TrimPrefix(name, ".resume-")
			if k, e := keyFor(key); e != nil || k != key {
				continue
			}
			p, e := c.loadPartial(key)
			if e != nil {
				if err = os.RemoveAll(c.stage(key)); err != nil {
					return nil, err
				}
			} else {
				c.partials[key] = p
			}
			continue
		}
		if !strings.HasSuffix(name, ".entry") {
			continue
		}
		if !d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("invalid cache entry %s", name)
		}
		key := strings.TrimSuffix(name, ".entry")
		entry, err := c.load(key)
		if err != nil {
			return nil, err
		}
		c.entries[key] = entry
	}
	success = true
	return c, nil
}

// Close is called after all API handlers and owned model sessions have stopped.
func (c *Cache) Close() error { return c.owner.Close() }

func keyFor(file string) (string, error) {
	if !validName.MatchString(file) {
		return "", ErrInvalid
	}
	key := strings.ToLower(file)
	// Windows reserved device names are invalid even with an extension.
	base := strings.Split(key, ".")[0]
	if base == "con" || base == "prn" || base == "aux" || base == "nul" || regexp.MustCompile(`^(com|lpt)[1-9]$`).MatchString(base) {
		return "", ErrInvalid
	}
	return key, nil
}

func validHash(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}
func (c *Cache) dir(key string) string  { return filepath.Join(c.root, key+".entry") }
func (c *Cache) path(key string) string { return filepath.Join(c.dir(key), "model.gguf") }

func (c *Cache) stage(key string) string { return filepath.Join(c.root, ".resume-"+key) }

func (c *Cache) authorize(req *http.Request) {
	req.Header.Del("Authorization")
	if c.hfToken != "" && req.URL.Scheme == "https" && strings.EqualFold(req.URL.Hostname(), "huggingface.co") && (req.URL.Port() == "" || req.URL.Port() == "443") {
		req.Header.Set("Authorization", "Bearer "+c.hfToken)
	}
}

func (c *Cache) loadPartial(key string) (Partial, error) {
	var partial Partial
	stage := c.stage(key)
	info, err := os.Lstat(filepath.Join(stage, "entry.json"))
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return partial, ErrIntegrity
	}
	data, err := os.ReadFile(filepath.Join(stage, "entry.json"))
	if err != nil {
		return partial, err
	}
	if json.Unmarshal(data, &partial.Entry) != nil {
		return partial, ErrIntegrity
	}
	k, err := keyFor(partial.File)
	if err != nil || k != key || !validHash(partial.SHA256) || partial.SizeBytes < 4 {
		return partial, ErrIntegrity
	}
	info, err = os.Lstat(filepath.Join(stage, "model.gguf"))
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > partial.SizeBytes {
		return partial, ErrIntegrity
	}
	partial.ReceivedBytes = info.Size()
	partial.LastUsed = info.ModTime().UTC()
	partial.Pinned = false
	return partial, nil
}

func (c *Cache) load(key string) (Entry, error) {
	var e Entry
	meta := filepath.Join(c.dir(key), "entry.json")
	info, err := os.Lstat(meta)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return e, ErrIntegrity
	}
	b, err := os.ReadFile(meta)
	if err != nil {
		return e, err
	}
	if json.Unmarshal(b, &e) != nil {
		return e, ErrIntegrity
	}
	k, err := keyFor(e.File)
	if err != nil || k != key || !validHash(e.SHA256) || e.SizeBytes <= 0 {
		return e, ErrIntegrity
	}
	info, err = os.Lstat(c.path(key))
	if err != nil || !info.Mode().IsRegular() || info.Size() != e.SizeBytes {
		return e, ErrIntegrity
	}
	metaInfo, err := os.Stat(meta)
	if err != nil {
		return e, err
	}
	e.LastUsed = metaInfo.ModTime().UTC()
	e.Pinned = false
	return e, nil
}

func (c *Cache) usedLocked() (int64, int64) {
	var used, pending int64
	for _, e := range c.entries {
		used += e.SizeBytes
	}
	for _, n := range c.pending {
		pending += n
	}
	for key, p := range c.partials {
		if c.pending[key] == 0 {
			pending += p.SizeBytes
		}
	}
	return used, pending
}

func (c *Cache) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	used, pending := c.usedLocked()
	out := Snapshot{LimitBytes: c.limit, UsedBytes: used, PendingBytes: pending, Entries: make([]Entry, 0, len(c.entries)), Partials: make([]Partial, 0, len(c.partials))}
	for k, e := range c.entries {
		e.Pinned = c.pins[k] > 0
		out.Entries = append(out.Entries, e)
	}
	sort.Slice(out.Entries, func(i, j int) bool { return out.Entries[i].File < out.Entries[j].File })
	for key, p := range c.partials {
		p.Active = c.pending[key] > 0
		if p.Active {
			if info, err := os.Stat(filepath.Join(c.stage(key), "model.gguf")); err == nil {
				p.ReceivedBytes = info.Size()
			}
		}
		out.Partials = append(out.Partials, p)
	}
	sort.Slice(out.Partials, func(i, j int) bool { return out.Partials[i].File < out.Partials[j].File })
	return out
}

func (c *Cache) deleteLocked(key string) error {
	if c.pins[key] > 0 || c.pending[key] > 0 {
		return ErrBusy
	}
	if _, ok := c.entries[key]; !ok {
		if _, ok := c.partials[key]; !ok {
			return ErrNotFound
		}
		if err := os.RemoveAll(c.stage(key)); err != nil {
			return err
		}
		delete(c.partials, key)
		return nil
	}
	if err := os.RemoveAll(c.dir(key)); err != nil {
		return err
	}
	delete(c.entries, key)
	return nil
}

func (c *Cache) Delete(file string) error {
	key, err := keyFor(file)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.deleteLocked(key)
}

// pruneLocked plans the entire eviction before deleting only unpinned entries.
func (c *Cache) pruneLocked(target int64) error {
	used, pending := c.usedLocked()
	if used+pending <= target {
		return nil
	}
	type item struct {
		key string
		e   Entry
	}
	var items []item
	for k, e := range c.entries {
		if c.pins[k] == 0 && c.pending[k] == 0 {
			items = append(items, item{k, e})
		}
	}
	for k, p := range c.partials {
		if c.pending[k] == 0 {
			items = append(items, item{k, p.Entry})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].e.LastUsed.Equal(items[j].e.LastUsed) {
			return items[i].key < items[j].key
		}
		return items[i].e.LastUsed.Before(items[j].e.LastUsed)
	})
	var remove []string
	for _, item := range items {
		if used+pending <= target {
			break
		}
		used -= item.e.SizeBytes
		remove = append(remove, item.key)
	}
	if used+pending > target {
		return ErrCapacity
	}
	for _, k := range remove {
		if err := c.deleteLocked(k); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) Prune(target int64) error {
	if target < 0 || target > c.limit {
		return ErrInvalid
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pruneLocked(target)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func verify(ctx context.Context, path string, e Entry) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != e.SizeBytes {
		return ErrIntegrity
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	magic := make([]byte, 4)
	if _, err = io.ReadFull(f, magic); err != nil || string(magic) != "GGUF" {
		return ErrIntegrity
	}
	h.Write(magic)
	n, err := io.Copy(h, contextReader{ctx, io.LimitReader(f, e.SizeBytes-3)})
	if err != nil {
		return err
	}
	if n+4 != e.SizeBytes || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(e.SHA256) {
		return ErrIntegrity
	}
	return nil
}

func (c *Cache) Acquire(ctx context.Context, file string) (string, func(), error) {
	key, err := keyFor(file)
	if err != nil {
		return "", nil, err
	}
	c.mu.Lock()
	e, ok := c.entries[key]
	if !ok {
		_, partial := c.partials[key]
		pending := c.pending[key] > 0 || partial
		c.mu.Unlock()
		if pending {
			return "", nil, ErrBusy
		}
		return "", nil, ErrNotFound
	}
	c.pins[key]++
	c.mu.Unlock()
	var once sync.Once
	release := func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.pins[key]--
			if c.pins[key] == 0 {
				delete(c.pins, key)
			}
		})
	}
	if err = verify(ctx, c.path(key), e); err != nil {
		release()
		return "", nil, err
	}
	c.mu.Lock()
	e.LastUsed = time.Now().UTC()
	err = os.Chtimes(filepath.Join(c.dir(key), "entry.json"), e.LastUsed, e.LastUsed)
	if err == nil {
		c.entries[key] = e
	}
	c.mu.Unlock()
	if err != nil {
		release()
		return "", nil, err
	}
	return c.path(key), release, nil
}

func (c *Cache) Download(ctx context.Context, req DownloadRequest) (Entry, error) {
	key, err := keyFor(req.File)
	remote, e := url.Parse(req.URL)
	if err != nil || e != nil || !c.allow(remote) || !validHash(req.SHA256) || req.SizeBytes < 4 {
		return Entry{}, ErrInvalid
	}
	expected := strings.ToLower(req.SHA256)
	c.mu.Lock()
	if old, ok := c.entries[key]; ok {
		if old.SHA256 != expected || old.SizeBytes != req.SizeBytes {
			c.mu.Unlock()
			return Entry{}, ErrConflict
		}
		c.mu.Unlock()
		_, release, err := c.Acquire(ctx, req.File)
		if err != nil {
			return Entry{}, err
		}
		defer release()
		c.mu.Lock()
		defer c.mu.Unlock()
		entry := c.entries[key]
		if entry.SHA256 != expected || entry.SizeBytes != req.SizeBytes {
			return Entry{}, ErrConflict
		}
		entry.Pinned = c.pins[key] > 1
		return entry, nil
	}
	if c.pending[key] > 0 {
		c.mu.Unlock()
		return Entry{}, ErrBusy
	}
	if req.SizeBytes > c.limit {
		c.mu.Unlock()
		return Entry{}, ErrCapacity
	}
	entry := Entry{File: req.File, SHA256: expected, SizeBytes: req.SizeBytes, LastUsed: time.Now().UTC()}
	partial, resuming := c.partials[key]
	used, pending := c.usedLocked()
	if resuming {
		if partial.SHA256 != expected || partial.SizeBytes != req.SizeBytes {
			c.mu.Unlock()
			return Entry{}, ErrConflict
		}
		if used+pending > c.limit {
			c.mu.Unlock()
			return Entry{}, ErrCapacity
		}
		entry = partial.Entry
	} else if used+pending > c.limit-req.SizeBytes {
		if !req.Evict {
			c.mu.Unlock()
			return Entry{}, ErrCapacity
		}
		if err := c.pruneLocked(c.limit - req.SizeBytes); err != nil {
			c.mu.Unlock()
			return Entry{}, err
		}
	}
	c.pending[key] = req.SizeBytes
	if !resuming {
		c.partials[key] = Partial{Entry: entry}
	}
	c.mu.Unlock()
	stage := c.stage(key)
	path := filepath.Join(stage, "model.gguf")
	committed, discard := false, false
	defer func() {
		if committed {
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.pending, key)
		if !discard {
			if p, e := c.loadPartial(key); e == nil {
				c.partials[key] = p
				return
			}
		}
		_ = os.RemoveAll(stage)
		delete(c.partials, key)
	}()
	if !resuming {
		if err = os.Mkdir(stage, 0700); err != nil {
			return Entry{}, err
		}
		meta, e := json.Marshal(entry)
		if e != nil {
			return Entry{}, e
		}
		if err = os.WriteFile(filepath.Join(stage, "entry.json"), meta, 0600); err != nil {
			return Entry{}, err
		}
	}
	offset := partial.ReceivedBytes
	if offset < req.SizeBytes {
		q, e := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
		if e != nil {
			return Entry{}, ErrInvalid
		}
		q.Header.Set("Accept-Encoding", "identity")
		c.authorize(q)
		if offset > 0 {
			q.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		res, e := c.client.Do(q)
		if e != nil {
			if errors.Is(e, ErrInvalid) {
				return Entry{}, ErrInvalid
			}
			return Entry{}, ErrInterrupted
		}
		defer res.Body.Close()
		if res.StatusCode == 401 || res.StatusCode == 403 {
			return Entry{}, ErrAuth
		}
		if res.StatusCode == 200 {
			offset = 0
		} else if res.StatusCode == 206 && offset > 0 {
			if res.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, req.SizeBytes-1, req.SizeBytes) {
				return Entry{}, ErrIntegrity
			}
		} else {
			return Entry{}, fmt.Errorf("model download HTTP %d", res.StatusCode)
		}
		remaining := req.SizeBytes - offset
		if res.ContentLength >= 0 && res.ContentLength != remaining {
			return Entry{}, ErrIntegrity
		}
		if encoding := res.Header.Get("Content-Encoding"); encoding != "" && encoding != "identity" {
			return Entry{}, ErrIntegrity
		}
		flags := os.O_CREATE | os.O_WRONLY
		if offset == 0 {
			flags |= os.O_TRUNC
		} else {
			flags |= os.O_APPEND
		}
		f, e := os.OpenFile(path, flags, 0600)
		if e != nil {
			return Entry{}, e
		}
		n, copyErr := io.Copy(f, io.LimitReader(res.Body, remaining+1))
		syncErr := f.Sync()
		closeErr := f.Close()
		if n > remaining {
			discard = true
			return Entry{}, ErrIntegrity
		}
		if syncErr != nil {
			return Entry{}, syncErr
		}
		if closeErr != nil {
			return Entry{}, closeErr
		}
		if copyErr != nil || n != remaining {
			return Entry{}, ErrInterrupted
		}
	}
	if err = verify(ctx, path, entry); err != nil {
		discard = errors.Is(err, ErrIntegrity)
		return Entry{}, err
	}
	entry.LastUsed = time.Now().UTC()
	entry.ResumedFromBytes = offset
	meta, err := json.Marshal(entry)
	if err != nil {
		return Entry{}, err
	}
	if err = os.WriteFile(filepath.Join(stage, "entry.json"), meta, 0600); err != nil {
		return Entry{}, err
	}
	if err = ctx.Err(); err != nil {
		return Entry{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err = os.Rename(stage, c.dir(key)); err != nil {
		return Entry{}, err
	}
	c.entries[key] = entry
	delete(c.pending, key)
	delete(c.partials, key)
	committed = true
	return entry, nil
}
