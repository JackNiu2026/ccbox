package workbench

import (
	"context"
	"crypto/sha512"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/litemedia"
)

// Opt-in release check for plain host networking. Isolated to a disposable
// directory. No CCBox config, managed proxy, VM, login or trial is involved.
func TestLiteDirectDownloads(t *testing.T) {
	if os.Getenv("CCBOX_TEST_LITE_DIRECT") != "1" {
		t.Skip("opt-in large network check")
	}
	plan, err := liteImagePlan()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 9*time.Minute)
	defer cancel()
	cache := t.TempDir()
	tr := &http.Transport{ResponseHeaderTimeout: 15 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true}
	defer tr.CloseIdleConnections()
	logged := browserTransport(func(r *http.Request) (*http.Response, error) {
		response, err := tr.RoundTrip(r)
		if err != nil {
			t.Log(r.URL.Host, err)
		} else if strings.HasSuffix(r.URL.Path, ".qcow2") || response.StatusCode >= 300 {
			t.Log(r.URL.Host, response.Status, response.ContentLength)
		}
		return response, err
	})
	if err := downloadLiteImage(ctx, cache, plan, io.Discard, logged); err != nil {
		t.Error(err)
	} else {
		stat, err := os.Stat(plan.CachedPath(cache))
		if err != nil {
			t.Fatal(err)
		}
		t.Log("verified image bytes", stat.Size())
	}
	version, pin := cage.LiteMisePin(plan.Host.Arch)
	dir := filepath.Join(cache, litemedia.Directory)
	count := 0
	n := litemedia.Warm(ctx, dir, plan.Host.Arch, version, pin, logged, func(i, total int) {
		count = total
		if i%5 == 0 {
			t.Log("packages", i, total)
		}
	})
	t.Log("verified packages", n, "of", count)
	if n == 0 || n != count {
		t.Error("one or more package downloads failed")
	}
	for _, name := range []string{"mise.tgz", "chromium.deb", "git.deb", "fonts-noto-cjk.deb", "pulseaudio.deb"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestLiteDebianRedirectIsObjectScoped(t *testing.T) {
	plan, err := liteImagePlan()
	if err != nil {
		t.Fatal(err)
	}
	const image = "redirect test"
	plan.Digest = fmt.Sprintf("sha512:%x", sha512.Sum512([]byte(image)))
	exact := strings.Replace(plan.URL, "https://cloud.debian.org/", "https://gemmei.ftp.acc.umu.se/", 1)
	for _, target := range []string{exact, exact + ".other", strings.Replace(exact, "https://", "http://", 1), strings.Replace(exact, ".se/", ".se.example.org/", 1)} {
		hits := 0
		transport := browserTransport(func(r *http.Request) (*http.Response, error) {
			hits++
			if hits == 1 {
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{target}}, Body: http.NoBody, Request: r}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(image)), ContentLength: int64(len(image))}, nil
		})
		_, err := hostimage.Prepare(t.Context(), t.TempDir(), plan, io.Discard, transport)
		if target == exact && (err != nil || hits != 2) || target != exact && (err == nil || hits != 1) {
			t.Fatalf("%s requests=%d error=%v", target, hits, err)
		}
	}
}
