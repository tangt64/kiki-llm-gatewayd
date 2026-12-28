package control

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestRPCChecksFailClosed(t *testing.T) {
	checks := []rpcCheck{{OK: true}, {OK: true}, {OK: true}}
	if !passed(checks) || passed(checks[:2]) {
		t.Fatal("three probes required")
	}
	for i := range checks {
		checks[i].OK = false
		if passed(checks) {
			t.Fatalf("ignored failure %d", i)
		}
		checks[i].OK = true
	}
}
func TestRolloutHistory(t *testing.T) {
	rr := runtimeRegistry{manager: NewRuntimeManager(t.TempDir(), "", "")}
	for i := 0; i < 51; i++ {
		if err := rr.saveRecord(rolloutRecord{Outcome: "blocked"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := rr.saveRecord(rolloutRecord{Outcome: "auto_rollback", From: "a", To: "b"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(rr.journalPath())
	if err != nil {
		t.Fatal(err)
	}
	var got []rolloutRecord
	if json.Unmarshal(raw, &got) != nil || len(got) != 50 || got[0].Outcome != "auto_rollback" {
		t.Fatal("missing durable history")
	}
}
func TestRolloutWaitsForWorker(t *testing.T) {
	r := NewRegistry(time.Minute)
	b := bundle{Version: "b", OS: "linux", Arch: "amd64", Backend: "cpu", SHA256: "new"}
	r.runtime = &runtimeRegistry{catalog: []bundle{b}, manager: &RuntimeManager{installed: installed{Current: b}}, epoch: "update"}
	st := &RuntimeStatus{Central: true, Digest: "new"}
	r.nodes = map[string]Node{"host": {OS: "linux", Arch: "amd64", Seen: time.Now(), Runtime: st, Managed: []ManagedWorker{{ID: "cpu"}}}}
	w := Worker{ID: "cpu", Seen: time.Now(), HostID: "host", RuntimeSHA: "old", RPC: "127.0.0.1:9001"}
	r.workers[w.ID] = w
	nodes := r.rolloutNodesLocked()
	if _, wait, e := r.synced(nodes); e != nil || wait != "cpu" {
		t.Fatal(wait, e)
	}
	w.RuntimeSHA = "new"
	r.workers[w.ID] = w
	if endpoints, wait, e := r.synced(nodes); e != nil || wait != "" || len(endpoints) != 1 {
		t.Fatal(wait, e)
	}
	st.Digest = "old"
	st.Ack = "update"
	st.Message = "hash mismatch"
	if _, _, e := r.synced(nodes); e == nil {
		t.Fatal("failed agent installation accepted")
	}
}
