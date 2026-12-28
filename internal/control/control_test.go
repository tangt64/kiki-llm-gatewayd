package control

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestRegistryAndAuth(t *testing.T) {
	r := NewRegistry(time.Minute)
	r.Update(Worker{ID: "test", RPC: "127.0.0.1:50052"})
	if got := r.Active(); len(got) != 1 || got[0].Seen.IsZero() {
		t.Fatalf("unexpected registry: %+v", got)
	}
	r.workers["test"] = Worker{ID: "test", Seen: time.Now().Add(-2 * time.Minute)}
	if len(r.Active()) != 0 {
		t.Fatal("stale worker retained")
	}
	req := httptest.NewRequest("GET", "/", nil)
	if Authorized(req, "secret") {
		t.Fatal("accepted missing token")
	}
	req.Header.Set("Authorization", "Bearer secret")
	if !Authorized(req, "secret") || Authorized(req, "other") {
		t.Fatal("wrong authorization")
	}
}
