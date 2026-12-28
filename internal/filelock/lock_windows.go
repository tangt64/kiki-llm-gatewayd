//go:build windows

package filelock

import (
	"os"
	"syscall"
	"unsafe"
)

func Lock(f *os.File) error {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")
	var overlap syscall.Overlapped
	result, _, err := proc.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlap)))
	if result == 0 {
		return err
	}
	return nil
}
