// Command kiki runs the single-host beta with a private gateway and an agent.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"kiki-llm-gatewayd/internal/buildinfo"
	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/filelock"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println(buildinfo.Version)
		return
	}
	if len(os.Args) < 2 || os.Args[1] != "start" {
		fmt.Println("kiki start [-port 21880] [-data DIR] [-runtime-file ARCHIVE] [-cpu] | kiki version")
		return
	}
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	cfg, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	fs := flag.NewFlagSet("start", flag.ExitOnError)
	root := fs.String("data", filepath.Join(cfg, "KIKI", "beta"), "private data directory")
	source := fs.String("runtime-file", "", "offline official b9400 archive")
	port := fs.Int("port", 21880, "loopback Web UI port")
	cpu := fs.Bool("cpu", false, "exclude GPU workers")
	fs.Parse(os.Args[2:])
	if fs.NArg() != 0 || *port < 1024 || *port > 65177 || *root == "" {
		return fmt.Errorf("check arguments and port (1024-65177)")
	}
	data, e := filepath.Abs(*root)
	if e != nil {
		return e
	}
	bin, e := os.Executable()
	if e != nil {
		return e
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, name := range []string{"kiki-gatewayd", "kiki-agent", "kiki-worker"} {
		if _, e = os.Stat(filepath.Join(filepath.Dir(bin), name+suffix)); e != nil {
			return e
		}
	}
	if e = os.MkdirAll(filepath.Join(data, "models"), 0700); e != nil {
		return e
	}
	lock, e := os.OpenFile(filepath.Join(data, "local.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = filelock.Lock(lock); e != nil {
		return fmt.Errorf("data directory busy: %w", e)
	}
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	base := "http://" + addr
	for _, p := range []int{*port, *port + 1, *port + 100} {
		l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
		if err != nil {
			return fmt.Errorf("%w (choose another -port)", err)
		}
		l.Close()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dir, e := prepare(ctx, data, *source)
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	env := []string{}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		key = strings.ToUpper(key)
		if !strings.HasPrefix(key, "KIKI_") && key != "PATH" && key != "LD_LIBRARY_PATH" {
			env = append(env, item)
		}
	}
	admin := rand.Text()
	env = append(env, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "LD_LIBRARY_PATH="+dir, "KIKI_WORKER_TOKEN="+admin)
	for _, name := range []string{"llama-server", "rpc-server"} {
		c, stop := context.WithTimeout(ctx, 25*time.Second)
		cmd := exec.CommandContext(c, filepath.Join(dir, name+suffix), "--help")
		cmd.Env = env
		cmd.Dir = dir
		err := cmd.Run()
		stop()
		if err != nil {
			return fmt.Errorf("%s startup check failed: %w", name, err)
		}
	}
	exits := make(chan error, 2)
	launch := func(name string, args ...string) (func(), error) {
		cmd := exec.Command(filepath.Join(filepath.Dir(bin), name+suffix), args...)
		cmd.Dir = data
		cmd.Env = append([]string{}, env...)
		if name == "kiki-gatewayd" {
			cmd.Env = append(cmd.Env, "KIKI_API_TOKEN="+rand.Text())
		}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		release, err := control.StartOwned(cmd)
		if err != nil {
			return nil, err
		}
		done := make(chan struct{})
		go func() { err := cmd.Wait(); release(); close(done); exits <- fmt.Errorf("%s stopped: %v", name, err) }()
		return func() {
			if runtime.GOOS != "windows" {
				_ = cmd.Process.Signal(syscall.SIGTERM)
				select {
				case <-done:
					return
				case <-time.After(4 * time.Second):
				}
			}
			_ = cmd.Process.Kill()
			<-done
		}, nil
	}
	stopGW, e := launch("kiki-gatewayd", "-listen", addr, "-local-ui", "-upstream", "http://127.0.0.1:"+strconv.Itoa(*port+1), "-model-dir", "models", "-cache-dir", "downloads", "-llama-bin", filepath.Join(dir, "llama-server"+suffix))
	if e != nil {
		return e
	}
	defer stopGW()
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, v any) bool {
		req, _ := http.NewRequestWithContext(ctx, "GET", base+path, nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(v) == nil
	}
	wait := func(check func() bool) error {
		deadline := time.NewTimer(75 * time.Second)
		defer deadline.Stop()
		for !check() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case e := <-exits:
				return e
			case <-deadline.C:
				return fmt.Errorf("local startup timed out, check runtime dependencies and ports")
			case <-time.After(500 * time.Millisecond):
			}
		}
		return nil
	}
	if e = wait(func() bool { return get("/internal/ui/config", new(any)) }); e != nil {
		return e
	}
	gpu := "*"
	if *cpu {
		gpu = ""
	}
	stopAgent, e := launch("kiki-agent", "join", "-gateway", base, "-rpc-base", strconv.Itoa(*port+100), "-gpu-allow", gpu)
	if e != nil {
		return e
	}
	defer stopAgent()
	if e = wait(func() bool {
		var workers []control.Worker
		return get("/internal/workers", &workers) && len(workers) > 0
	}); e != nil {
		return e
	}
	fmt.Printf("KIKI %s ready   %s/#/workers\nModels: %s\nCtrl+C to stop\n", buildinfo.Version, base, filepath.Join(data, "models"))
	select {
	case <-ctx.Done():
		return nil
	case err := <-exits:
		return err
	}
}
