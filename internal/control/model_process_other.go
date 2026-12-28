//go:build !windows && !linux

package control

import "os/exec"

func startModelProcess(cmd *exec.Cmd) (func(), error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {}, nil
}
