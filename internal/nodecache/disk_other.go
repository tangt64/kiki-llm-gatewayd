//go:build !windows && !linux && !darwin

package nodecache

import "errors"

func diskSpace(path string) (int64, int64, error) {
	return 0, 0, errors.New("disk statistics unavailable")
}
