//go:build !windows && !linux

package main

import "fmt"

func systemRAM() (int64, int64, error) { return 0, 0, fmt.Errorf("native RAM query unavailable") }
