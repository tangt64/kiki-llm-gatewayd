package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type certificateManager struct {
	mu                sync.Mutex
	dir, host, origin string
	ttl               time.Duration
	ca                *x509.Certificate
	signer            *ecdsa.PrivateKey
	current           *tls.Certificate
	failed            bool
}
type pair struct{ Cert, Key []byte }

func writePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tls-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func mint(now time.Time, lifetime time.Duration, host string, parent *x509.Certificate, signer *ecdsa.PrivateKey) (pair, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return pair{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return pair{}, err
	}
	t := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: host}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(lifetime), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature}
	if parent == nil {
		t.IsCA = true
		t.MaxPathLenZero = true
		t.KeyUsage |= x509.KeyUsageCertSign
		parent = t
		signer = k
	} else {
		t.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		if ip := net.ParseIP(host); ip != nil {
			t.IPAddresses = []net.IP{ip}
		} else {
			t.DNSNames = []string{host}
		}
		if t.NotAfter.After(parent.NotAfter) {
			return pair{}, errors.New("gateway CA replacement required")
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, parent, &k.PublicKey, signer)
	if err != nil {
		return pair{}, err
	}
	key, err := x509.MarshalECPrivateKey(k)
	return pair{der, key}, err
}
func parsePair(p pair) (*tls.Certificate, error) {
	c, err := x509.ParseCertificate(p.Cert)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParseECPrivateKey(p.Key)
	if err != nil {
		return nil, err
	}
	if !k.PublicKey.Equal(c.PublicKey) {
		return nil, errors.New("TLS key mismatch")
	}
	return &tls.Certificate{Certificate: [][]byte{p.Cert}, PrivateKey: k, Leaf: c}, nil
}
func loadPair(path string) (*tls.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p pair
	if err = json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return parsePair(p)
}
func storePair(path string, p pair) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writePrivate(path, data)
}
func automaticTLS(dir, addr, name string, ttl time.Duration) (*certificateManager, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if name != "" {
		host = name
	}
	if dir == "" || host == "" || port == "0" || net.ParseIP(host).IsUnspecified() || strings.ContainsAny(host, " /?#@%") || ttl < time.Minute || ttl > 365*24*time.Hour {
		return nil, errors.New("automatic TLS requires persistent state, a reachable hostname or IP, and a lifetime of 1m to 8760h")
	}
	dir = filepath.Join(dir, "tls")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	now := time.Now()
	root := filepath.Join(dir, "authority.json")
	ca, err := loadPair(root)
	if os.IsNotExist(err) {
		if _, e := os.Stat(filepath.Join(dir, "ca.pem")); !os.IsNotExist(e) {
			return nil, errors.New("missing authority.json, restore the original CA")
		}
		p, e := mint(now, 10*365*24*time.Hour, "KIKI Gateway CA", nil, nil)
		if e != nil {
			return nil, e
		}
		if e = storePair(root, p); e != nil {
			return nil, e
		}
		ca, err = parsePair(p)
	}
	if err != nil {
		return nil, err
	}
	if ca.Leaf.CheckSignatureFrom(ca.Leaf) != nil || now.Before(ca.Leaf.NotBefore) || !now.Before(ca.Leaf.NotAfter) {
		return nil, errors.New("invalid gateway CA")
	}
	if err = writePrivate(filepath.Join(dir, "ca.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Leaf.Raw})); err != nil {
		return nil, err
	}
	m := &certificateManager{dir: dir, host: host, origin: "https://" + net.JoinHostPort(host, port), ttl: ttl, ca: ca.Leaf, signer: ca.PrivateKey.(*ecdsa.PrivateKey)}
	m.current, err = loadPair(filepath.Join(dir, "server.json"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err = m.renew(now); err != nil {
		return nil, err
	}
	return m, nil
}
func (m *certificateManager) renew(now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current != nil {
		c := m.current.Leaf
		if c.CheckSignatureFrom(m.ca) == nil && c.VerifyHostname(m.host) == nil && !now.Before(c.NotBefore) && now.Before(c.NotAfter.Add(-m.ttl/3)) && c.NotAfter.Sub(now) <= m.ttl {
			return nil
		}
	}
	m.failed = true
	p, err := mint(now, m.ttl, m.host, m.ca, m.signer)
	if err != nil {
		return err
	}
	next, err := parsePair(p)
	if err != nil {
		return err
	}
	if err = next.Leaf.VerifyHostname(m.host); err != nil {
		return err
	}
	if err = storePair(filepath.Join(m.dir, "server.json"), p); err != nil {
		return err
	}
	m.current = next
	m.failed = false
	return nil
}
func (m *certificateManager) run(ctx context.Context) {
	ticker := time.NewTicker(min(time.Hour, m.ttl/20))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := m.renew(now); err != nil {
				log.Printf("TLS renewal failed: %v", err)
			}
		}
	}
}
func (m *certificateManager) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !time.Now().Before(m.current.Leaf.NotAfter) {
		return nil, fmt.Errorf("expired gateway certificate")
	}
	return m.current, nil
}
func (m *certificateManager) status() map[string]any {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.current.Leaf
	state := "valid"
	switch {
	case !time.Now().Before(c.NotAfter):
		state = "expired"
	case m.failed:
		state = "failed"
	case time.Now().Before(c.NotBefore):
		state = "invalid"
	case time.Until(c.NotAfter) < 7*24*time.Hour:
		state = "expiring"
	}
	info := map[string]any{"state": state, "auto": m.ca != nil, "expires": c.NotAfter, "fingerprint": digest(string(c.Raw))}
	if m.ca != nil {
		info["renew"] = c.NotAfter.Add(-m.ttl / 3)
		info["ca_expires"] = m.ca.NotAfter
		info["origin"] = m.origin
		info["ca_fingerprint"] = digest(string(m.ca.Raw))
	}
	return info
}
