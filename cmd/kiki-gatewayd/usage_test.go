package main

import (
	"io"
	"kiki-llm-gatewayd/internal/control"
	"net/http"
	"strings"
	"testing"
)

func TestUsageCapture(t *testing.T) {
	frame := `{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5}}`
	sse := "data: " + frame + "\n\ndata: [DONE]\n\n"
	for _, tc := range []struct {
		body                string
		stream, hide, valid bool
	}{{frame, false, false, true}, {sse, true, false, true}, {sse, true, true, true}, {"data: " + frame + "\n", true, false, false}} {
		var usage control.Usage
		res := &http.Response{Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}
		trackUsage(res, tc.stream, tc.hide, &usage)
		buf, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || tc.valid != (usage.Input == 12 && usage.Output == 5) {
			t.Fatal(err, usage)
		}
		if tc.hide && strings.Contains(string(buf), "usage") || !tc.hide && string(buf) != tc.body {
			t.Fatal(string(buf))
		}
	}
}
