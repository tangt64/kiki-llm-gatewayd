package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/nodecache"
	"kiki-llm-gatewayd/internal/remote"
	"sync/atomic"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "cuda-observe" {
		observeCUDA()
		return
	}
	host, _ := os.Hostname()
	var m manager
	syncRuntime := flag.Bool("runtime-sync", os.Getenv("KIKI_RUNTIME_SYNC") == "1", "trust configured gateway as runtime distributor")
	catalog := flag.String("runtime-catalog", os.Getenv("KIKI_RUNTIME_CATALOG"), "trusted local runtime catalog JSON")
	supervise := flag.Bool("supervise", true, "restart an unexpectedly terminated agent")
	flag.StringVar(&m.cache, "cache-dir", "kiki-node-cache", "dedicated node cache directory")
	flag.IntVar(&m.serve, "serve-base", 0, "first deployment port (default rpc-base + 129)")
	flag.Int64Var(&m.cacheLimit, "cache-mib", 20480, "shared cache MiB")
	flag.Int64Var(&m.reserve, "reserve-mib", 1024, "disk headroom MiB")
	flag.StringVar(&m.bin, "worker-bin", siblingWorker(), "worker executable")
	flag.StringVar(&m.allow, "gpu-allow", "*", "comma-separated backend names or UUIDs")
	flag.StringVar(&m.exclude, "gpu-exclude", "", "excluded GPUs, takes precedence")
	flag.StringVar(&m.bind, "rpc-host", "127.0.0.1", "specific private RPC bind address")
	flag.IntVar(&m.base, "rpc-base", 50052, "first RPC port")
	manage := flag.Bool("manage", true, "launch CPU and GPU workers")
	ram := flag.Int64("ram-limit-mib", 0, "shared CPU reservation ceiling, 0 uses available RAM")
	vram := flag.Int64("vram-limit-mib", 0, "per-GPU reservation ceiling, 0 uses available VRAM")
	gateway := flag.String("gateway", "http://127.0.0.1:8080", "KIKI gateway origin")
	id := flag.String("host-id", host, "same physical host ID as kiki-worker")
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "join" {
		args = args[1:]
	}
	flag.CommandLine.Parse(args)
	if e := bootstrap(gateway, id); e != nil {
		log.Fatal(e)
	}
	if m.base < 1 || m.base > 65407 || net.ParseIP(m.bind) == nil || net.ParseIP(m.bind).IsUnspecified() || *ram < 0 || *vram < 0 || len(*id) > 100 {
		log.Fatal("invalid node settings")
	}
	m.host, m.gateway = *id, *gateway
	defer m.close()
	if flag.NArg() != 0 {
		log.Fatal("usage: kiki-agent [join] -gateway URL [-host-id ID]")
	}
	u, err := url.Parse(*gateway)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		log.Fatal("invalid gateway origin")
	}
	token := os.Getenv("KIKI_WORKER_TOKEN")
	secure := os.Getenv("KIKI_JOIN_TOKEN") != "" || os.Getenv("KIKI_NODE_FILE") != ""
	if (!secure && token == "") || strings.TrimSpace(*id) == "" {
		log.Fatal("set KIKI_WORKER_TOKEN and a valid host ID")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if m.serve == 0 {
		m.serve = m.base + 129
	}
	if *manage && (m.serve < 1 || m.serve > 65407 || (m.serve <= m.base+128 && m.serve+128 >= m.base) || m.cache == "" || m.cacheLimit < 1 || m.cacheLimit > 1<<30 || m.reserve < 0 || m.reserve > 1<<30) {
		log.Fatal("invalid cache settings or overlapping RPC and serving ports")
	}
	if *supervise {
		if err := watchAgent(ctx, args); err != nil {
			log.Fatal(err)
		}
		return
	}
	client := &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if secure {
		if u.Scheme != "https" || !net.ParseIP(m.bind).IsLoopback() || *syncRuntime || os.Getenv("KIKI_DIRECT_ONLY") == "1" {
			log.Fatal("enrollment requires HTTPS, loopback RPC, no direct-only or runtime sync")
		}
		client, err = control.NodeClient()
		if err != nil {
			log.Fatal(err)
		}
		token, err = join(ctx, client, strings.TrimRight(*gateway, "/"), *id)
		if err != nil {
			log.Fatal(err)
		}
		os.Unsetenv("KIKI_JOIN_TOKEN")
		os.Unsetenv("KIKI_NODE_FILE")
		if err = os.Setenv("KIKI_WORKER_TOKEN", token); err != nil {
			log.Fatal(err)
		}
	}
	var local atomic.Value
	endpoint := strings.TrimRight(*gateway, "/") + "/internal/nodes/heartbeat"
	n := control.Node{HostID: *id, OS: runtime.GOOS, Arch: runtime.GOARCH, CPU: cpuName(ctx), Threads: runtime.NumCPU()}
	var rt *control.RuntimeManager
	if *manage {
		if err := os.MkdirAll(m.cache, 0700); err != nil {
			log.Fatal(err)
		}
		m.disk, err = nodecache.Open(m.cache, m.cacheLimit, m.reserve)
		if err != nil {
			log.Fatal(err)
		}
		defer m.disk.Close()
		m.disk.LockOwner()
		if os.Getenv("KIKI_COORDINATOR_OFFER") == "1" {
			if !secure || !*manage {
				log.Fatal("coordinator requires secure managed node")
			}
			nonce := make([]byte, 16)
			if _, err := rand.Read(nonce); err != nil {
				log.Fatal(err)
			}
			store := &replicas{root: m.cache, models: "/models", limit: m.cacheLimit, reserve: m.reserve}
			node := &remote.Node{Resolve: store.resolve, Local: func(id string) string {
				addrs, _ := local.Load().(map[string]string)
				return addrs[id]
			}}
			go control.ReverseCoordinator(ctx, client, *gateway, strings.ToLower(*id)+"-coordinator", fmt.Sprintf("%x", nonce), token, node)
		}

		if *catalog != "" || *syncRuntime {
			root, e := filepath.Abs(filepath.Join(m.cache, ".runtimes"))
			if e != nil {
				log.Fatal(e)
			}
			origin := ""
			if *syncRuntime {
				if *catalog != "" || u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
					log.Fatal("runtime sync needs HTTPS or loopback and no local catalog")
				}
				origin = strings.TrimRight(*gateway, "/")
			}
			rt = control.NewRuntimeManager(root, *catalog, origin)
			if e = rt.Join(ctx); e != nil {
				log.Fatal(e)
			}
			n.Runtime = &rt.Status
		}
		n.Instance = rand.Text()
		n.RAMLimit = *ram
		n.VRAMLimit = *vram
	}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	online := false
	for {
		n.Total, n.Free, err = memory()
		if err == nil {
			n.GPUs, n.Probe = gpus(ctx)
			if *manage {
				n.Disk = m.disk.Report()
				m.inventory(&n)
			}
			var slots []control.ManagedWorker
			slots, err = post(ctx, client, endpoint, token, n)
			if err == nil && *manage {
				if len(slots) > 0 && slots[0].CacheCommand != nil {
					task := slots[0].CacheCommand
					if task.Instance == n.Instance && task.Worker == "node:"+strings.ToLower(n.HostID) {
						m.disk.Apply(*task)
					}
				}
				if rt != nil && len(slots) > 0 {
					task := slots[0].RuntimeTask
					if task != nil && task.Instance != n.Instance {
						task = nil
					}
					if rt.Central() && task != nil && task.ID != rt.Status.Ack {
						m.close()
					}
					rt.Poll(ctx, task)
				}
				if rt == nil || rt.RetryReady() && (!rt.Central() || len(slots) > 0 && slots[0].RuntimeTask == nil) {
					m.apply(ctx, slots)
					addrs := make(map[string]string)
					for _, c := range m.children {
						if c.cmd != nil {
							addrs[c.ID] = c.rpc
						}
					}
					local.Store(addrs)
				}
			}
		}
		if err != nil {
			if secure && err == errRevoked {
				log.Print("node access revoked")
				return
			}
			log.Printf("inventory update: %v", err)
		} else if !online {
			log.Printf("registered %s (%d logical CPUs, %d GPUs)", n.HostID, n.Threads, len(n.GPUs))
		}
		online = err == nil
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

var errRevoked = fmt.Errorf("node credential rejected")

func post(ctx context.Context, client *http.Client, endpoint, token string, n control.Node) ([]control.ManagedWorker, error) {
	data, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		var slots []control.ManagedWorker
		err = json.NewDecoder(res.Body).Decode(&slots)
		return slots, err
	}
	if res.StatusCode == 403 {
		return nil, errRevoked
	}
	if res.StatusCode != http.StatusNoContent {
		return nil, fmt.Errorf("gateway returned %s", res.Status)
	}
	return nil, nil
}
