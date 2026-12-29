package main

import (
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestRelayRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rpc")
	dst, err := net.Listen("unix", path)
	if err != nil {
		t.Skip(err)
	}
	defer dst.Close()
	src, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	go bridge(src, "unix", path)
	go func() {
		c, e := dst.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		io.Copy(c, c)
	}()
	c, err := net.DialTimeout("tcp", src.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	for _, msg := range []string{"hello", "second request"} {
		if _, err = c.Write([]byte(msg)); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len(msg))
		if _, err = io.ReadFull(c, buf); err != nil || string(buf) != msg {
			t.Fatal(err, string(buf))
		}
	}
}
