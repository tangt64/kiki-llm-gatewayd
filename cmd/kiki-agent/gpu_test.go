package main

import (
	"kiki-llm-gatewayd/internal/gpumem"
	"testing"
)

func TestGPUInventory(t *testing.T) {
	cards := gpumem.Parse([]byte("GPU-a, RTX, 8192, 512\nGPU-b, RTX, 8192, 0\nGPU-c, Bad, 99, N/A\n"))
	if len(cards) != 2 || cards[1].PhysicalID != "GPU-b" || cards[0].FreeMiB != 512 {
		t.Fatal(cards)
	}
	backend := []byte("  Vulkan0: NVIDIA RTX (8192 MiB, 512 MiB free)\n  Vulkan1: AMD Radeon (4096 MiB, 3000 MiB free)\n  RPC0: remote (500 MiB, 50 MiB free)\n")
	all := parseBackend(backend, cards, true)
	if len(all) != 3 || all[2].Name != "AMD Radeon" {
		t.Fatal(all)
	}
	if len(parseBackend(backend, nil, false)) != 2 {
		t.Fatal("fallback failed")
	}
}
