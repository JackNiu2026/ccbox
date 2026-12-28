package appupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
	"github.com/sylvinus/agent-vm/internal/appupdate/delta"
	"github.com/sylvinus/agent-vm/internal/host"
)

func TestWindowsDeltaTransfer(t *testing.T) {
	before := make([]byte, 900000)
	rng := rand.NewChaCha8([32]byte{94})
	_, _ = rng.Read(before)
	target := append(bytes.Clone(before), []byte("new signed footer")...)
	var buf bytes.Buffer
	if err := delta.Build(bytes.NewReader(before), bytes.NewReader(target), &buf); err != nil {
		t.Fatal(err)
	}
	digest := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	assetFor := func(name string, data []byte) asset {
		return asset{Name: name, Size: int64(len(data)), State: "uploaded", URL: catalog.DownloadBase("1.5.0") + name, Digest: "sha256:" + digest(data)}
	}
	for _, mode := range []string{"success", "resume", "recovered", "interrupted", "full-no-space", "full-resume", "reuse", "missing", "base-changed", "patch-changed", "corrupt-command", "disk-full", "cancel", "limited", "removed"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			job := filepath.Join(dir, "download-resume")
			if err := host.EnsurePrivateDir(job); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(job, "Cage-setup.exe")
			file := filepath.Join(dir, "delta-base.bin")
			data := bytes.Clone(buf.Bytes())
			if mode == "corrupt-command" {
				data[80] ^= 0x40
			}
			patch := assetFor("CCBox-1.5.0-windows-amd64-from-1.4.0.delta", data)
			patch.BaseDigest = "sha256:" + digest(before)
			c := candidate{Version: "1.5.0", Archive: assetFor("CCBox-1.5.0-windows-amd64-setup.exe", target), Delta: &patch}
			if mode == "full-no-space" {
				c.Delta = nil
			}
			if mode == "recovered" || mode == "interrupted" {
				staged := target
				if mode == "interrupted" {
					staged = target[:500]
				}
				if err := host.CreatePrivateFile(filepath.Join(job, "Cage-setup.rebuilding"), staged); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "patch-changed" {
				data[0] ^= 1
			}
			if mode != "missing" {
				base := bytes.Clone(before)
				if mode == "base-changed" {
					base[0] ^= 33
				}
				if err := host.CreatePrivateFile(file, base); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "resume" {
				if err := host.CreatePrivateFile(filepath.Join(job, "payload.delta."+digest(data)[:16]+".part"), data[:101]); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "full-resume" {
				if err := host.CreatePrivateFile(archive+"."+digest(target)[:16]+".part", target[:100]); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "reuse" {
				if err := host.CreatePrivateFile(archive, target); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "cancel" {
				cancel()
			}
			small, large := rangeSource{content: string(data)}, rangeSource{content: string(target)}
			patchCalls := 0
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() == patch.URL {
					patchCalls++
					if mode == "removed" || mode == "limited" {
						code := 404
						if mode == "limited" {
							code = 429
						}
						return &http.Response{StatusCode: code, Header: http.Header{}, Body: http.NoBody}, nil
					}
					return small.RoundTrip(r)
				}
				if r.URL.String() != c.Archive.URL {
					t.Fatal("non-catalog URL")
				}
				return large.RoundTrip(r)
			})}
			free := func(string) (uint64, bool) {
				if mode == "disk-full" || mode == "full-no-space" {
					return 1, true
				}
				return 4 << 30, true
			}
			err := downloadRelease(ctx, client, c, digest(target), archive, func(int64, int64) {}, func() {}, free)
			if mode == "full-no-space" || mode == "disk-full" || mode == "cancel" || mode == "limited" {
				if err == nil || len(large.requests) != 0 || mode == "disk-full" && (!errors.Is(err, errUpdateSpace) || patchCalls != 0) {
					t.Fatalf("unexpected fallthrough %v", err)
				}
				if _, e := os.Lstat(archive); !os.IsNotExist(e) {
					t.Fatal("unverified output published")
				}
				return
			}
			if err != nil || !verifiedArchive(ctx, archive, int64(len(target)), digest(target)) {
				t.Fatalf("unverified result %v", err)
			}
			switch mode {
			case "success", "resume", "interrupted":
				if len(large.requests) != 0 || patchCalls != 1 || mode == "resume" && small.requests[0] != "bytes=101-" {
					t.Fatal("patch not used or resumed")
				}
			case "reuse", "recovered":
				if len(large.requests) != 0 || patchCalls != 0 {
					t.Fatal("lost verified archive")
				}
			default:
				if len(large.requests) != 1 || mode == "full-resume" && (large.requests[0] != "bytes=100-" || patchCalls != 0) {
					t.Fatal("missing full fallback")
				}
			}
			if _, e := os.Stat(filepath.Join(job, "payload.delta")); !os.IsNotExist(e) {
				t.Fatal("patch retained")
			}
		})
	}
}
