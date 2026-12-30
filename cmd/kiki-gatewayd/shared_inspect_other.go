//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func hideProbeWindow(*exec.Cmd)         {}
func sameStart(os.FileInfo, int64) bool { return false }
