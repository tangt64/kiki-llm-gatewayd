package main

import "testing"

func TestWorkerPolicy(t *testing.T) {
	m := manager{host: "local", allow: "GPU-A,Vulkan1", exclude: "vulkan1"}
	m.add("CPU", "")
	m.add("Vulkan0", "GPU-A")
	m.add("CUDA0", "GPU-A")
	m.add("Vulkan1", "GPU-B")
	m.add("Vulkan2", "GPU-C")
	if len(m.children) != 4 || m.children[0].Locked || m.children[1].Locked || !m.children[2].Locked || !m.children[3].Locked {
		t.Fatal("policy or duplicate UUID")
	}
}
