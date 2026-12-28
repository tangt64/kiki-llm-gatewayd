package chatstore

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPersistenceAndConcurrentRevision(t *testing.T) {
	root := filepath.Join(t.TempDir(), "chat")
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if duplicate, err := Open(root); err == nil {
		duplicate.Close()
		t.Fatal("second owner accepted")
	}
	session, err := store.Create("hello", "tiny", "tiny.gguf")
	if err != nil {
		t.Fatal(err)
	}
	turn := Turn{ID: "1234567890abcdef1234567890abcdef", Prompt: "question", Answer: "answer", State: "complete"}
	next, err := store.Append(session.ID, session.Revision, turn)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := store.Append(session.ID, session.Revision, turn)
	if err != nil || !reflect.DeepEqual(next, retry) {
		t.Fatalf("retry: %#v %v", retry, err)
	}
	if _, err := store.Rename(session.ID, session.Revision, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale rename: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	restored, err := store.Get(session.ID)
	if err != nil || !reflect.DeepEqual(restored, next) {
		t.Fatalf("restored: %#v %v", restored, err)
	}
	if _, err := store.Get("../file"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid ID: %v", err)
	}
	renamed, err := store.Rename(session.ID, next.Revision, "renamed")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(session.ID, next.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale delete: %v", err)
	}
	if err := store.Delete(session.ID, renamed.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(session.ID); !errors.Is(err, ErrMissing) {
		t.Fatalf("deleted: %v", err)
	}
}
