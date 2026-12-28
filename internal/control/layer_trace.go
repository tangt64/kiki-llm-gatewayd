package control

import (
	"log"
	"regexp"
	"strings"
)

// Keep only device assignments. Verbose llama logs may also contain prompts.
var layerAssignment = regexp.MustCompile(`layer\s+([0-9]+) assigned to device ([^ ,\r\n]+)`)

type layerTrace struct{ partial string }

func (t *layerTrace) Write(p []byte) (int, error) {
	lines := strings.Split(t.partial+string(p), "\n")
	t.partial = lines[len(lines)-1]
	if len(t.partial) > 4096 {
		t.partial = ""
	}
	for _, line := range lines[:len(lines)-1] {
		if match := layerAssignment.FindStringSubmatch(line); len(match) > 0 {
			log.Printf("layer %s device %s", match[1], match[2])
		}
	}
	return len(p), nil
}
