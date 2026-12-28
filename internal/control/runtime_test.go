package control

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRuntimeCatalog(t *testing.T) {
	b := bundle{runtime.GOOS, runtime.GOARCH, "cpu", "one", "https://example.org/one", strings.Repeat("a", 64)}
	v, c := b, b
	v.Backend = "vulkan"
	c.Backend = "cuda"
	for _, x := range []struct {
		gpu, vk bool
		want    bundle
	}{{true, true, c}, {false, true, v}, {false, false, b}} {
		got, e := choose([]bundle{b, v, c}, x.gpu, x.vk)
		if e != nil || got != x.want {
			t.Fatal(got, e)
		}
	}
	b.URL = "http://example.org/bad"
	if validBundle(b) {
		t.Fatal("accepted remote HTTP")
	}
}
func TestRuntimeDownloadIntegrity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "payload") }))
	defer srv.Close()
	d := t.TempDir()
	b := bundle{Version: "one", URL: srv.URL, SHA256: strings.Repeat("0", 64)}
	if _, e := fetch(context.Background(), d, b); e == nil {
		t.Fatal("accepted corrupt data")
	}
	if items, _ := os.ReadDir(d); len(items) > 0 {
		t.Fatal("kept corrupt data")
	}
	b.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("payload")))
	p, e := fetch(context.Background(), d, b)
	if e != nil {
		t.Fatal(e)
	}
	srv.Close()
	if _, e = fetch(context.Background(), d, b); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = fetch(context.Background(), d, b); e == nil {
		t.Fatal("trusted damaged cache")
	}
}
func TestRuntimeTraversal(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "test.zip")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	z.Create("../escape")
	z.Close()
	f.Close()
	if unpack(p, d) == nil {
		t.Fatal("accepted unsafe entry")
	}
}
