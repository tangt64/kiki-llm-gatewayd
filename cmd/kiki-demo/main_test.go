package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsolation(t *testing.T) {
	guest := strings.Repeat("x", 32)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer private" || !strings.Contains(string(b), `"max_tokens":48`) || !strings.Contains(string(b), `"model":"tiny"`) {
			t.Error("invalid upstream")
		}
		io.WriteString(w, `{"secret":"private","choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer upstream.Close()
	h := viewer(upstream.URL, "tiny", "private", guest)
	check := func(path, body, token string, want int) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
	}
	check("/internal/workers", "", "", 404)
	check("/ask", "{}", "private", 401)
	check("/ask", `{"model":"other","prompt":"x"}`, guest, 400)
	check("/ask", strings.Repeat("x", 5000), guest, 400)
	for i := 0; i < 12; i++ {
		check("/ask", `{"prompt":"hello"}`, guest, 200)
	}
	check("/ask", `{"prompt":"hello"}`, guest, 429)
}
