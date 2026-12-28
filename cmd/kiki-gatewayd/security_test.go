package main

import (
	"crypto/tls"
	"encoding/json"
	"kiki-llm-gatewayd/internal/control"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNodeEnrollment(t *testing.T) {
	dir := t.TempDir()
	reg := control.NewRegistry(time.Minute)
	mux := http.NewServeMux()
	reg.RegisterNodes(mux, "admin", time.Now)
	s, err := newSecurity(dir, "admin", reg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.close() }()
	call := func(verb, path, key, data string, status int) string {
		r := httptest.NewRequest(verb, "https://localhost/internal/"+path, strings.NewReader(data))
		r.TLS.Version = tls.VersionTLS13
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		s.wrap(mux).ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s expected %d got %d", path, status, w.Code)
		}
		return w.Body.String()
	}
	issue := func(host string) map[string]string {
		var g map[string]string
		json.Unmarshal([]byte(call("POST", "enrollment", "admin", `{"host":"`+host+`","minutes":5}`, 201)), &g)
		return g
	}
	grant := issue("cpu1")
	token := grant["token"]
	call("GET", "enrollment", token, "", 401)
	call("POST", "enroll", token, "cpu2", 403)
	call("POST", "nodes/heartbeat", token, "{}", 403)
	r := httptest.NewRequest("POST", "http://localhost/internal/enroll", strings.NewReader("cpu1"))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.wrap(mux).ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("plaintext")
	}
	var reply map[string]string
	json.Unmarshal([]byte(call("POST", "enroll", token, "cpu1", 200)), &reply)
	key := reply["credential"]
	call("POST", "enroll", token, "cpu1", 403)
	call("GET", "nodes", key, "", 403)
	call("POST", "workers/heartbeat", key, `{"id":"cpu2-cpu"}`, 403)
	call("POST", "nodes/heartbeat", key, `{"host_id":"cpu2"}`, 403)
	call("POST", "nodes/heartbeat", key, `{"host_id":"cpu1","managed":[{"id":"cpu2-cpu","device":"CPU"}]}`, 403)
	for _, secret := range []string{token, key, digest(key)} {
		if strings.Contains(call("GET", "enrollment", "admin", "", 200), secret) {
			t.Fatal("secret exposed")
		}
	}
	reload := func() {
		s.close()
		s, err = newSecurity(dir, "admin", reg)
		if err != nil {
			t.Fatal(err)
		}
	}
	reload()
	data := `{"host_id":"cpu1","os":"linux","arch":"amd64","cpu":"test","logical_cpus":1,"ram_total_mib":128}`
	call("POST", "nodes/heartbeat", key, data, 204)
	call("DELETE", "enrollment", "admin", `{"id":"`+grant["id"]+`"}`, 204)
	reload()
	call("POST", "nodes/heartbeat", key, data, 403)
	dead := issue("dead")
	g := s.grants[dead["id"]]
	g.Expires = time.Now().Add(-time.Minute)
	s.grants[g.ID] = g
	call("POST", "enroll", dead["token"], "dead", 403)
	pending := issue("pending")
	call("DELETE", "enrollment", "admin", `{"id":"`+pending["id"]+`"}`, 204)
	call("POST", "enroll", pending["token"], "pending", 403)
}
