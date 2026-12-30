// The gateway runs the small client as a supervised child. The coordinator
// owns llama-server for exactly the lifetime of the control socket.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/remote"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const root = "/run/kiki/"

type request struct {
	Dir  string
	Args []string
}

func bridge(l net.Listener, network, address string) {
	for {
		a, e := l.Accept()
		if e != nil {
			return
		}
		go func() {
			defer a.Close()
			b, e := net.DialTimeout(network, address, 2*time.Second)
			if e != nil {
				return
			}
			defer b.Close()
			go func() { io.Copy(b, a); b.Close() }()
			io.Copy(a, b)
		}()
	}
}
func arg(args []string, key string) int {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key {
			return i + 1
		}
	}
	return -1
}
func client(args []string) error {
	port, rpc := arg(args, "--port"), arg(args, "--rpc")
	if port < 0 || rpc < 0 {
		return fmt.Errorf("requires remote allocation")
	}
	c, e := net.Dial("unix", root+"control")
	if e != nil {
		return e
	}
	defer c.Close()
	dir, e := os.MkdirTemp(root, "job-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	for i, addr := range strings.Split(args[rpc], ",") {
		l, e := net.Listen("unix", dir+"/rpc"+strconv.Itoa(i))
		if e != nil {
			return e
		}
		defer l.Close()
		go bridge(l, "tcp", addr)
	}
	l, e := net.Listen("tcp", "127.0.0.1:"+args[port])
	if e != nil {
		return e
	}
	defer l.Close()
	go bridge(l, "unix", dir+"/http")
	if e = json.NewEncoder(c).Encode(request{dir, args}); e != nil {
		return e
	}
	_, e = io.Copy(os.Stderr, c)
	return e
}
func serve(c net.Conn) {
	defer c.Close()
	var req request
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if json.NewDecoder(io.LimitReader(c, 65536)).Decode(&req) != nil || filepath.Dir(req.Dir) != "/run/kiki" || !strings.HasPrefix(filepath.Base(req.Dir), "job-") {
		return
	}
	c.SetReadDeadline(time.Time{})
	args := req.Args
	p, r := arg(args, "--port"), arg(args, "--rpc")
	if p < 0 || r < 0 {
		return
	}
	defer os.RemoveAll(req.Dir)
	rpc := strings.Split(args[r], ",")
	for i := range rpc {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			return
		}
		defer l.Close()
		rpc[i] = l.Addr().String()
		go bridge(l, "unix", req.Dir+"/rpc"+strconv.Itoa(i))
	}
	args[r] = strings.Join(rpc, ",")
	l, e := net.Listen("unix", req.Dir+"/http")
	if e != nil {
		return
	}
	defer l.Close()
	go bridge(l, "tcp", "127.0.0.1:"+args[p])
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { c.Read(make([]byte, 1)); cancel() }()
	cmd := exec.CommandContext(ctx, "/opt/runtime/llama-server", args...)
	cmd.Stderr = c
	if e := cmd.Run(); e != nil {
		log.Printf("model stopped: %v", e)
	}
}
func main() {
	if addr := os.Getenv("KIKI_COORD_ADDR"); addr != "" {
		if e := remote.Client(addr, os.Getenv("KIKI_COORD_SECRET"), os.Getenv("KIKI_COORD_SHA"), os.Args[1:]); e != nil {
			log.Fatal(e)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "health" {
		// Local liveness only. No request credentials or response data are used.
		h := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
		res, e := h.Get("https://127.0.0.1:28443/health")
		if e != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		res.Body.Close()
		return
	}
	if len(os.Args) != 2 || os.Args[1] != "serve" {
		if e := client(os.Args[1:]); e != nil {
			log.Fatal(e)
		}
		return
	}
	os.Remove(root + "control")
	l, e := net.Listen("unix", root+"control")
	if e != nil {
		log.Fatal(e)
	}
	for {
		c, e := l.Accept()
		if e != nil {
			log.Fatal(e)
		}
		go serve(c)
	}
}
