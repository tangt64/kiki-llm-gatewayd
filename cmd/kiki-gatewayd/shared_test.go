package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSharedEndpoint(t *testing.T) {
	for _, raw := range []string{"http://localhost:19326", "http://0.0.0.0:19326", "http://127.0.0.1:19326/v1", "http://127.0.0.1:19326?x=1"} {
		u, _ := url.Parse(raw)
		if validSharedOrigin(u) {
			t.Fatal(raw)
		}
	}
	var checks atomic.Int32
	var bad atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checks.Add(1)
		if r.Header.Get("Authorization") != "Bearer local" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/health":
			io.WriteString(w, `{"status":"ok"}`)
		case "/v1/models":
			if bad.Load() {
				io.WriteString(w, `{"data":[]}`)
			} else {
				io.WriteString(w, `{"data":[{"id":"shared"}]}`)
			}
		default:
			t.Error(r.URL)
		}
	}))
	defer srv.Close()
	s := sharedServer{origin: srv.URL, model: "shared", token: "local"}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, item := range []struct {
		body   string
		status int
	}{{`{"model":"other"}`, 400}, {`{"model":"shared","MODEL":"other"}`, 400}, {`{"model":"shared"}`, 204}, {`{"model":"shared"}`, 503}} {
		bad.Store(item.status == 503)
		w := httptest.NewRecorder()
		s.forward(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(item.body)), next)
		if w.Code != item.status {
			t.Fatal(w.Code)
		}
	}
	if checks.Load() != 4 {
		t.Fatal(checks.Load())
	}
	w := httptest.NewRecorder()
	s.status("admin")(w, httptest.NewRequest("GET", "/internal/ui/shared", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
