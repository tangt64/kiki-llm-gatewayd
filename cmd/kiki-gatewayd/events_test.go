package main

import (
	"kiki-llm-gatewayd/internal/control"
	"net/http/httptest"
	"testing"
)

func TestEventHistory(t *testing.T) {
	dir := t.TempDir()
	l, err := openEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := []control.Worker{{ID: "w", Instance: "one"}}
	l.sample(w, nil)
	l.sample(w, nil)
	l.sample(nil, nil)
	w[0].Instance = "two"
	l.sample(w, nil)
	w[0].Instance = "three"
	l.sample(w, nil)
	restored, err := openEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.events) != 5 || restored.events[1].State != "연결 끊김" || restored.events[4].State != "재연결" {
		t.Fatal(restored.events)
	}
	r := httptest.NewRequest("GET", "/internal/ui/events", nil)
	rec := httptest.NewRecorder()
	restored.handler("secret")(rec, r)
	if rec.Code != 401 {
		t.Fatal(rec.Code)
	}
}
