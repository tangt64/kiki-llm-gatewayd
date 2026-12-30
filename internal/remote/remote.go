// Package remote transports one supervised model over a node's reverse TLS stream.
package remote

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

// Stream 255 is outside the RPC device range. It only ever serves the
// gateway-selected file for this single model session.
const modelStream = 255

type Resolver func(context.Context, Spec, func() (io.ReadCloser, error)) (string, func(), error)
type Node struct {
	Resolve Resolver
	Local   func(string) string
}
type Spec struct {
	Prefetch, Recovery              bool
	Size                            int64
	Workers                         []string
	File, Digest, Alias, Key, Split string
	Context                         int
}

func (s Spec) Valid() bool {
	if _, e := hex.DecodeString(s.Digest); e != nil || s.Digest != strings.ToLower(s.Digest) {
		return false
	}
	if filepath.Base(s.File) != s.File || !strings.HasSuffix(s.File, ".gguf") || len(s.Digest) != 64 {
		return false
	}
	// Empty execution fields make older agents reject this operation.
	if s.Prefetch {
		return s.Size > 0 && s.Size <= 1<<50 && s.Key == "" && s.Alias == "" && s.Split == "" && s.Context == 0 && len(s.Workers) == 0 && !s.Recovery
	}
	if s.Key == "" || s.Context <= 0 || s.Context > 1<<22 {
		return false
	}
	parts := strings.Split(s.Split, ",")
	if len(parts) > 129 {
		return false
	}
	for _, v := range parts {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 || n > 4097 {
			return false
		}
	}
	return true
}
func pipe(a, b net.Conn) {
	defer a.Close()
	defer b.Close()
	done := make(chan bool, 2)
	go func() { io.Copy(a, b); done <- true }()
	go func() { io.Copy(b, a); done <- true }()
	<-done
}
func forward(l net.Listener, s *yamux.Session, id byte) {
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		go func() {
			d, e := s.Open()
			if e != nil {
				c.Close()
				return
			}
			if _, e = d.Write([]byte{id}); e != nil {
				c.Close()
				d.Close()
				return
			}
			pipe(c, d)
		}()
	}
}
func incoming(s *yamux.Session, targets []string, model string) {
	acceptStreams(s, targets, model, new(atomic.Bool))
}
func acceptStreams(s *yamux.Session, targets []string, model string, sent *atomic.Bool) {
	for {
		c, e := s.Accept()
		if e != nil {
			return
		}
		go func() {
			var id [1]byte
			if _, e := io.ReadFull(c, id[:]); e != nil {
				c.Close()
				return
			}
			if id[0] == modelStream && model != "" && sent.CompareAndSwap(false, true) {
				defer c.Close()
				f, err := os.Open(model)
				if err != nil {
					return
				}
				defer f.Close()
				io.Copy(c, f)
				return
			}
			if int(id[0]) >= len(targets) {
				c.Close()
				return
			}
			d, e := net.DialTimeout("tcp", targets[id[0]], 3*time.Second)
			if e != nil {
				c.Close()
				return
			}
			pipe(c, d)
		}()
	}
}
func Client(addr, secret, digest string, args []string) error {
	values := map[string]string{}
	for i, k := range args {
		if i+1 < len(args) && strings.HasPrefix(k, "--") {
			values[k] = args[i+1]
		}
	}
	ctx, _ := strconv.Atoi(values["--ctx-size"])
	st, err := os.Stat(values["--model"])
	if err != nil {
		return err
	}
	spec := Spec{Size: st.Size(), Workers: strings.Split(os.Getenv("KIKI_COORD_WORKERS"), ","), File: filepath.Base(values["--model"]), Digest: digest, Alias: values["--alias"], Key: values["--api-key"], Split: values["--tensor-split"], Context: ctx, Recovery: os.Getenv("KIKI_COORD_RECOVERY") == "1"}
	if !spec.Valid() {
		return errors.New("invalid coordinator specification")
	}
	c, e := net.DialTimeout("tcp", addr, 5*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	if _, e = io.WriteString(c, secret); e != nil {
		return e
	}
	session, e := yamux.Client(c, nil)
	if e != nil {
		return e
	}
	defer session.Close()
	ctrl, e := session.Open()
	if e != nil {
		return e
	}
	defer ctrl.Close()
	if e = json.NewEncoder(ctrl).Encode(spec); e != nil {
		return e
	}
	go incoming(session, strings.Split(values["--rpc"], ","), values["--model"])
	l, e := net.Listen("tcp", "127.0.0.1:"+values["--port"])
	if e != nil {
		return e
	}
	defer l.Close()
	go forward(l, session, 0)
	_, e = io.Copy(os.Stderr, ctrl)
	return e
}
func (node *Node) Serve(ctx context.Context, c io.ReadWriteCloser, secret string) {
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	var key [32]byte
	timer := time.AfterFunc(10*time.Second, func() { c.Close() })
	defer timer.Stop()
	if _, e := io.ReadFull(c, key[:]); e != nil || subtle.ConstantTimeCompare(key[:], []byte(secret)) != 1 {
		return
	}
	s, e := yamux.Server(c, nil)
	if e != nil {
		return
	}
	defer s.Close()
	ctrl, e := s.Accept()
	if e != nil {
		return
	}
	defer ctrl.Close()
	var spec Spec
	if json.NewDecoder(io.LimitReader(ctrl, 16384)).Decode(&spec) != nil || !spec.Valid() {
		return
	}
	timer.Stop()
	job, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { ctrl.Read(make([]byte, 1)); cancel() }()
	path, release, e := node.Resolve(job, spec, func() (io.ReadCloser, error) {
		stream, err := s.Open()
		if err != nil {
			return nil, err
		}
		if _, err = stream.Write([]byte{modelStream}); err != nil {
			stream.Close()
			return nil, err
		}
		return stream, nil
	})
	if e != nil {
		log.Printf("coordinator model: %v", e)
		return
	}
	defer release()
	if spec.Prefetch {
		// Do not close the session before the peer has consumed our receipt.
		if _, err := io.WriteString(ctrl, spec.Digest); err == nil {
			select {
			case <-job.Done():
			case <-time.After(5 * time.Second):
			}
		}
		return
	}
	var endpoints, devices []string
	local := 0
	for i := range strings.Split(spec.Split, ",") {
		devices = append(devices, "RPC"+strconv.Itoa(i))
		if i < len(spec.Workers) && node.Local != nil {
			if addr := node.Local(spec.Workers[i]); addr != "" {
				endpoints = append(endpoints, addr)
				local++
				continue
			}
		}
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			return
		}
		defer l.Close()
		go forward(l, s, byte(i))
		endpoints = append(endpoints, l.Addr().String())
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	addr := l.Addr().String()
	l.Close()
	go incoming(s, []string{addr}, "")
	cmd := exec.CommandContext(job, "/opt/runtime/llama-server", "--model", path, "--alias", spec.Alias, "--host", "127.0.0.1", "--port", port, "--ctx-size", strconv.Itoa(spec.Context), "--parallel", "1", "-ctk", "f16", "-ctv", "f16", "--offline", "--no-ui", "--reasoning", "off", "--api-key", spec.Key, "--rpc", strings.Join(endpoints, ","), "--device", strings.Join(devices, ","), "--split-mode", "layer", "--tensor-split", spec.Split, "--gpu-layers", "all", "--fit", "off")
	if spec.Recovery {
		cmd.Args = append(cmd.Args, "--no-warmup")
	}
	cmd.Env = []string{"PATH=/opt/runtime:/usr/bin:/bin", "LD_LIBRARY_PATH=" + os.Getenv("LD_LIBRARY_PATH"), "CUDA_VISIBLE_DEVICES=-1", "HOME=/tmp"}
	cmd.Stderr = ctrl
	log.Printf("coordinator started split=%s local_rpc=%d recovery=%t", spec.Split, local, spec.Recovery)
	if e := cmd.Run(); e != nil {
		log.Printf("coordinator exited: %v", e)
	}
}

// Prefetch uses a dedicated session without inference credentials or RPC routes.
// A successful response acknowledges verification, not a permanent cache lease.
func Prefetch(ctx context.Context, addr, secret, path, digest string, size int64) (bool, error) {
	spec := Spec{Prefetch: true, File: filepath.Base(path), Digest: digest, Size: size}
	if !spec.Valid() || len(secret) != 32 {
		return false, errors.New("invalid prefetch specification")
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	c, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if _, err = io.WriteString(c, secret); err != nil {
		return false, err
	}
	session, err := yamux.Client(c, nil)
	if err != nil {
		return false, err
	}
	defer session.Close()
	ctrl, err := session.Open()
	if err != nil {
		return false, err
	}
	defer ctrl.Close()
	if err = json.NewEncoder(ctrl).Encode(spec); err != nil {
		return false, err
	}
	var sent atomic.Bool
	go acceptStreams(session, nil, path, &sent)
	var ack [64]byte
	if _, err = io.ReadFull(ctrl, ack[:]); err != nil {
		return false, err
	}
	if string(ack[:]) != digest {
		return false, errors.New("invalid prefetch receipt")
	}
	return !sent.Load(), nil
}
