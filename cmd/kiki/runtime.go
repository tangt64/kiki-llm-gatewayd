package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type asset struct{ name, digest string }

var pinned = map[string]asset{
	"windows": {"llama-b9400-bin-win-vulkan-x64.zip", "c526bbecba85916f21b31e0dd6d7e98d4f0d4823b8fad8bc3b348a5aee8afb77"},
	"linux":   {"llama-b9400-bin-ubuntu-x64.tar.gz", "48a6e10175d3152ee76dc8c7a9c591a72700addc8b833c118621227909541a89"},
}

func verify(f *os.File, want string) error {
	h := sha256.New()
	if _, e := io.Copy(h, io.LimitReader(f, 128<<20)); e != nil {
		return e
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != want {
		return fmt.Errorf("runtime SHA-256 mismatch: %s", f.Name())
	}
	_, e := f.Seek(0, 0)
	return e
}
func download(ctx context.Context, dst string, a asset) error {
	req, e := http.NewRequestWithContext(ctx, "GET", "https://github.com/ggml-org/llama.cpp/releases/download/b9400/"+a.name, nil)
	if e != nil {
		return e
	}
	client := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("runtime download: %s", resp.Status)
	}
	f, e := os.CreateTemp(filepath.Dir(dst), "download-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = io.Copy(f, io.LimitReader(resp.Body, 128<<20))
	if e == nil {
		_, e = f.Seek(0, 0)
	}
	if e == nil {
		e = verify(f, a.digest)
	}
	cerr := f.Close()
	if e != nil {
		return e
	}
	if cerr != nil {
		return cerr
	}
	return os.Rename(f.Name(), dst)
}
func flat(s string) bool { return filepath.IsLocal(s) && s != "." && !strings.ContainsAny(s, "/\\:") }
func writeRuntime(dir, name string, r io.Reader) error {
	if !flat(name) {
		return fmt.Errorf("unsafe runtime path %q", name)
	}
	f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	_, e = io.Copy(f, r)
	cerr := f.Close()
	if e != nil {
		return e
	}
	return cerr
}
func unpack(f *os.File, dir string) error {
	if runtime.GOOS == "windows" {
		stat, e := f.Stat()
		if e != nil {
			return e
		}
		z, e := zip.NewReader(f, stat.Size())
		if e != nil {
			return e
		}
		for _, item := range z.File {
			if !item.Mode().IsRegular() || (!strings.HasSuffix(item.Name, ".dll") && item.Name != "llama-server.exe" && item.Name != "rpc-server.exe") {
				continue
			}
			src, e := item.Open()
			if e != nil {
				return e
			}
			e = writeRuntime(dir, item.Name, src)
			src.Close()
			if e != nil {
				return e
			}
		}
		return nil
	}
	gz, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer gz.Close()
	t := tar.NewReader(gz)
	for {
		h, e := t.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name, ok := strings.CutPrefix(h.Name, "llama-b9400/")
		if !ok || !flat(name) || (!strings.Contains(name, ".so") && name != "llama-server" && name != "rpc-server") {
			continue
		}
		switch h.Typeflag {
		case tar.TypeReg:
			e = writeRuntime(dir, name, t)
		case tar.TypeSymlink:
			if !flat(h.Linkname) {
				return fmt.Errorf("unsafe library link")
			}
			e = os.Symlink(h.Linkname, filepath.Join(dir, name))
		}
		if e != nil {
			return e
		}
	}
}
func prepare(ctx context.Context, data, source string) (string, error) {
	a, ok := pinned[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" {
		return "", fmt.Errorf("beta supports Windows/Linux amd64")
	}
	if source == "" {
		source = filepath.Join(data, a.name)
		if _, e := os.Stat(source); os.IsNotExist(e) {
			fmt.Println("Downloading llama.cpp b9400 from GitHub...")
			if e = download(ctx, source, a); e != nil {
				return "", fmt.Errorf("%w (offline option: -runtime-file %s)", e, a.name)
			}
		}
	}
	f, e := os.Open(source)
	if e != nil {
		return "", e
	}
	defer f.Close()
	if e = verify(f, a.digest); e != nil {
		return "", e
	}
	dir, e := os.MkdirTemp(data, "runtime-")
	if e != nil {
		return "", e
	}
	if e = unpack(f, dir); e != nil {
		os.RemoveAll(dir)
		return "", e
	}
	return dir, nil
}
