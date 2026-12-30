package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"kiki-llm-gatewayd/internal/chatstore"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/modelcache"
)

// RPC model servers have independent lifetimes. Never reuse a connection
// left by a previous SSE response for another queued POST.
var inferenceTransport = &http.Transport{
	DisableKeepAlives: true,
	DialContext:       (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
}

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	upstream := flag.String("upstream", "http://127.0.0.1:8081", "configured llama-server URL")
	inspect := flag.Bool("shared-inspect", false, "sample the local Windows llama-server process and GPU counters")
	sharedLog := flag.String("shared-log", "", "trusted current server startup log")
	sharedGGUF := flag.String("shared-gguf", "", "trusted local GGUF for layer metadata")
	sharedModel := flag.String("shared-model", "", "use only this existing model on a loopback upstream")
	cudaReport := flag.String("cuda-report", "", "optional local CUDA observer report for shared mode")
	modelDir := flag.String("model-dir", "", "enable managed inference from this GGUF directory")
	canary := flag.String("runtime-canary", "", "optional local GGUF for post-update one-token RPC inference")
	registryFile := flag.String("runtime-registry", "", "trusted runtime catalog for managed cluster")
	llamaBin := flag.String("llama-bin", "llama-server", "managed llama-server executable")
	workerTTL := flag.Duration("worker-ttl", 20*time.Second, "worker heartbeat expiry")
	cacheDir := flag.String("cache-dir", "", "enable managed GGUF cache in a dedicated directory")
	cacheMiB := flag.Int64("cache-mib", 20480, "maximum cached and in-flight model bytes in MiB")
	cacheLocal := flag.Bool("cache-local-http", false, "allow HTTP downloads from loopback mirrors")
	chatDir := flag.String("chat-dir", "kiki-chat", "persistent chat session directory (empty disables storage)")
	modelStateDir := flag.String("model-state-dir", "kiki-model-state", "persistent managed model state directory (empty disables restoration)")
	local := flag.Bool("local-ui", false, "trust same-origin browser requests on a private loopback listener")
	cert := flag.String("tls-cert", "", "HTTPS certificate PEM")
	key := flag.String("tls-key", "", "HTTPS key PEM")
	demo := flag.String("demo-listen", "", "optional loopback HTTP viewer for a local TLS gateway")
	auto := flag.Bool("tls-auto", false, "issue and renew a gateway certificate")
	name := flag.String("tls-name", "", "reachable certificate DNS name or IP for agents")
	lifetime := flag.Duration("tls-lifetime", 90*24*time.Hour, "automatic leaf certificate lifetime")
	flag.Parse()
	if *auto && (*cert != "" || *key != "") {
		log.Fatal("choose either automatic or manual TLS")
	}
	if (*cert == "") != (*key == "") {
		log.Fatal("both TLS files required")
	}
	if *local {
		host, _, err := net.SplitHostPort(*addr)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			log.Fatal("-local-ui requires a numeric loopback listen address")
		}
	}
	workerToken, apiToken := os.Getenv("KIKI_WORKER_TOKEN"), os.Getenv("KIKI_API_TOKEN")
	if workerToken == "" || apiToken == "" || workerToken == apiToken {
		log.Fatal("set distinct KIKI_WORKER_TOKEN and KIKI_API_TOKEN")
	}
	target, err := url.Parse(*upstream)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" || target.User != nil {
		log.Fatal("invalid upstream URL")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *workerTTL < 4*time.Second {
		log.Fatal("worker-ttl must be at least 4s")
	}
	reg := control.NewRegistry(*workerTTL)
	if err := reg.OpenRuntimeRegistry(ctx, *registryFile, *modelStateDir, *canary); err != nil {
		log.Fatal(err)
	}
	var cache *modelcache.Cache
	if *cacheDir != "" {
		if *cacheMiB <= 0 || *cacheMiB > 1<<30 {
			log.Fatal("invalid cache-mib")
		}
		cache, err = modelcache.New(*cacheDir, *cacheMiB*1024*1024, *cacheLocal)
		if err != nil {
			log.Fatal(err)
		}
		defer cache.Close()
	}
	upstreamToken := os.Getenv("KIKI_UPSTREAM_TOKEN")
	shared := sharedServer{origin: target.String(), token: upstreamToken, model: *sharedModel, report: *cudaReport}
	if *inspect || *sharedLog != "" || *sharedGGUF != "" {
		if *sharedModel == "" || target.Hostname() != "127.0.0.1" {
			log.Fatal("shared inspection requires a 127.0.0.1 shared model")
		}
		shared.inspector = &sharedInspector{logPath: *sharedLog, ggufPath: *sharedGGUF}
	}
	if *cudaReport != "" && *sharedModel == "" {
		log.Fatal("-cuda-report requires -shared-model")
	}
	if *sharedModel != "" && (*modelDir != "" || *canary != "" || *registryFile != "" || !validSharedOrigin(target) || strings.TrimSpace(*sharedModel) != *sharedModel) {
		log.Fatal("-shared-model requires a loopback HTTP origin without managed inference or runtime management")
	}
	var manager *control.ModelFleet
	if *modelDir != "" {
		if target.Scheme != "http" || target.Path != "" || target.RawQuery != "" {
			log.Fatal("managed upstream requires plain loopback HTTP origin")
		}
		if upstreamToken == "" {
			var key [32]byte
			if _, err := rand.Read(key[:]); err != nil {
				log.Fatal(err)
			}
			upstreamToken = hex.EncodeToString(key[:])
		}
		manager, err = control.NewModelFleet(reg, *modelDir, *llamaBin, target.Host, upstreamToken, cache, *modelStateDir)
		if err != nil {
			log.Fatal(err)
		}
		defer manager.Shutdown()
	}
	mux := http.NewServeMux()
	reg.RuntimeRoutes(mux, workerToken)
	reg.RegisterNodes(mux, workerToken, time.Now)
	if err := reg.LoadPolicies(*modelStateDir); err != nil {
		log.Fatal(err)
	}
	defer registerBench(ctx, mux, manager, workerToken, *modelStateDir)()
	events, err := openEvents(*modelStateDir)
	if err != nil {
		log.Fatal(err)
	}
	eventCtx, cancelEvents := context.WithCancel(ctx)
	eventsDone := make(chan struct{})
	go func() { defer close(eventsDone); events.monitor(eventCtx, reg, manager) }()
	defer func() { cancelEvents(); <-eventsDone }()
	mux.HandleFunc("GET /internal/ui/events", events.handler(workerToken))
	var chats *chatstore.Store
	if *chatDir != "" {
		chats, err = chatstore.Open(*chatDir)
		if err != nil {
			log.Fatal(err)
		}
		defer chats.Close()
		registerChat(mux, workerToken, chats)
	}
	registerUI(mux, workerToken, manager != nil, cache != nil, chats != nil, *local, *sharedModel != "")
	if *sharedModel != "" {
		mux.HandleFunc("GET /internal/ui/shared", shared.status(workerToken))
		if shared.inspector != nil {
			go shared.inspect(ctx)
		}
	}
	if cache != nil {
		registerCache(mux, cache, workerToken)
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		control.JSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /internal/workers/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var worker control.Worker
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&worker) != nil || worker.ID == "" || len(worker.ID) > 128 || len(worker.Devices) != 1 || worker.Devices[0].Name == "" {
			http.Error(w, "invalid worker", 400)
			return
		}
		if _, _, err := net.SplitHostPort(worker.RPC); err != nil {
			http.Error(w, "invalid RPC endpoint", 400)
			return
		}
		if worker.Serve != "" {
			host, port, e := net.SplitHostPort(worker.Serve)
			peer, _, _ := net.SplitHostPort(r.RemoteAddr)
			if e != nil || port == "" || net.ParseIP(host) == nil || !net.ParseIP(host).Equal(net.ParseIP(peer)) || worker.Instance == "" {
				http.Error(w, "invalid worker serving endpoint", 400)
				return
			}
		}
		reg.Update(worker)
		control.JSON(w, 200, map[string]any{"status": "registered", "disk_task": reg.DiskTask(worker)})
	})
	mux.HandleFunc("POST /internal/ui/worker-cache", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var c control.DiskCommand
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		id, err := reg.QueueDisk(c)
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		control.JSON(w, 202, map[string]string{"id": id})
	})
	mux.HandleFunc("GET /internal/ui/files", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		files := []string{}
		if *modelDir != "" {
			entries, err := os.ReadDir(*modelDir)
			if err != nil {
				http.Error(w, "model directory unavailable", 500)
				return
			}
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".gguf") {
					files = append(files, entry.Name())
				}
			}
		}
		control.JSON(w, 200, files)
	})
	mux.HandleFunc("GET /internal/deployment", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		q := r.URL.Query()
		job, path := reg.Assignment(q.Get("worker"), q.Get("instance"), q.Get("job"), q.Get("phase"))
		if q.Has("file") {
			if path == "" || job.ID != q.Get("file") {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, path)
			return
		}
		control.JSON(w, 200, job)
	})
	mux.HandleFunc("GET /internal/workers", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		control.JSON(w, 200, reg.Active())
	})
	mux.HandleFunc("POST /internal/workers/departure", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		var worker control.Worker
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&worker) != nil || worker.ID == "" || worker.Instance == "" {
			http.Error(w, "invalid worker departure", 400)
			return
		}
		reg.Retire(worker.ID, worker.Instance, worker.RPC)
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /internal/groups", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager != nil {
			http.Error(w, "use managed model API", 409)
			return
		}
		var req control.Request
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		group, err := reg.Reserve(req)
		if err != nil {
			status := 500
			switch {
			case errors.Is(err, control.ErrInvalid):
				status = 400
			case errors.Is(err, control.ErrConflict):
				status = 409
			case errors.Is(err, control.ErrCapacity):
				status = 503
			}
			control.JSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		control.JSON(w, 200, group)
	})
	mux.HandleFunc("GET /internal/groups", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		control.JSON(w, 200, reg.Groups())
	})
	mux.HandleFunc("DELETE /internal/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager != nil {
			http.Error(w, "use managed model API", 409)
			return
		}
		reg.Release(r.PathValue("id"))
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /internal/models/prefetch", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager == nil {
			http.Error(w, "managed inference disabled", 409)
			return
		}
		var req control.PrefetchRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		result, err := manager.Prefetch(r.Context(), req)
		if err != nil {
			control.JSON(w, control.ModelErrorStatus(err), map[string]string{"error": err.Error()})
			return
		}
		control.JSON(w, 200, result)
	})
	mux.HandleFunc("POST /internal/models", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager == nil {
			http.Error(w, "managed inference disabled", 409)
			return
		}
		var req control.ModelRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil || strings.ContainsAny(req.ID, "/\\") {
			http.Error(w, "invalid request", 400)
			return
		}
		deadline := time.Now().Add(20 * time.Second)
		result, err := manager.Start(r.Context(), req)
		for errors.Is(err, control.ErrCapacity) && time.Now().Before(deadline) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
			result, err = manager.Start(r.Context(), req)
		}
		if err != nil {
			control.JSON(w, control.ModelErrorStatus(err), map[string]string{"error": err.Error()})
			return
		}
		control.JSON(w, 200, result)
	})
	mux.HandleFunc("GET /internal/models", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager == nil {
			http.Error(w, "managed inference disabled", 409)
			return
		}
		control.JSON(w, 200, manager.Statuses())
	})
	mux.HandleFunc("DELETE /internal/models/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, workerToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager == nil {
			http.Error(w, "managed inference disabled", 409)
			return
		}
		if err := manager.Stop(r.PathValue("id")); err != nil {
			control.JSON(w, control.ModelErrorStatus(err), map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(204)
	})
	newProxy := func(target *url.URL) *httputil.ReverseProxy {
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.FlushInterval = -1
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, e error) {
			control.JSON(w, 503, map[string]any{"error": map[string]string{"message": "inference upstream unavailable"}})
		}
		direct := proxy.Director
		proxy.Director = func(r *http.Request) {
			direct(r)
			r.Host = target.Host
			r.Header.Del("Authorization")
			if upstreamToken != "" {
				r.Header.Set("Authorization", "Bearer "+upstreamToken)
			}
		}
		return proxy
	}
	proxy := newProxy(target)
	limit := make(chan struct{}, 1)
	forward := func(w http.ResponseWriter, r *http.Request) {
		if !control.Authorized(r, apiToken) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if manager != nil {
			if r.Method == http.MethodGet {
				ids := manager.ReadyIDs()
				if len(ids) == 0 {
					control.JSON(w, 503, map[string]string{"error": "managed model unavailable"})
					return
				}
				data := make([]map[string]string, 0, len(ids))
				for _, id := range ids {
					data = append(data, map[string]string{"id": id, "object": "model", "owned_by": "kiki"})
				}
				control.JSON(w, 200, map[string]any{"object": "list", "data": data})
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
			_ = r.Body.Close()
			if err != nil {
				http.Error(w, "invalid or oversized inference request", 400)
				return
			}
			var req struct {
				Model  string
				Stream bool
				N      int
				Tools  json.RawMessage
			}
			if json.Unmarshal(body, &req) != nil || req.Model == "" {
				http.Error(w, "model ID required", 400)
				return
			}
			if req.Stream && req.N <= 1 && len(req.Tools) == 0 && manager.ReplicaNumber(req.Model, "") > 0 {
				serveReplicaStream(w, r, manager, req.Model, upstreamToken, body)
				return
			}
			body, hideUsage := usageRequest(body)
			exclude := ""
			for {
				var usage control.Usage
				address, runCtx, release, status := manager.DispatchMeasured(r.Context(), req.Model, exclude, &usage, body)
				if status != 200 {
					message := "managed model unavailable"
					if status == 404 {
						message = "unknown managed model"
					}
					if status == 429 {
						message = "model inference busy"
					}
					control.JSON(w, status, map[string]string{"error": message})
					return
				}
				failed := false
				func() {
					success := false
					defer func() { release(success && !failed) }()
					requestCtx, cancel := context.WithCancel(r.Context())
					defer cancel()
					stop := context.AfterFunc(runCtx, cancel)
					defer stop()
					r := r.Clone(requestCtx)
					r.Body = io.NopCloser(bytes.NewReader(body))
					r.ContentLength = int64(len(body))
					r.Header.Del("Accept-Encoding")
					up := newProxy(&url.URL{Scheme: "http", Host: address})
					up.Transport = inferenceTransport
					up.ModifyResponse = func(res *http.Response) error {
						success = res.StatusCode >= 200 && res.StatusCode < 300
						if success {
							trackUsage(res, req.Stream, hideUsage, &usage)
						}
						return nil
					}
					up.ErrorHandler = func(_ http.ResponseWriter, _ *http.Request, err error) {
						log.Printf("inference transport %s: %v", address, err)
						failed = true
					}
					up.ServeHTTP(w, r)
				}()
				if !failed || r.Context().Err() != nil {
					return
				}
				if exclude != "" {
					http.Error(w, "inference upstream unavailable", 503)
					return
				}
				exclude = address
			}
		}
		if r.Method == http.MethodPost {
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			default:
				http.Error(w, "inference busy", 429)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		}
		if *sharedModel != "" {
			shared.forward(w, r, proxy)
			return
		}
		proxy.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /v1/models", forward)
	mux.HandleFunc("POST /v1/chat/completions", forward)
	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}

	security, err := newSecurity(*modelStateDir, workerToken, reg)
	if err != nil {
		log.Fatal(err)
	}
	defer security.close()
	if *auto {
		manager, e := automaticTLS(*modelStateDir, *addr, *name, *lifetime)
		if e != nil {
			log.Fatal(e)
		}
		security.certs = manager
		server.TLSConfig.GetCertificate = manager.get
		go manager.run(ctx)
		log.Printf("automatic TLS for %s, CA SHA-256 %s", manager.origin, digest(string(manager.ca.Raw)))
	} else if *cert != "" {
		pair, e := tls.LoadX509KeyPair(*cert, *key)
		if e != nil {
			log.Fatal(e)
		}
		pair.Leaf, e = x509.ParseCertificate(pair.Certificate[0])
		if e != nil {
			log.Fatal(e)
		}
		security.certs = &certificateManager{current: &pair}
		server.TLSConfig.Certificates = []tls.Certificate{pair}
	}
	server.Handler = security.wrap(server.Handler)
	if *local {
		server.Handler = localUI(server.Handler, *addr, workerToken, apiToken)
	}
	if *demo != "" {
		host, _, e := net.SplitHostPort(*demo)
		if e != nil || !net.ParseIP(host).IsLoopback() || !*local || security.certs == nil {
			log.Fatal("demo requires TLS, -local-ui and loopback")
		}
		view := &http.Server{Addr: *demo, Handler: demoUI(server.Handler, *demo, workerToken, apiToken), ReadHeaderTimeout: 5 * time.Second}
		defer view.Close()
		go func() {
			if e := view.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
				log.Fatal(e)
			}
		}()
	}
	done := make(chan error, 1)
	go func() {
		if security.certs != nil {
			done <- server.ListenAndServeTLS("", "")
		} else {
			done <- server.ListenAndServe()
		}
	}()
	log.Printf("gateway listening on %s", *addr)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if server.Shutdown(shutdown) != nil {
			_ = server.Close()
		}
		<-done
	}
}
