package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"kiki-llm-gatewayd/internal/control"
	"net/http"
)

// Ask for a terminal usage frame without exposing extra events to clients.
func usageRequest(body []byte) ([]byte, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || string(obj["stream"]) != "true" {
		return body, false
	}
	options := map[string]json.RawMessage{}
	if raw := obj["stream_options"]; len(raw) > 0 && string(raw) != "null" {
		if json.Unmarshal(raw, &options) != nil || options == nil {
			return body, false
		}
	}
	if string(options["include_usage"]) == "true" {
		return body, false
	}
	options["include_usage"] = json.RawMessage("true")
	obj["stream_options"], _ = json.Marshal(options)
	out, _ := json.Marshal(obj)
	return out, true
}

type countedBody struct {
	io.ReadCloser
	reader               *bufio.Reader
	pending              []byte
	target               *control.Usage
	hide, done, oversize bool
	data                 bytes.Buffer
}

func trackUsage(res *http.Response, stream, hide bool, u *control.Usage) {
	b := &countedBody{ReadCloser: res.Body, hide: hide, target: u}
	if stream {
		b.reader = bufio.NewReaderSize(res.Body, 64<<10)
		if hide {
			res.Header.Del("Content-Length")
			res.ContentLength = -1
		}
	}
	res.Body = b
}
func (b *countedBody) Read(p []byte) (int, error) {
	if b.reader == nil {
		n, err := b.ReadCloser.Read(p)
		if b.data.Len()+n > 8<<20 {
			b.oversize = true
		}
		if !b.oversize {
			b.data.Write(p[:n])
		}
		if err == io.EOF && !b.oversize {
			var obj struct{ Usage control.Usage }
			if json.Unmarshal(b.data.Bytes(), &obj) == nil {
				*b.target = obj.Usage
			}
		}
		return n, err
	}
	for len(b.pending) == 0 {
		line, err := b.reader.ReadSlice('\n')
		if len(line) == 0 {
			return 0, err
		}
		if err == bufio.ErrBufferFull || b.oversize {
			b.oversize = err == bufio.ErrBufferFull
			b.pending = line
			break
		}
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			data = bytes.TrimSpace(data)
			if bytes.Equal(data, []byte("[DONE]")) {
				b.done = true
			}
			if bytes.Contains(data, []byte(`"usage"`)) {
				var frame struct {
					Usage   *control.Usage
					Choices []json.RawMessage
				}
				if json.Unmarshal(data, &frame) == nil && frame.Usage != nil {
					*b.target = *frame.Usage
					if b.hide && len(frame.Choices) == 0 {
						continue
					}
				}
			}
		}
		b.pending = line
	}
	n := copy(p, b.pending)
	b.pending = b.pending[n:]
	return n, nil
}
func (b *countedBody) Close() error {
	if b.reader != nil && !b.done {
		*b.target = control.Usage{}
	}
	return b.ReadCloser.Close()
}
