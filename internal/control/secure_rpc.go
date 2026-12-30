package control

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"kiki-llm-gatewayd/internal/remote"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func NodeClient() (*http.Client, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13}
	if encoded := os.Getenv("KIKI_NODE_CA_DER"); encoded != "" {
		der, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil {
			return nil, e
		}
		root, e := x509.ParseCertificate(der)
		if e != nil || !root.IsCA || root.CheckSignatureFrom(root) != nil {
			return nil, fmt.Errorf("invalid invitation authority")
		}
		cfg.RootCAs = x509.NewCertPool()
		cfg.RootCAs.AddCert(root)
	} else if file := os.Getenv("KIKI_CA_FILE"); file != "" {
		pem, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("invalid KIKI_CA_FILE")
		}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, ResponseHeaderTimeout: 6 * time.Second}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func Bridge(ctx context.Context, a, b io.ReadWriteCloser) {
	defer a.Close()
	defer b.Close()
	done := make(chan struct{}, 2)
	pipe := func(dst, src io.ReadWriter) { io.Copy(dst, src); done <- struct{}{} }
	go pipe(a, b)
	go pipe(b, a)
	select {
	case <-ctx.Done():
	case <-done:
	}
}

// Keep one idle HTTP/1.1 Upgrade request per worker. The gateway cannot choose a local target.
func ReverseRPC(ctx context.Context, client *http.Client, origin, id, instance, secret, target string) {
	reverse(ctx, client, origin, id, instance, secret, target, nil)
}
func ReverseCoordinator(ctx context.Context, client *http.Client, origin, id, instance, secret string, node *remote.Node) {
	reverse(ctx, client, origin, id, instance, secret, "", node)
}
func reverse(ctx context.Context, client *http.Client, origin, id, instance, secret, target string, node *remote.Node) {
	for ctx.Err() == nil {
		if offer(ctx, client, origin, id, instance, secret, target, node) != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}
func offer(ctx context.Context, client *http.Client, origin, id, instance, secret, target string, node *remote.Node) error {
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(origin, "/")+"/internal/rpc", nil)
	if err != nil || req.URL.Scheme != "https" {
		return fmt.Errorf("HTTPS required")
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Worker", id)
	req.Header.Set("X-Instance", instance)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "kiki-rpc")
	stream := *client
	stream.Timeout = 0
	res, err := stream.Do(req)
	if err != nil {
		return err
	}
	c, ok := res.Body.(io.ReadWriteCloser)
	if res.StatusCode != 101 || !ok {
		res.Body.Close()
		return fmt.Errorf("RPC unavailable")
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	timer := time.AfterFunc(35*time.Second, func() { c.Close() })
	defer timer.Stop()
	var start [1]byte
	if _, err = io.ReadFull(c, start[:]); err != nil || start[0] != 1 {
		c.Close()
		return fmt.Errorf("idle tunnel closed")
	}
	if node != nil {
		if _, err = c.Write([]byte{1}); err != nil {
			c.Close()
			return err
		}
		timer.Stop()
		go node.Serve(ctx, c, instance)
		return nil
	}
	local, err := net.DialTimeout("tcp", target, 3*time.Second)
	if err != nil {
		c.Close()
		return err
	}
	if _, err = c.Write([]byte{1}); err != nil {
		local.Close()
		c.Close()
		return err
	}
	timer.Stop()
	go Bridge(ctx, c, local)
	return nil
}
