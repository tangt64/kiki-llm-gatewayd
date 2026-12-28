package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"kiki-llm-gatewayd/internal/control"
)

var errDiverged = errors.New("replica output mismatch")

type relay struct {
	w                               http.ResponseWriter
	sent                            strings.Builder
	from, to                        int
	started, terminal, unsafeReplay bool
	id                              string
}

func (s *relay) send(format string, args ...any) error {
	if _, err := fmt.Fprintf(s.w, format, args...); err != nil {
		return err
	}
	return http.NewResponseController(s.w).Flush()
}
func (s *relay) route(phase string) error {
	return s.send(": kiki {\"phase\":%q,\"from\":%d,\"to\":%d}\n\n", phase, s.from, s.to)
}

// Compare text rather than SSE frame boundaries. A replacement may emit
// the same UTF-8 text in different token chunks.
func trimReplay(prefix, delta string) (string, string, error) {
	n := min(len(prefix), len(delta))
	if prefix[:n] != delta[:n] {
		return prefix, "", errDiverged
	}
	return prefix[n:], delta[n:], nil
}

func (s *relay) read(body io.Reader) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	prefix := s.sent.String()
	replay := s.from != 0
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(line[5:])
		if data == "[DONE]" {
			if prefix != "" {
				return errDiverged
			}
			s.terminal = true
			return s.send("data: [DONE]\n\n")
		}
		var event map[string]any
		if json.Unmarshal([]byte(data), &event) != nil {
			return errDiverged
		}
		if s.id == "" {
			s.id, _ = event["id"].(string)
		}
		if s.id != "" {
			event["id"] = s.id
		}
		if event["error"] != nil {
			return io.ErrUnexpectedEOF
		}
		choices, _ := event["choices"].([]any)
		if len(choices) > 0 {
			choice, _ := choices[0].(map[string]any)
			delta, _ := choice["delta"].(map[string]any)
			if choice["finish_reason"] != nil {
				s.terminal = true
			}
			if replay {
				text, _ := delta["content"].(string)
				var err error
				prefix, text, err = trimReplay(prefix, text)
				if err != nil {
					return err
				}
				if prefix != "" && s.terminal {
					return errDiverged
				}
				if text == "" && !s.terminal {
					continue
				}
				if err = s.route("resume"); err != nil {
					return err
				}
				replay = false
				if delta != nil {
					delete(delta, "role")
					delta["content"] = text
				}
			}
			if text, ok := delta["content"].(string); ok {
				s.sent.WriteString(text)
			}
			if delta["tool_calls"] != nil || delta["reasoning_content"] != nil || s.sent.Len() > 4<<20 {
				s.unsafeReplay = true
			}
		} else if replay {
			continue
		}
		encoded, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if err = s.send("data: %s\n\n", encoded); err != nil {
			return err
		}
	}
	if s.terminal && prefix == "" {
		return s.send("data: [DONE]\n\n")
	}
	return io.ErrUnexpectedEOF
}

func serveReplicaStream(w http.ResponseWriter, r *http.Request, f *control.ModelFleet, id, key string, body []byte) {
	var payload map[string]json.RawMessage
	if json.Unmarshal(body, &payload) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if seed := string(payload["seed"]); seed == "" || seed == "null" || seed == "-1" {
		var seedBytes [4]byte
		rand.Read(seedBytes[:])
		payload["seed"] = json.RawMessage(fmt.Sprint(binary.BigEndian.Uint32(seedBytes[:]) >> 1))
		body, _ = json.Marshal(payload)
	}
	body, hideUsage := usageRequest(body)
	s := relay{w: w}
	exclude := ""
	for attempt := 0; attempt < 2; attempt++ {
		var usage control.Usage
		address, run, release, status := f.DispatchMeasured(r.Context(), id, exclude, &usage, body)
		if status != 200 {
			if !s.started {
				http.Error(w, "replica unavailable", status)
				return
			}
			break
		}
		s.from, s.to = s.to, f.ReplicaNumber(id, address)
		err := func() (failure error) {
			accepted := false
			defer func() { release(accepted && failure == nil) }()
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			stop := context.AfterFunc(run, cancel)
			defer stop()
			if s.started {
				if err := s.route("switch"); err != nil {
					return err
				}
			}
			req, err := http.NewRequestWithContext(ctx, "POST", "http://"+address+"/v1/chat/completions", bytes.NewReader(body))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+key)
			res, err := inferenceTransport.RoundTrip(req)
			if err != nil {
				return err
			}
			if res.StatusCode == 200 {
				trackUsage(res, true, hideUsage, &usage)
			}
			defer res.Body.Close()
			if res.StatusCode >= 500 {
				return io.ErrUnexpectedEOF
			}
			if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
				if s.started {
					return errDiverged
				}
				w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
				w.WriteHeader(res.StatusCode)
				_, _ = io.Copy(w, res.Body)
				return nil
			}
			if !s.started {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-store")
				s.started = true
				if err = s.route("start"); err != nil {
					return err
				}
			}
			accepted = true
			return s.read(res.Body)
		}()
		if err == nil || r.Context().Err() != nil {
			return
		}
		if errors.Is(err, errDiverged) {
			s.send("data: {\"error\":{\"message\":\"기존 답변과 복제본 출력이 달라 이어쓰기를 중단했습니다.\"}}\n\n")
			return
		}
		if s.terminal || s.unsafeReplay {
			break
		}
		exclude = address
	}
	if !s.started {
		http.Error(w, "replica unavailable", 503)
		return
	}
	s.send("data: {\"error\":{\"message\":\"이어쓸 수 있는 복제본이 없습니다.\"}}\n\n")
}
