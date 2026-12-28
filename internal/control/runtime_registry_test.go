package control

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRuntimeSchedulingFence(t *testing.T) {
	r := NewRegistry(time.Minute)
	b := bundle{OS: "linux", Arch: "amd64", Version: "v1", Backend: "cuda", SHA256: "abc"}
	r.runtime = &runtimeRegistry{manager: &RuntimeManager{installed: installed{Current: b}}, catalog: []bundle{b}, epoch: "once"}
	status := &RuntimeStatus{CUDA: true, Central: true, Digest: "abc"}
	n := Node{HostID: "host", Instance: "new", Runtime: status, OS: "linux", Arch: "amd64", Seen: time.Now(), Managed: []ManagedWorker{{ID: "worker", Running: true}}}
	r.nodes = map[string]Node{"host": n}
	w := Worker{ID: "worker", HostID: "host", RuntimeSHA: "abc"}
	if !r.compatibleLocked(w) {
		t.Fatal("matching worker excluded")
	}
	w.RuntimeSHA = "old"
	if r.compatibleLocked(w) {
		t.Fatal("stale worker admitted")
	}
	w.RuntimeSHA = "abc"
	status.Digest = "old"
	if r.compatibleLocked(w) {
		t.Fatal("stale agent admitted")
	}
	task := r.runtimeTaskLocked(n)
	if task == nil || task.Instance != "new" || task.Package.SHA256 != "abc" || task.Package.URL != "" {
		t.Fatal(task)
	}
	status.Digest = "abc"
	status.Busy = true
	if r.compatibleLocked(w) {
		t.Fatal("busy agent admitted")
	}
	status.Busy = false
	r.runtime.changing = true
	if r.compatibleLocked(w) {
		t.Fatal("transition admitted")
	}
	r.runtime.changing = false
	status.CUDA = false
	if r.compatibleLocked(w) {
		t.Fatal("unsupported device admitted")
	}
}
func TestRuntimeRegistryConflict(t *testing.T) {
	r := NewRegistry(time.Minute)
	b := bundle{OS: runtime.GOOS, Arch: runtime.GOARCH, Version: "one", Backend: "cpu", SHA256: "a"}
	r.runtime = &runtimeRegistry{manager: &RuntimeManager{installed: installed{Current: b}}, catalog: []bundle{b}}
	mux := http.NewServeMux()
	r.RuntimeRoutes(mux, "secret")
	for _, tc := range []struct {
		token, current string
		want           int
	}{{"bad", "one", 401}, {"secret", "stale", 409}, {"secret", "one", 204}} {
		req := httptest.NewRequest("POST", "/internal/runtimes", strings.NewReader(`{"action":"retry","current":"`+tc.current+`"}`))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatal(rec.Code)
		}
	}
}
