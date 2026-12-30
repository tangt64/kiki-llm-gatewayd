package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUIRoutes(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "admin", true, false, true, false, false)
	for _, path := range []string{"/", "/ui/app.js", "/ui/styles.css"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 || response.Header().Get("Content-Security-Policy") == "" || response.Body.Len() == 0 {
			t.Fatalf("asset %s: %d", path, response.Code)
		}
	}
	for _, auth := range []string{"", "Bearer inference", "Bearer admin"} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/internal/ui/config", nil)
		request.Header.Set("Authorization", auth)
		mux.ServeHTTP(response, request)
		if auth == "Bearer admin" {
			if response.Code != 200 || !strings.Contains(response.Body.String(), `"models":true`) || !strings.Contains(response.Body.String(), `"cache":false`) {
				t.Fatalf("config %d: %s", response.Code, response.Body)
			}
		} else if response.Code != 401 {
			t.Fatalf("unauthorized config %d", response.Code)
		}
	}
}

func TestLocalUI(t *testing.T) {
	const addr = "127.0.0.1:18780"
	for _, tc := range []struct{ path, site, host, remote, origin, want string }{
		{"/internal/ui/config", "same-origin", addr, addr, "", "Bearer a"},
		{"/v1/chat/completions", "same-origin", addr, addr, "http://" + addr, "Bearer b"},
		{"/v1/chat/completions", "same-origin", addr, addr, "http://other", ""},
		{"/internal/workers", "cross-site", addr, addr, "", ""},
		{"/internal/workers", "same-origin", "other", addr, "", ""},
		{"/internal/workers", "same-origin", addr, "192.168.1.2:1234", "", ""},
	} {
		method := "GET"
		if tc.origin != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "http://"+tc.host+tc.path, nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("X-Kiki-UI", "local")
		r.Header.Set("Sec-Fetch-Site", tc.site)
		r.Header.Set("Origin", tc.origin)
		localUI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != tc.want {
				t.Errorf("%+v got %q", tc, got)
			}
		}), addr, "a", "b").ServeHTTP(httptest.NewRecorder(), r)
	}
}

func TestDemoManagementReadOnly(t *testing.T) {
	handler := demoUI(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), "127.0.0.1:25880", "admin", "infer")
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		r := httptest.NewRequest(method, "http://127.0.0.1:25880/internal/models", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(method, w.Code)
		}
	}
}
