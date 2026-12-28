package gguf

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

const mib = uint64(1024 * 1024)

type Estimate struct {
	Embedding       uint64  `json:"embedding"`
	Architecture    string  `json:"architecture"`
	Layers          int     `json:"layers"`
	LayerMiB        int64   `json:"layer_mib"`
	OutputMiB       int64   `json:"output_mib"`
	HostMiB         int64   `json:"host_mib"`
	KVBytesPerLayer uint64  `json:"kv_bytes_per_layer"`
	LayerWeightsMiB []int64 `json:"layer_weights_mib"`
}

type reader struct {
	f    *os.File
	size int64
}

func (r reader) u32() (v uint32, e error) { e = binary.Read(r.f, binary.LittleEndian, &v); return }
func (r reader) u64() (v uint64, e error) { e = binary.Read(r.f, binary.LittleEndian, &v); return }
func (r reader) skip(n uint64) error {
	pos, e := r.f.Seek(0, io.SeekCurrent)
	if e != nil || n > uint64(r.size-pos) {
		return io.ErrUnexpectedEOF
	}
	_, e = r.f.Seek(int64(n), io.SeekCurrent)
	return e
}
func (r reader) str() (string, error) {
	n, e := r.u64()
	if e != nil || n > 1<<20 {
		return "", fmt.Errorf("invalid GGUF string")
	}
	b := make([]byte, n)
	_, e = io.ReadFull(r.f, b)
	return string(b), e
}
func (r reader) value(t uint32, keep bool) (any, error) {
	widths := map[uint32]uint64{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}
	switch t {
	case 8:
		if keep {
			return r.str()
		}
		n, e := r.u64()
		if e != nil {
			return nil, e
		}
		return nil, r.skip(n)
	case 9:
		kind, e := r.u32()
		if e != nil {
			return nil, e
		}
		n, e := r.u64()
		if e != nil || n > 10_000_000 || kind == 9 {
			return nil, fmt.Errorf("invalid GGUF array")
		}
		if width, ok := widths[kind]; ok {
			return nil, r.skip(n * width)
		}
		for i := uint64(0); i < n; i++ {
			if _, e = r.value(kind, false); e != nil {
				return nil, e
			}
		}
		return nil, nil
	case 4:
		if keep {
			v, e := r.u32()
			return uint64(v), e
		}
	case 10:
		if keep {
			return r.u64()
		}
	}
	if width, ok := widths[t]; ok {
		return nil, r.skip(width)
	}
	return nil, fmt.Errorf("unsupported GGUF metadata type %d", t)
}

type tensor struct {
	name   string
	offset uint64
}

func ceilMiB(n uint64) int64 { return int64((n + mib - 1) / mib) }

