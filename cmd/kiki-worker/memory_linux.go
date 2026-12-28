//go:build linux

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func systemRAM() (int64, int64, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	values := map[string]int64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "MemTotal:" || fields[0] == "MemAvailable:") {
			n, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return 0, 0, err
			}
			values[fields[0]] = n / 1024
		}
	}
	total, ok := values["MemTotal:"]
	available, ok2 := values["MemAvailable:"]
	if !ok || !ok2 {
		return 0, 0, fmt.Errorf("system RAM unavailable")
	}
	return total, available, nil
}
