//go:build !windows && !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package filelock

import (
	"fmt"
	"os"
)

func Lock(f *os.File) error { return fmt.Errorf("directory locking unsupported") }