// Read estimates dense transformer weights using aligned tensor extents and
// FP16 KV cache for one sequence. Unsupported architectures fail explicitly.
func Read(path string, context int) (Estimate, error) {
	var out Estimate
	if context < 1 || context > 131072 {
		return out, fmt.Errorf("invalid context size")
	}
	f, e := os.Open(path)
	if e != nil {
		return out, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return out, e
	}
	r := reader{f, info.Size()}
	magic := make([]byte, 4)
	if _, e = io.ReadFull(f, magic); e != nil || string(magic) != "GGUF" {
		return out, fmt.Errorf("invalid GGUF magic")
	}
	version, e := r.u32()
	if e != nil || version < 2 || version > 3 {
		return out, fmt.Errorf("unsupported GGUF version")
	}
	count, e := r.u64()
	if e != nil || count == 0 || count > 1_000_000 {
		return out, fmt.Errorf("invalid tensor count")
	}
	keys, e := r.u64()
	if e != nil || keys > 1_000_000 {
		return out, fmt.Errorf("invalid metadata count")
	}
	meta := map[string]any{}
	for i := uint64(0); i < keys; i++ {
		key, e := r.str()
		if e != nil {
			return out, e
		}
		t, e := r.u32()
		if e != nil {
			return out, e
		}
		keep := key == "general.architecture" || key == "general.alignment" || key == "split.count" || strings.HasSuffix(key, ".block_count") || strings.HasSuffix(key, ".embedding_length") || strings.Contains(key, ".attention.head_count") || strings.HasSuffix(key, ".attention.key_length") || strings.HasSuffix(key, ".attention.value_length")
		v, e := r.value(t, keep)
		if e != nil {
			return out, e
		}
		if keep {
			meta[key] = v
		}
	}
	arch, _ := meta["general.architecture"].(string)
	if _, exists := meta["split.count"]; exists {
		return out, fmt.Errorf("sharded GGUF not supported")
	}
	switch arch {
	case "llama", "qwen2", "qwen3":
	default:
		return out, fmt.Errorf("unsupported architecture %q", arch)
	}
	num := func(key string) uint64 { v, _ := meta[arch+"."+key].(uint64); return v }
	layers, emb, heads, kvHeads := num("block_count"), num("embedding_length"), num("attention.head_count"), num("attention.head_count_kv")
	if kvHeads == 0 {
		kvHeads = heads
	}
	if layers == 0 || layers > 4096 || emb == 0 || emb > 65536 || heads == 0 || heads > 1024 || kvHeads > heads || emb%heads != 0 {
		return out, fmt.Errorf("invalid transformer dimensions")
	}
	k, v := num("attention.key_length"), num("attention.value_length")
	if k == 0 {
		k = emb / heads
	}
	if v == 0 {
		v = emb / heads
	}
	if k > 65536 || v > 65536 {
		return out, fmt.Errorf("invalid KV dimensions")
	}
	kv := uint64(context) * kvHeads * (k + v) * 2
	tensors := make([]tensor, 0, count)
	for i := uint64(0); i < count; i++ {
		name, e := r.str()
		if e != nil {
			return out, e
		}
		dims, e := r.u32()
		if e != nil || dims < 1 || dims > 4 {
			return out, fmt.Errorf("invalid tensor dimensions")
		}
		for j := uint32(0); j < dims; j++ {
			n, e := r.u64()
			if e != nil || n == 0 {
				return out, fmt.Errorf("invalid tensor shape")
			}
		}
		if _, e = r.u32(); e != nil {
			return out, e
		}
		offset, e := r.u64()
		if e != nil {
			return out, e
		}
		tensors = append(tensors, tensor{name, offset})
	}
	alignment, _ := meta["general.alignment"].(uint64)
	if alignment == 0 {
		alignment = 32
	}
	if alignment > 1<<20 || alignment&(alignment-1) != 0 {
		return out, fmt.Errorf("invalid alignment")
	}
	pos, e := f.Seek(0, io.SeekCurrent)
	if e != nil {
		return out, e
	}
	dataStart := (uint64(pos) + alignment - 1) &^ (alignment - 1)
	if dataStart >= uint64(info.Size()) {
		return out, io.ErrUnexpectedEOF
	}
	dataSize := uint64(info.Size()) - dataStart
	sort.Slice(tensors, func(i, j int) bool { return tensors[i].offset < tensors[j].offset })
	weights := make([]uint64, layers)
	var output, host, embedding uint64
	for i, t := range tensors {
		end := dataSize
		if i+1 < len(tensors) {
			end = tensors[i+1].offset
		}
		if t.offset >= end || end > dataSize || t.offset%alignment != 0 {
			return out, fmt.Errorf("invalid tensor extent")
		}
		n := end - t.offset
		switch {
		case strings.HasPrefix(t.name, "blk."):
			p := strings.SplitN(t.name, ".", 3)
			if len(p) != 3 {
				return out, fmt.Errorf("invalid block name")
			}
			j, e := strconv.ParseUint(p[1], 10, 32)
			if e != nil || j >= layers {
				return out, fmt.Errorf("invalid block index")
			}
			weights[j] += n
		case strings.HasPrefix(t.name, "output."):
			output += n
		case t.name == "token_embd.weight":
			embedding = n
			host += n
		default:
			host += n
		}
	}
	if output == 0 {
		output = embedding
	}
	if output == 0 {
		return out, fmt.Errorf("missing output tensor")
	}
	out = Estimate{Embedding: emb, Architecture: arch, Layers: int(layers), OutputMiB: ceilMiB(output), HostMiB: ceilMiB(host), KVBytesPerLayer: kv}
	for _, n := range weights {
		if n == 0 {
			return Estimate{}, fmt.Errorf("missing block tensors")
		}
		out.LayerWeightsMiB = append(out.LayerWeightsMiB, ceilMiB(n))
		if total := ceilMiB(n + kv); total > out.LayerMiB {
			out.LayerMiB = total
		}
	}
	return out, nil
}
