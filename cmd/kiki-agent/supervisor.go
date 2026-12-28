package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"time"

	"kiki-llm-gatewayd/internal/control"
)

// The parent owns only the agent. Each generation owns its own workers.
func watchAgent(ctx context.Context, args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	delay := time.Second
	args = append(args, "-supervise=false")
	for ctx.Err() == nil {
		start := time.Now()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		release, err := control.StartOwned(cmd)
		if err != nil {
			return err
		}
		log.Printf("supervised agent pid=%d", cmd.Process.Pid)
		err = cmd.Wait()
		release()
		if err == nil || ctx.Err() != nil {
			return nil
		}
		if time.Since(start) > time.Minute {
			delay = time.Second
		}
		log.Printf("agent exited: %v, retry in %s", err, delay)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
	}
	return nil
}
