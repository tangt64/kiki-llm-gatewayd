package main

import (
	"context"
	"encoding/json"
	"fmt"
	"kiki-llm-gatewayd/internal/control"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type identity struct{ Gateway, Host, Credential, CA string }

func join(ctx context.Context, client *http.Client, gateway, host string) (string, error) {
	path := os.Getenv("KIKI_NODE_FILE")
	if path == "" {
		return "", fmt.Errorf("set KIKI_NODE_FILE outside the shared cache")
	}
	if b, e := os.ReadFile(path); e == nil {
		var saved identity
		if json.Unmarshal(b, &saved) != nil || saved.Gateway != gateway || saved.Host != host || saved.CA != os.Getenv("KIKI_NODE_CA_DER") || !strings.HasPrefix(saved.Credential, "node_") {
			return "", fmt.Errorf("node identity mismatch")
		}
		return saved.Credential, nil
	} else if !os.IsNotExist(e) {
		return "", e
	}
	key := os.Getenv("KIKI_JOIN_TOKEN")
	if !strings.HasPrefix(key, "join_") {
		return "", fmt.Errorf("missing KIKI_JOIN_TOKEN")
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	req, e := http.NewRequestWithContext(ctx, "POST", gateway+"/internal/enroll", strings.NewReader(host))
	if e != nil {
		return "", e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, e := client.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	var reply identity
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&reply) != nil || !strings.HasPrefix(reply.Credential, "node_") {
		return "", fmt.Errorf("node enrollment failed (%d)", res.StatusCode)
	}
	reply.Gateway = gateway
	reply.Host = host
	reply.CA = os.Getenv("KIKI_NODE_CA_DER")
	if e = json.NewEncoder(f).Encode(reply); e != nil {
		return "", e
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	ok = true
	return reply.Credential, nil
}

// A bundled invitation supplies the HTTPS origin and a private trust root.
// Never fall back to system trust if the bundle or stored identity is invalid.
func bootstrap(gateway, host *string) error {
	os.Unsetenv("KIKI_NODE_CA_DER")
	key := os.Getenv("KIKI_JOIN_TOKEN")
	path := os.Getenv("KIKI_NODE_FILE")
	bundled := strings.HasPrefix(key, control.InvitationPrefix)
	if !bundled && (key != "" || os.Getenv("KIKI_WORKER_TOKEN") != "" && path == "") {
		return nil
	}
	if path == "" {
		root, e := os.UserConfigDir()
		if e != nil {
			return e
		}
		dir := filepath.Join(root, "KIKI", "node")
		if bundled {
			if e = os.MkdirAll(dir, 0700); e != nil {
				return e
			}
		}
		path = filepath.Join(dir, "identity.json")
	}
	var origin, id, ca string
	if bundled {
		inv, ok := control.ReadInvitation(key)
		if !ok {
			return fmt.Errorf("invalid join invitation")
		}
		origin, id, ca = inv.Gateway, inv.Host, inv.CA
	} else {
		data, e := os.ReadFile(path)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		var saved identity
		if json.Unmarshal(data, &saved) != nil {
			return fmt.Errorf("invalid saved identity")
		}
		if saved.CA == "" {
			return nil
		}
		origin, id, ca = saved.Gateway, saved.Host, saved.CA
	}
	if *gateway != "http://127.0.0.1:8080" && strings.TrimSuffix(*gateway, "/") != origin {
		return fmt.Errorf("gateway differs from invitation or identity")
	}
	*gateway, *host = origin, id
	if e := os.Setenv("KIKI_NODE_FILE", path); e != nil {
		return e
	}
	return os.Setenv("KIKI_NODE_CA_DER", ca)
}
