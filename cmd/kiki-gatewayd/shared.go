package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/cudaagent"
)

// Shared mode has no lifecycle authority over the native server.
type sharedServer struct {
	origin string
	token  string
	model  string
	report string
}

func validSharedOrigin(u *url.URL) bool {
	return u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback() && u.Port() != "" && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.User == nil
}

var sharedClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 2},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s sharedServer) ready(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, path := range []string{"/health", "/v1/models"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.origin+path, nil)
		if err != nil {
			return false
		}
		if s.token != "" {
			req.Header.Set("Authorization", "Bearer "+s.token)
		}
		res, err := sharedClient.Do(req)
		if err != nil {
			return false
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK {
			return false
		}
		var result struct {
			Status string
			Data   []struct{ ID string }
		}
		if json.Unmarshal(b, &result) != nil {
			return false
		}
		if path == "/health" {
			if result.Status != "ok" {
				return false
			}
			continue
		}
		for _, m := range result.Data {
			if m.ID == s.model {
				return true
			}
		}
	}
	return false
}

func (s sharedServer) status(admin string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, admin) {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		control.JSON(w, 200, map[string]any{"model": s.model, "ready": s.ready(r.Context()), "observer": s.report != "", "cuda": cudaagent.Read(s.report, time.Now())})
	}
}

// Normalize the model key before proxying. The existing process must never
// receive a request for a different model, including duplicate JSON keys.
func (s sharedServer) forward(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if r.Method == http.MethodPost {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		r.Body.Close()
		var body map[string]json.RawMessage
		var id string
		if err != nil || json.Unmarshal(data, &body) != nil || json.Unmarshal(body["model"], &id) != nil || id != s.model {
			http.Error(w, "expected configured shared model", 400)
			return
		}
		for k := range body {
			if k != "model" && strings.EqualFold(k, "model") {
				http.Error(w, "ambiguous model key", 400)
				return
			}
		}
		data, err = json.Marshal(body)
		if err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		r.ContentLength = int64(len(data))
	}
	if !s.ready(r.Context()) {
		control.JSON(w, 503, map[string]string{"error": "shared server or model unavailable"})
		return
	}
	if r.Method == http.MethodGet {
		control.JSON(w, 200, map[string]any{"object": "list", "data": []map[string]string{{"object": "model", "id": s.model}}})
		return
	}
	next.ServeHTTP(w, r)
}
