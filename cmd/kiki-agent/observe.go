package main

import (
	"context"
	"crypto/rand"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kiki-llm-gatewayd/internal/cudaagent"
	"kiki-llm-gatewayd/internal/gpumem"
)

func observeCUDA() {
	path := "/report/cuda.json"
	if len(os.Args) == 3 && os.Args[2] == "health" {
		if cudaagent.Read(path, time.Now()) == nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("usage: kiki-agent cuda-observe [health]")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	instance := rand.Text()
	online := false
	for {
		ids, err := probe(ctx, "/opt/kiki/cuda-probe")
		cards, _ := gpumem.Read(ctx)
		devices := cudaagent.Match(string(ids), cards)
		if err != nil || len(devices) == 0 {
			if ctx.Err() != nil {
				return
			}
			log.Print("CUDA driver and nvidia-smi inventory unavailable or inconsistent")
			online = false
		} else if err := cudaagent.Publish(path, cudaagent.Report{Instance: instance, At: time.Now().UTC(), Devices: devices}); err != nil {
			log.Printf("publish CUDA inventory: %v", err)
		} else if !online {
			log.Printf("CUDA inventory active, %d devices, observation only", len(devices))
			online = true
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
