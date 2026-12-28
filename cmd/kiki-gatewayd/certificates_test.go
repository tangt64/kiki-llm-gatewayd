package main

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutomaticTLS(t *testing.T) {
	dir := t.TempDir()
	open := func() *certificateManager {
		m, e := automaticTLS(dir, "0.0.0.0:8443", "gateway.example", 90*24*time.Hour)
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	m := open()
	initial, _ := m.get(nil)
	if n := open(); !n.ca.Equal(m.ca) || !initial.Leaf.Equal(n.current.Leaf) {
		t.Fatal("unexpected certificate change on restart")
	}
	due := initial.Leaf.NotAfter.Add(-m.ttl / 3)
	if e := m.renew(due.Add(-time.Second)); e != nil || m.current != initial {
		t.Fatal("renewed early")
	}
	if e := m.renew(due); e != nil || m.current == initial {
		t.Fatal("did not renew", e)
	}
	pool := x509.NewCertPool()
	pool.AddCert(m.ca)
	if _, e := m.current.Leaf.Verify(x509.VerifyOptions{DNSName: "gateway.example", CurrentTime: due, Roots: pool}); e != nil {
		t.Fatal(e)
	}
	if _, e := m.current.Leaf.Verify(x509.VerifyOptions{DNSName: "wrong.example", CurrentTime: due, Roots: pool}); e == nil {
		t.Fatal("wrong hostname accepted")
	}
	if e := os.Remove(filepath.Join(dir, "tls", "authority.json")); e != nil {
		t.Fatal(e)
	}
	if _, e := automaticTLS(dir, "127.0.0.1:8443", "", time.Hour); e == nil {
		t.Fatal("silently replaced missing CA")
	}
}
func TestAutoTLSRejectsWildcard(t *testing.T) {
	if _, err := automaticTLS(t.TempDir(), "0.0.0.0:8443", "", time.Hour); err == nil {
		t.Fatal("wildcard origin")
	}
}
