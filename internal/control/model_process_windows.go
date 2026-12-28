//go:build windows

package control

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

// The job owns the managed llama-server. Closing the gateway process handle
// (including an abrupt gateway-only crash) terminates the child.
func startModelProcess(cmd *exec.Cmd) (func(), error) {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	create := kernel.NewProc("CreateJobObjectW")
	set := kernel.NewProc("SetInformationJobObject")
	assign := kernel.NewProc("AssignProcessToJobObject")
	job, _, err := create.Call(0, 0)
	if job == 0 {
		return nil, fmt.Errorf("create model job: %w", err)
	}
	closeJob := func() { _ = syscall.CloseHandle(syscall.Handle(job)) }
	type basicLimit struct {
		PerProcessUserTime, PerJobUserTime int64
		Flags                              uint32
		MinWorkingSet, MaxWorkingSet       uintptr
		ActiveProcessLimit                 uint32
		Affinity                           uintptr
		PriorityClass, SchedulingClass     uint32
	}
	type extendedLimit struct {
		Basic                                                                basicLimit
		IO                                                                   [6]uint64
		ProcessMemoryLimit, JobMemoryLimit, PeakProcessMemory, PeakJobMemory uintptr
	}
	var info extendedLimit
	info.Basic.Flags = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	ok, _, err := set.Call(job, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		closeJob()
		return nil, fmt.Errorf("configure model job: %w", err)
	}
	if err := cmd.Start(); err != nil {
		closeJob()
		return nil, err
	}
	process, err := syscall.OpenProcess(0x0100|0x0001, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		closeJob()
		return nil, fmt.Errorf("open model process: %w", err)
	}
	ok, _, err = assign.Call(job, uintptr(process))
	_ = syscall.CloseHandle(process)
	if ok == 0 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		closeJob()
		return nil, fmt.Errorf("attach model process to job: %w", err)
	}
	return closeJob, nil
}
