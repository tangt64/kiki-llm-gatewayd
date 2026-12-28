//go:build !windows && !linux

package main

import (
	"context"
	"fmt"
	"runtime"
)

func cpuName(context.Context) string { return runtime.GOARCH }
func memory() (int64, int64, error) {
	return 0, 0, fmt.Errorf("memory inventory unsupported on %s", runtime.GOOS)
}
