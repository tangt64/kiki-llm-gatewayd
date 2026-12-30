package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"kiki-llm-gatewayd/internal/control"
)

type grant struct {
	ID              string
	Host            string
	Expires         time.Time
	Joined, Revoked bool
	Digest          string `json:",omitempty"`
}
type tunnel struct {
	listener *net.TCPListener
	instance string
	ctx      context.Context
	cancel   context.CancelFunc
	waiting  bool
	active   int
	last     time.Time
}
type security struct {
	sync.Mutex
	dir, admin string
	grants     map[string]grant
	routes     map[string]*tunnel
	registry   *control.Registry
	certs      *certificateManager
}

var hostPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,99}$")
var devicePattern = regexp.MustCompile("^[a-z0-9_]{1,26}$")

func owns(host, id string) bool {
	return strings.HasPrefix(id, host+"-") && devicePattern.MatchString(strings.TrimPrefix(id, host+"-"))
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func newSecurity(dir, admin string, reg *control.Registry) (*security, error) {
	s := &security{dir: dir, admin: admin, registry: reg, grants: map[string]grant{}, routes: map[string]*tunnel{}}
	if dir != "" {
		data, err := os.ReadFile(filepath.Join(dir, "enrollment.json"))
		if err == nil {
			err = json.Unmarshal(data, &s.grants)
		} else if os.IsNotExist(err) {
			err = nil
		}
		if err != nil || s.grants == nil {
			return nil, fmt.Errorf("invalid enrollment store: %v", err)
		}
	}
	return s, nil
}
func (s *security) save(g grant) error {
	old, exists := s.grants[g.ID]
	s.grants[g.ID] = g
	if s.dir == "" {
		return nil
	}
	err := s.persist()
	if err != nil {
		if exists {
			s.grants[g.ID] = old
		} else {
			delete(s.grants, g.ID)
		}
	}
	return err
}
func (s *security) persist() error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".enroll-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s.grants)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, "enrollment.json"))
}
func (s *security) drop(id string) {
	t := s.routes[id]
	if t == nil {
		return
	}
	if strings.HasSuffix(id, "-coordinator") {
		s.registry.CoordinatorRoute(strings.TrimSuffix(id, "-coordinator"), "", "")
	}
	t.cancel()
	t.listener.Close()
	s.registry.Retire(id, t.instance, t.listener.Addr().String())
	delete(s.routes, id)
}
func (s *security) close() {
	s.Lock()
	defer s.Unlock()
	for id := range s.routes {
		s.drop(id)
	}
}
func (s *security) manage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !control.Authorized(r, s.admin) {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method == "GET" {
		s.Lock()
		defer s.Unlock()
		items := []any{}
		for _, g := range s.grants {
			g.Digest = ""
			ready, active := 0, 0
			var last time.Time
			if g.Joined && !g.Revoked {
				for id, t := range s.routes {
					if owns(g.Host, id) {
						if t.waiting || t.active > 0 {
							ready++
						}
						active += t.active
						if t.last.After(last) {
							last = t.last
						}
					}
				}
			}
			items = append(items, struct {
				grant
				Ready, Active int
				Last          time.Time
			}{g, ready, active, last})
		}
		control.JSON(w, 200, map[string]any{"items": items, "tls": r.TLS != nil, "certificate": s.certs.status()})
		return
	}
	if r.TLS == nil || r.TLS.Version != tls.VersionTLS13 {
		http.Error(w, "HTTPS required", 403)
		return
	}
	var in struct {
		Host, ID string
		Minutes  int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	s.Lock()
	defer s.Unlock()
	if r.Method == "DELETE" {
		g, ok := s.grants[in.ID]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if g.Revoked {
			w.WriteHeader(204)
			return
		}
		g.Revoked = true
		g.Digest = ""
		if s.save(g) != nil {
			http.Error(w, "storage failure", 500)
			return
		}
		if g.Joined {
			s.registry.ForgetNode(g.Host)
			for id := range s.routes {
				if owns(g.Host, id) {
					s.drop(id)
				}
			}
		}
		w.WriteHeader(204)
		return
	}
	host := strings.ToLower(strings.TrimSpace(in.Host))
	if r.Method != "POST" || !hostPattern.MatchString(host) || in.Minutes < 1 || in.Minutes > 1440 {
		http.Error(w, "invalid host or lifetime", 400)
		return
	}
	for _, g := range s.grants {
		if g.Host == host && !g.Revoked && (g.Joined || time.Now().Before(g.Expires)) {
			http.Error(w, "host already enrolled or pending", 409)
			return
		}
	}
	key := "join_" + rand.Text()
	if m := s.certs; m != nil && m.ca != nil {
		key = control.Invitation{Gateway: m.origin, Host: host, CA: base64.StdEncoding.EncodeToString(m.ca.Raw), Nonce: rand.Text()}.Encode()
	}
	g := grant{ID: rand.Text(), Host: host, Expires: time.Now().UTC().Add(time.Duration(in.Minutes) * time.Minute), Digest: digest(key)}
	if s.save(g) != nil {
		http.Error(w, "storage failure", 500)
		return
	}
	control.JSON(w, 201, map[string]string{"token": key, "id": g.ID})
}
func (s *security) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/internal/enrollment" {
			s.manage(w, r)
			return
		}
		secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if r.TLS != nil && control.Authorized(r, s.admin) && (path == "/internal/workers/heartbeat" || path == "/internal/nodes/heartbeat") {
			http.Error(w, "TLS gateway requires node enrollment", 403)
			return
		}
		if !ok || (!strings.HasPrefix(secret, "join_") && !strings.HasPrefix(secret, "node_")) || control.Authorized(r, s.admin) {
			next.ServeHTTP(w, r)
			return
		}
		deny := func() { http.Error(w, "node credential rejected", 403) }
		if r.Method != "POST" || r.TLS == nil || r.TLS.Version != tls.VersionTLS13 || r.URL.RawPath != "" {
			deny()
			return
		}
		if path != "/internal/enroll" && path != "/internal/nodes/heartbeat" && path != "/internal/workers/heartbeat" && path != "/internal/workers/departure" && path != "/internal/rpc" {
			deny()
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			deny()
			return
		}
		s.Lock()
		hash := digest(secret)
		var g grant
		for _, v := range s.grants {
			if v.Digest == hash && !v.Revoked {
				g = v
				break
			}
		}
		if path == "/internal/rpc" && g.Joined {
			s.upgrade(w, r, g.Host)
			return
		}
		defer s.Unlock()
		if g.ID == "" {
			deny()
			return
		}
		if path == "/internal/enroll" {
			if g.Joined || !time.Now().Before(g.Expires) || !strings.EqualFold(string(data), g.Host) {
				deny()
				return
			}
			key := "node_" + rand.Text()
			g.Joined = true
			g.Digest = digest(key)
			if s.save(g) != nil {
				http.Error(w, "storage failure", 500)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			control.JSON(w, 200, map[string]string{"credential": key})
			return
		}
		if !g.Joined {
			deny()
			return
		}
		switch path {
		case "/internal/nodes/heartbeat":
			var n control.Node
			if json.Unmarshal(data, &n) != nil || !strings.EqualFold(n.HostID, g.Host) {
				deny()
				return
			}
			for _, m := range n.Managed {
				if !owns(g.Host, m.ID) || m.ID != g.Host+"-"+strings.ToLower(m.Device) {
					deny()
					return
				}
			}
			n.HostID = g.Host
			n.Runtime = nil
			data, _ = json.Marshal(n)
		case "/internal/workers/heartbeat", "/internal/workers/departure":
			var v control.Worker
			if json.Unmarshal(data, &v) != nil || !owns(g.Host, v.ID) {
				deny()
				return
			}
			t := s.routes[v.ID]
			if t == nil || t.instance != v.Instance {
				http.Error(w, "TLS tunnel pending", 503)
				return
			}
			if path == "/internal/workers/departure" {
				s.drop(v.ID)
				w.WriteHeader(204)
				return
			}
			if !strings.EqualFold(v.HostID, g.Host) || !v.Managed || v.Serve != "" || v.DirectOnly {
				deny()
				return
			}
			v.HostID = g.Host
			v.RPC = t.listener.Addr().String()
			data, _ = json.Marshal(v)
		default:
			deny()
			return
		}
		// Forward only the normalized, host-bound heartbeat to the existing handlers.
		r.Body = io.NopCloser(bytes.NewReader(data))
		r.ContentLength = int64(len(data))
		r.Header.Set("Authorization", "Bearer "+s.admin)
		next.ServeHTTP(w, r)
	})
}

