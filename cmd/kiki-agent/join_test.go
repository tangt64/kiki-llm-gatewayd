package main

import (
	"encoding/json"
	"kiki-llm-gatewayd/internal/control"
	"os"
	"path/filepath"
	"testing"
)

func TestBootstrapWithSavedIdentity(t *testing.T) {
	d := t.TempDir()
	for _, k := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(k, d)
	}
	for _, k := range []string{"KIKI_NODE_FILE", "KIKI_WORKER_TOKEN", "KIKI_JOIN_TOKEN", "KIKI_NODE_CA_DER"} {
		t.Setenv(k, "")
	}
	inv := control.Invitation{Host: "abc", Gateway: "https://gateway.example:8010", CA: "bad-ca", Nonce: "nonce"}
	t.Setenv("KIKI_JOIN_TOKEN", inv.Encode())
	test := func() {
		origin, host := "http://127.0.0.1:8080", "other"
		if err := bootstrap(&origin, &host); err != nil || origin != inv.Gateway || host != inv.Host {
			t.Fatal("bootstrap", err)
		}
		if _, err := control.NodeClient(); err == nil {
			t.Fatal("accepted invalid CA")
		}
	}
	test()
	path := os.Getenv("KIKI_NODE_FILE")
	if filepath.Base(path) != "identity.json" {
		t.Fatal(path)
	}
	data, _ := json.Marshal(identity{Host: inv.Host, Gateway: inv.Gateway, CA: inv.CA, Credential: "node_saved"})
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("KIKI_NODE_FILE", "")
	t.Setenv("KIKI_JOIN_TOKEN", "")
	test()
}
