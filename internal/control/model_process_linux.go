//go:build linux

package control

import (
	"os/exec"
	"runtime"
	"syscall"
)

// Linux delivers Pdeathsig when the creating OS thread exits. Keep that
// thread alive for the lifetime of the managed process to avoid false exits.
func startModelProcess(cmd *exec.Cmd) (func(), error) {
	started := make(chan error, 1)
	release := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		err := cmd.Start()
		started <- err
		if err == nil {
			<-release
		}
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return func() { close(release) }, nil
}