// Called with the lock held. A TLS stream is paired with one local llama.cpp connection.
func (s *security) upgrade(w http.ResponseWriter, r *http.Request, host string) {
	id, instance := r.Header.Get("X-Worker"), r.Header.Get("X-Instance")
	h, ok := w.(http.Hijacker)
	if !ok || !owns(host, id) || len(instance) != 32 || r.Header.Get("Upgrade") != "kiki-rpc" {
		s.Unlock()
		http.Error(w, "invalid tunnel", 400)
		return
	}
	t := s.routes[id]
	if t != nil && t.instance != instance {
		s.drop(id)
		t = nil
	}
	if t == nil {
		count := 0
		for k := range s.routes {
			if owns(host, k) {
				count++
			}
		}
		if count >= 129 {
			s.Unlock()
			http.Error(w, "worker limit", 429)
			return
		}
		l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			s.Unlock()
			http.Error(w, "listen failed", 500)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		t = &tunnel{listener: l, instance: instance, ctx: ctx, cancel: cancel}
		s.routes[id] = t
	}
	if t.waiting {
		s.Unlock()
		http.Error(w, "already waiting", 409)
		return
	}
	if id == host+"-coordinator" {
		s.registry.CoordinatorRoute(host, t.listener.Addr().String(), instance)
	}
	t.waiting = true
	s.Unlock()
	var active bool
	defer func() {
		s.Lock()
		defer s.Unlock()
		if active {
			t.active--
		} else {
			t.waiting = false
		}
		if !t.waiting && t.active == 0 {
			time.AfterFunc(10*time.Second, func() {
				s.Lock()
				defer s.Unlock()
				if s.routes[id] == t && !t.waiting && t.active == 0 {
					s.drop(id)
				}
			})
		}
	}()
	conn, b, err := h.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	b.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: kiki-rpc\r\n\r\n")
	if b.Flush() != nil {
		return
	}
	t.listener.SetDeadline(time.Now().Add(24 * time.Second))
	local, err := t.listener.Accept()
	if err != nil {
		return
	}
	defer local.Close()
	stop := context.AfterFunc(t.ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err = conn.Write([]byte{1}); err != nil {
		return
	}
	var ack [1]byte
	if _, err = io.ReadFull(conn, ack[:]); err != nil || ack[0] != 1 {
		return
	}
	conn.SetDeadline(time.Time{})
	s.Lock()
	active = true
	t.waiting = false
	t.active++
	t.last = time.Now().UTC()
	s.Unlock()
	control.Bridge(t.ctx, conn, local)
}
