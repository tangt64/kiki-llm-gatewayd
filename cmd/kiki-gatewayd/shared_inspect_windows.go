package main

import (
	"os"
	"os/exec"
	"syscall"
)

func hideProbeWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func sameStart(info os.FileInfo, started int64) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	delta := data.CreationTime.Nanoseconds()/1e6 - started
	return delta >= -5000 && delta <= 5000
}
