package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

//go:embed guest.js
var script []byte

func main() {
	addr := flag.String("listen", "127.0.0.1:25900", "guest listener")
	gateway := flag.String("gateway", "", "optional HTTPS gateway origin")
	port := flag.String("port", "25901", "dedicated loopback gateway port")
	model := flag.String("model", "", "single allowed model")
	cert := flag.String("cert", "", "HTTPS certificate")
	key := flag.String("key", "", "HTTPS key")
	flag.Parse()
	token, guest := os.Getenv("KIKI_API_TOKEN"), os.Getenv("KIKI_DEMO_TOKEN")
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !net.ParseIP(host).IsLoopback() && (*cert == "" || *key == "" || guest == "") || guest != "" && len(guest) < 32 || token == "" || token == guest || *model == "" {
		log.Fatal("need model, distinct inference credential and, outside loopback, TLS and a 32+ character guest token")
	}
	if _, err := net.LookupPort("tcp", *port); err != nil {
		log.Fatal(err)
	}
	base := "http://127.0.0.1:" + *port
	if *gateway != "" {
		u, e := url.Parse(*gateway)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			log.Fatal("expected HTTPS gateway origin")
		}
		base = *gateway
	}
	s := http.Server{Addr: *addr, Handler: viewer(base, *model, token, guest), ReadTimeout: 6 * time.Second, WriteTimeout: 70 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	if *cert != "" || *key != "" {
		log.Fatal(s.ListenAndServeTLS(*cert, *key))
	}
	log.Fatal(s.ListenAndServe())
}

func viewer(base, model, token, guest string) http.Handler {
	slots := make(chan struct{}, 2)
	client := http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Shared quota also bounds traffic from clients rotating addresses.
	budget := 12
	reset := time.Now()
	var lock sync.Mutex
	allow := func() bool {
		lock.Lock()
		defer lock.Unlock()
		if time.Since(reset) >= time.Minute {
			reset = time.Now()
			budget = 12
		}
		if budget == 0 {
			return false
		}
		budget--
		return true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch {
		case r.Method == "GET" && r.RequestURI == "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		case r.Method == "GET" && r.RequestURI == "/guest.js":
			w.Header().Set("Content-Type", "application/javascript")
			w.Write(script)
			return
		case r.Method != "POST" || r.RequestURI != "/ask":
			http.NotFound(w, r)
			return
		}
		if guest == "" {
			h, _, _ := net.SplitHostPort(r.Host)
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			if !net.ParseIP(ip).IsLoopback() || !net.ParseIP(h).IsLoopback() || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
				w.WriteHeader(403)
				return
			}
		} else if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+guest)) != 1 {
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
			w.WriteHeader(403)
			return
		}
		var in struct{ Prompt string }
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || len(in.Prompt) == 0 || len(in.Prompt) > 768 {
			w.WriteHeader(400)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(429)
			return
		}
		if !allow() {
			w.WriteHeader(429)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		body, _ := json.Marshal(map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": in.Prompt}}, "max_tokens": 48, "stream": false})
		req, err := http.NewRequestWithContext(ctx, "POST", base+"/v1/chat/completions", bytes.NewReader(body))
		if err != nil {
			w.WriteHeader(500)
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer res.Body.Close()
		var out struct {
			Choices []struct{ Message struct{ Content string } }
		}
		if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&out) != nil || len(out.Choices) == 0 {
			w.WriteHeader(502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"answer": out.Choices[0].Message.Content})
	})
}
