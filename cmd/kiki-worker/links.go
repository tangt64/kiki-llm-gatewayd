package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/control"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const linkBytes = 1 << 20
const linkPath = "/kiki/link"

func linkHandler(key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !control.Authorized(r, key) {
			w.WriteHeader(403)
			return
		}
		if r.ContentLength != 0 && r.ContentLength != linkBytes {
			w.WriteHeader(400)
			return
		}
		n, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, linkBytes))
		if err != nil || n != r.ContentLength {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(204)
	}
}
func probeLink(ctx context.Context, c *http.Client, addr, key string, payload []byte) (control.Link, error) {
	var times []float64
	for i := 0; i < 6; i++ {
		count := 1
		if i > 0 && i < 4 {
			count = 24
		}
		start := time.Now()
		for j := 0; j < count; j++ {
			data := payload[:0]
			if i >= 4 {
				data = payload
			}
			req, err := http.NewRequestWithContext(ctx, "POST", "http://"+addr+linkPath, bytes.NewReader(data))
			if err != nil {
				return control.Link{}, err
			}
			req.Header.Set("Authorization", "Bearer "+key)
			res, err := c.Do(req)
			if err != nil {
				return control.Link{}, err
			}
			res.Body.Close()
			if res.StatusCode != 204 {
				return control.Link{}, fmt.Errorf("link probe status %d", res.StatusCode)
			}
		}
		if i != 0 {
			times = append(times, time.Since(start).Seconds()/float64(count))
		}
	}
	sort.Float64s(times[:3])
	if times[1] <= 0 || times[3]+times[4] <= 0 {
		return control.Link{}, fmt.Errorf("clock resolution insufficient")
	}
	return control.Link{RTT: times[1] * 1000, MBps: 2 / (times[3] + times[4])}, nil
}

func runLinks(ctx context.Context, listen, targets string) (func() map[string]control.Link, func(), error) {
	none := func() map[string]control.Link { return nil }
	if listen == "" && targets == "" {
		return none, func() {}, nil
	}
	key := os.Getenv("KIKI_LINK_TOKEN")
	if key == "" || key == os.Getenv("KIKI_WORKER_TOKEN") {
		return nil, nil, fmt.Errorf("set a separate KIKI_LINK_TOKEN")
	}
	check := func(a string) bool {
		h, p, e := net.SplitHostPort(a)
		ip := net.ParseIP(h)
		port, err := net.LookupPort("tcp", p)
		return e == nil && ip != nil && (ip.IsPrivate() || ip.IsLoopback()) && err == nil && port > 0
	}
	peers := map[string]string{}
	if targets != "" {
		for _, pair := range strings.Split(targets, ",") {
			id, addr, ok := strings.Cut(pair, "=")
			if !ok || id == "" || len(id) > 128 || !check(addr) || len(peers) >= 32 {
				return nil, nil, fmt.Errorf("invalid -link-peers")
			}
			peers[id] = addr
		}
	}
	var srv *http.Server
	if listen != "" {
		if !check(listen) {
			return nil, nil, fmt.Errorf("use private IP:port for -link-listen")
		}
		ln, err := net.Listen("tcp", listen)
		if err != nil {
			return nil, nil, err
		}
		mux := http.NewServeMux()
		mux.HandleFunc(linkPath, linkHandler(key))
		srv = &http.Server{Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second}
		go srv.Serve(ln)
	}
	ctx, cancel := context.WithCancel(ctx)
	var latest atomic.Pointer[map[string]control.Link]
	go func() {
		c := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		defer c.CloseIdleConnections()
		payload := make([]byte, linkBytes)
		for {
			results := map[string]control.Link{}
			for id, addr := range peers {
				if ctx.Err() != nil {
					return
				}
				link, err := probeLink(ctx, c, addr, key, payload)
				if err == nil {
					link.At = time.Now()
					results[id] = link
				}
			}
			latest.Store(&results)
			delay := time.Minute
			if len(results) != len(peers) {
				delay = 10 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
	return func() map[string]control.Link {
			if p := latest.Load(); p != nil {
				return *p
			}
			return nil
		}, func() {
			cancel()
			if srv != nil {
				srv.Close()
			}
		}, nil
}
