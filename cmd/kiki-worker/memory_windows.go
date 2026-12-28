//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func systemRAM() (int64, int64, error) {
	type status struct {
		Length, Load                                                               uint32
		Total, Available, Page, AvailablePage, Virtual, AvailableVirtual, Extended uint64
	}
	var s status
	s.Length = uint32(unsafe.Sizeof(s))
	call := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	ok, _, err := call.Call(uintptr(unsafe.Pointer(&s)))
	if ok == 0 {
		return 0, 0, fmt.Errorf("system RAM: %w", err)
	}
	return int64(s.Total >> 20), int64(s.Available >> 20), nil
}
