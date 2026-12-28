package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNodeInventory(t *testing.T) {
	now := time.Now()
	mux := http.NewServeMux()
	NewRegistry(time.Minute).RegisterNodes(mux, "admin", func() time.Time { return now })
	request := func(body, token string, code int) []Node {
		t.Helper()
		method, path := "GET", "/internal/nodes"
		if body != "" {
			method, path = "POST", path+"/heartbeat"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("got %d want %d", w.Code, code)
		}
		var v []Node
		if code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
		}
		return v
	}
	body := `{"host_id":"HOST","cpu":"X","logical_cpus":4,"os":"linux","arch":"amd64","ram_total_mib":500,"ram_available_mib":30,"gpus":[]}`
	request("", "client", 401)
	request(body, "client", 401)
	request("{}", "admin", 400)
	request(strings.Replace(body, "500", "10", 1), "admin", 400)
	request(strings.Replace(body, "[]", `[{"name":"gpu","free_mib":2,"total_mib":1}]`, 1), "admin", 400)
	request(body, "admin", 204)
	now = now.Add(15 * time.Second)
	request(strings.Replace(body, "HOST", "host", 1), "admin", 204)
	now = now.Add(10 * time.Second)
	if v := request("", "admin", 200); len(v) != 1 || v[0].HostID != "host" {
		t.Fatal(v)
	}
	now = now.Add(10 * time.Second)
	if len(request("", "admin", 200)) != 0 {
		t.Fatal("expired node remained")
	}
	request(body, "admin", 204)
	if len(request("", "admin", 200)) != 1 {
		t.Fatal("rejoin failed")
	}
}
