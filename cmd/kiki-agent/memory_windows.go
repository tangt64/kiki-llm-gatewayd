package main

import (
	"context"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var globalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func memory() (int64, int64, error) {
	var m struct {
		Length, Load                                                               uint32
		Total, Available, TotalPage, FreePage, TotalVirtual, FreeVirtual, Extended uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	ok, _, err := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if ok == 0 {
		return 0, 0, err
	}
	return int64(m.Total >> 20), int64(m.Available >> 20), nil
}
func cpuName(ctx context.Context) string {
	data, _ := probe(ctx, "reg.exe", "query", `HKLM\HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "/v", "ProcessorNameString")
	if _, v, ok := strings.Cut(string(data), "REG_SZ"); ok {
		return strings.TrimSpace(v)
	}
	return os.Getenv("PROCESSOR_IDENTIFIER")
}
