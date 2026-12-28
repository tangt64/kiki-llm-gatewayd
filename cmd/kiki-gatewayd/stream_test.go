package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReplayAcrossChunks(t *testing.T) {
	w := httptest.NewRecorder()
	s := relay{w: w, from: 1, to: 2}
	s.sent.WriteString("가나다")
	err := s.read(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"가\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"나다라\"}}]}\n\ndata: [DONE]\n\n"))
	if err != nil || s.sent.String() != "가나다라" || strings.Contains(w.Body.String(), "나다") || strings.Count(w.Body.String(), "[DONE]") != 1 {
		t.Fatal(err, w.Body.String())
	}
}

func TestDivergedReplay(t *testing.T) {
	w := httptest.NewRecorder()
	s := relay{w: w, from: 1, to: 2}
	s.sent.WriteString("abc")
	err := s.read(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"abd\"}}]}\n\n"))
	if err != errDiverged || w.Body.Len() != 0 {
		t.Fatal(err, w.Body.String())
	}
}
