package main

import (
	"bytes"
	"embed"
	"net"
	"net/http"
	"strings"

	"kiki-llm-gatewayd/internal/buildinfo"
	"kiki-llm-gatewayd/internal/control"
)

//go:embed web/*
var webAssets embed.FS

func registerUI(mux *http.ServeMux, token string, models, cache, chats, local, shared bool) {
	mux.HandleFunc("GET /draft", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) })
	for route, asset := range map[string]string{
		"GET /{$}":                     "index.html",
		"GET /ui/kiki-llm-gateway.svg": "kiki-llm-gateway.svg",
		"GET /ui/app.js":               "app.js",
		"GET /ui/styles.css":           "styles.css",
	} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Cache-Control", "no-store")
			if asset == "index.html" {
				page, _ := webAssets.ReadFile("web/index.html")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if local {
					page = bytes.Replace(page, []byte("<body>"), []byte("<body data-local>"), 1)
				}
				w.Write(bytes.Replace(page, []byte("{{KIKI_VERSION}}"), []byte(buildinfo.Version), 1))
				return
			}
			http.ServeFileFS(w, r, webAssets, "web/"+asset)
		})
	}
	mux.HandleFunc("GET /internal/ui/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !control.Authorized(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		control.JSON(w, http.StatusOK, map[string]bool{"models": models, "cache": cache, "chats": chats, "shared": shared})
	})
}

// Local UI trusts processes on this PC. Never expose it through a reverse proxy.
func localUI(next http.Handler, addr, admin, inference string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		origin := r.Header.Get("Origin")
		scheme := "http://"
		if r.TLS != nil {
			scheme = "https://"
		}
		if err == nil && net.ParseIP(host).IsLoopback() && r.Host == addr &&
			r.Header.Get("Authorization") == "" && r.Header.Get("X-Kiki-UI") == "local" &&
			r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
			(origin == scheme+addr || (origin == "" && r.Method == "GET")) &&
			r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-For") == "" {
			path := r.URL.Path
			switch {
			case path == "/v1/chat/completions" && r.Method == "POST":
				r.Header.Set("Authorization", "Bearer "+inference)
			case path == "/internal/ui/shared", path == "/internal/ui/benchmark", path == "/internal/ui/worker-cache", path == "/internal/ui/files", path == "/internal/ui/config", path == "/internal/ui/events", path == "/internal/workers", path == "/internal/groups",
				path == "/internal/enrollment", path == "/internal/runtimes", path == "/internal/nodes", path == "/internal/nodes/control", path == "/internal/models", strings.HasPrefix(path, "/internal/models/"),
				path == "/internal/cache", strings.HasPrefix(path, "/internal/cache/"),
				strings.HasPrefix(path, "/internal/chat/"):
				r.Header.Set("Authorization", "Bearer "+admin)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Keep node registration and administrative writes off the HTTP demo listener.
func demoUI(next http.Handler, addr, admin, inference string) http.Handler {
	local := localUI(next, addr, admin, inference)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || r.Header.Get("Authorization") != "" || r.Method != "GET" && !(r.Method == "POST" && r.URL.Path == "/v1/chat/completions") {
			http.Error(w, "local demo: read-only management", http.StatusForbidden)
			return
		}
		local.ServeHTTP(w, r)
	})
}
