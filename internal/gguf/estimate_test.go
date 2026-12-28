package gguf

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	str := func(s string) { write(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	write(uint32(3))
	write(uint64(4))
	write(uint64(7))
	str("general.architecture")
	write(uint32(8))
	str("qwen3")
	for _, kv := range []struct {
		key   string
		value uint32
	}{
		{"qwen3.block_count", 2}, {"qwen3.embedding_length", 4096}, {"qwen3.attention.head_count", 32},
		{"qwen3.attention.head_count_kv", 8}, {"qwen3.attention.key_length", 128}, {"qwen3.attention.value_length", 128},
	} {
		str(kv.key)
		write(uint32(4))
		write(kv.value)
	}
	for i, name := range []string{"token_embd.weight", "blk.0.weight", "blk.1.weight", "output.weight"} {
		str(name)
		write(uint32(1))
		write(uint64(8))
		write(uint32(0))
		write(uint64(i * 32))
	}
	for b.Len()%32 != 0 {
		b.WriteByte(0)
	}
	b.Write(make([]byte, 128))
	p := filepath.Join(t.TempDir(), "test.gguf")
	if err := os.WriteFile(p, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEstimate(t *testing.T) {
	path := fixture(t)
	got, err := Read(path, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if got.Layers != 2 || got.KVBytesPerLayer != 16*mib || got.LayerMiB != 17 || got.OutputMiB != 1 || got.HostMiB != 1 {
		t.Fatalf("bad estimate %+v", got)
	}
	if _, err := Read(path, 0); err == nil {
		t.Fatal("invalid context accepted")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b[:len(b)-128], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path, 4096); err == nil {
		t.Fatal("truncated data accepted")
	}
}
