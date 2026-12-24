package litemedia

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/hostproxy"
	"github.com/ulikunitz/xz"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func hash(body string) string                                         { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }
func record(name, cpu, filename, data string) string {
	return fmt.Sprintf("Package: %s\nArchitecture: %s\nFilename: %s\nSHA256: %s\nSize: %d\n\n", name, cpu, filename, hash(data), len(data))
}
func TestLiteMirrorCache(t *testing.T) {
	dir := t.TempDir()
	var compressed bytes.Buffer
	w, err := xz.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	const file = "pool/main/c/chromium/chromium_1+deb13u1_amd64.deb"
	io.WriteString(w, record("chromium", "amd64", file, "test")+record("git", "arm64", "pool/main/g/git/git_1_arm64.deb", "no")+record("zsh", "all", "pool/main/z/../../zsh_1_all.deb", "no")+record("unrelated", "all", "pool/main/u/unrelated/unrelated_1_all.deb", "no"))
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	downloads := 0
	tr := transport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch {
		case strings.HasSuffix(r.URL.Path, "Packages.xz"):
			body = compressed.String()
		case r.URL.Host == "cdn.npmmirror.com" && strings.HasSuffix(r.URL.Path, "mise-linux-x64-1.2.3.tgz"):
			downloads++
			body = "mise"
		case r.URL.Path == "/debian-security/"+file:
			downloads++
			body = "test"
			if r.URL.Host == "mirrors.tuna.tsinghua.edu.cn" {
				body = "xxxx"
			}
		default:
			t.Fatalf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	run := func() {
		if n := Warm(t.Context(), dir, "amd64", "1.2.3", hash("mise"), tr, func(int, int) {}); n != 2 {
			t.Fatal(n)
		}
	}
	run()
	run()
	if downloads != 3 {
		t.Fatal("cached assets downloaded twice", downloads)
	}
	if err := os.WriteFile(filepath.Join(dir, "chromium.deb"), []byte("oops"), 0600); err != nil {
		t.Fatal(err)
	}
	run()
	if downloads != 5 {
		t.Fatal("corrupt prefetch not repaired")
	}
	os.WriteFile(filepath.Join(dir, "secret.deb"), []byte("not a package"), 0600)
	stream := Stream(dir)
	if stream == nil {
		t.Fatal("no cache")
	}
	defer stream.Close()
	reader := tar.NewReader(stream)
	for _, body := range []string{"mise", "test"} {
		header, err := reader.Next()
		if err != nil || header.Typeflag != tar.TypeReg {
			t.Fatal(err)
		}
		data, err := io.ReadAll(reader)
		if err != nil || string(data) != body {
			t.Fatalf("%s: %s %v", header.Name, data, err)
		}
	}
	if _, err := reader.Next(); err != io.EOF {
		t.Fatal("unexpected entry", err)
	}
}

func TestLiteCancelOrBlocked(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	dir := t.TempDir()
	tr := transport(func(r *http.Request) (*http.Response, error) { calls++; cancel(); return nil, ctx.Err() })
	if Warm(ctx, dir, "arm64", "1", hash("a"), tr, func(int, int) {}) != 0 || calls != 1 || Stream(dir) != nil {
		t.Fatal(calls)
	}
}

func TestLiteRealCatalog(t *testing.T) {
	if os.Getenv("CCBOX_TEST_LITE_CATALOG") != "1" {
		t.Skip("opt-in mirror check")
	}
	real := hostproxy.NewTransport()
	defer real.CloseIdleConnections()
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		proxy, _ := real.Proxy(r)
		resp, err := real.RoundTrip(r)
		if err != nil {
			t.Log(err)
		} else {
			t.Log(r.URL.Host, resp.Status, resp.ContentLength, "host proxy", proxy != nil)
		}
		return resp, err
	}), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, pair := range [][2]string{{"debian", "trixie"}, {"debian-security", "trixie-security"}} {
		items := catalog(t.Context(), c, "amd64", pair[0], pair[1])
		t.Log(pair[0], len(items))
		if len(items) == 0 {
			t.Error("no index results")
			continue
		}
		if a, ok := items["chromium"]; ok {
			t.Log(a.urls[0], a.size)
		}
		if pair[0] == "debian" {
			a, ok := items["websockify"]
			if !ok || a.size > 1<<20 {
				t.Fatal("no small desktop package for mirror verification")
			}
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			for _, url := range a.urls {
				if err = fetch(t.Context(), c, root, a, url); err == nil {
					break
				}
			}
			if err != nil || !matches(root, a) {
				t.Fatal("failed package verification", err)
			}
		}
	}
}
