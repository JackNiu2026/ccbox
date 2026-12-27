package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
)

func TestDesktopUpdateCatalogOnlyAcceptsMatchingWindowsDelta(t *testing.T) {
	const version = "1.4.0"
	base := catalog.DownloadBase(version)
	create := func(name string, size int64) catalog.Asset {
		return catalog.Asset{Name: name, URL: base + name, Size: size, State: "uploaded"}
	}
	full := create("CCBox-1.4.0-windows-amd64-setup.exe", 100000)
	patch := create("CCBox-1.4.0-windows-amd64-from-1.3.0.delta", 10000)
	patch.BaseDigest = "sha256:" + strings.Repeat("a", 64)
	patch.Digest = "sha256:" + strings.Repeat("b", 64)
	sums := strings.Repeat("c", 64) + "  " + full.Name + "\n" + strings.Repeat("b", 64) + "  " + patch.Name + "\n"
	checks := create("SHA256SUMS", int64(len(sums)))
	channel := newUpdateChannel(t.TempDir())
	channel.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		var data string
		switch r.URL.String() {
		case desktopCatalogURL:
			raw, _ := json.Marshal([]catalog.Release{{Tag: "v" + version, Assets: []catalog.Asset{full, patch, checks}}})
			data = string(raw)
		case full.URL, patch.URL:
			if r.Method != "HEAD" {
				t.Fatal("package must only be probed")
			}
			size := full.Size
			if r.URL.String() == patch.URL {
				size = patch.Size
			}
			return &http.Response{StatusCode: 200, Body: http.NoBody, ContentLength: size}, nil
		case checks.URL:
			data = sums
		default:
			t.Fatal("untrusted request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	release, err := channel.candidate(t.Context())
	if err != nil || release == nil || len(release.Assets) != 3 {
		t.Fatalf("missing delta %v", err)
	}
	if err := channel.verify(t.Context(), release); err != nil {
		t.Fatal(err)
	}
	full.Manual = true
	release, err = channel.candidate(t.Context())
	if err != nil || len(release.Assets) != 2 {
		t.Fatal("manual preview included a patch")
	}
}
