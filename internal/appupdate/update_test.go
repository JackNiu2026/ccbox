package appupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
	"github.com/sylvinus/agent-vm/internal/host"
)

func fixtureRelease(v string, pre bool) release {
	return release{Tag: "v" + v, Prerelease: pre, Assets: []asset{{Name: "CCBox-" + v + "-macos-arm64.dmg", URL: catalog.DownloadBase(v) + "CCBox-" + v + "-macos-arm64.dmg", Size: 3, Digest: "sha256:" + strings.Repeat("a", 64), State: "uploaded"}}}
}
func TestReleaseSelectionPreservesChannelsAndNumericPrereleases(t *testing.T) {
	rs := []release{fixtureRelease("0.2.0-alpha.9", true), fixtureRelease("0.2.0-alpha.10", true), fixtureRelease("0.1.0", false)}
	c, err := catalog.Select(rs, "0.2.0-alpha.1", "darwin", "arm64")
	if err != nil || c == nil || c.Version != "0.2.0-alpha.10" {
		t.Fatalf("selected %#v: %v", c, err)
	}
	rs = append(rs, fixtureRelease("0.2.0", false), fixtureRelease("0.3.0-alpha.1", true))
	c, err = catalog.Select(rs, "0.1.0", "darwin", "arm64")
	if err != nil || c == nil || c.Version != "0.2.0" {
		t.Fatalf("stable channel %#v: %v", c, err)
	}
	if c, err = catalog.Select(rs, "0.3.0", "darwin", "arm64"); err != nil || c != nil {
		t.Fatalf("downgrade: %#v %v", c, err)
	}
}
func TestRejectReleaseAssetOutsideRepositoryOrOversize(t *testing.T) {
	for _, mutate := range []func(*release){
		func(r *release) { r.Assets[0].URL = "https://evil.example/Cage.dmg" },
		func(r *release) { r.Assets[0].URL = "https://github.com/Other/App/releases/download/v0.2.0/Cage.dmg" },
		func(r *release) { r.Assets[0].Size = maxArchive + 1 },
		func(r *release) { r.Tag = "v../../malicious" },
		func(r *release) { r.Draft = true },
		func(r *release) { r.Assets[0].Digest = "" },
	} {
		r := fixtureRelease("0.2.0", false)
		mutate(&r)
		if c, err := catalog.Select([]release{r}, "0.1.0", "darwin", "arm64"); err != nil || c != nil {
			t.Fatalf("accepted %#v: %v", c, err)
		}
	}
}
func TestRedirectPolicyRejectsCredentialsAndHostLookalikes(t *testing.T) {
	for _, raw := range []string{"http://ccbox.org/downloads/updates.json", "https://ccbox.org.evil.example/downloads/updates.json", "https://ccbox.org@evil.example/downloads/updates.json", "https://ccbox.org:8443/downloads/updates.json", "https://evil.githubusercontent.com/a", "https://release-assets.githubusercontent.com.evil.example/a", "file:///tmp/Cage.app"} {
		u, _ := url.Parse(raw)
		if allowedURL(u, true) {
			t.Fatal("accepted", raw)
		}
	}
	u, _ := url.Parse("https://release-assets.githubusercontent.com/github-production-release-asset/a?signature=private")
	if allowedURL(u, true) || allowedURL(u, false) {
		t.Fatal("third-party CDN must be rejected as both a download and a redirect")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func responseClient(body string, status int) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1, Request: r}, nil
	})}
}
func TestDownloadVerifiesSizeDigestAndPrivateFile(t *testing.T) {
	content := "Cage archive"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	a := fixtureRelease("0.2.0", false).Assets[0]
	a.Size = int64(len(content))
	downloadBackoff = 0
	for _, tc := range []struct {
		name, body, hash string
		ok               bool
	}{{"valid", content, digest, true}, {"hash", content, strings.Repeat("a", 64), false}, {"oversize", content + "x", digest, false}, {"short", content[:3], digest, false}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Cage.dmg")
			var received int64
			err := download(context.Background(), responseClient(tc.body, 200), a, tc.hash, path, func(n int64) { received = n }, func() {})
			if tc.ok {
				b, e := os.ReadFile(path)
				if err != nil || e != nil || string(b) != content || received != a.Size {
					t.Fatalf("download %q %v %v %d", b, err, e, received)
				}
				if host.CheckPrivateFile(path) != nil {
					t.Fatal("public file")
				}
			} else {
				if err == nil {
					t.Fatal("invalid download passed")
				}
				if _, e := os.Stat(path); !os.IsNotExist(e) {
					t.Fatal("invalid archive retained")
				}
			}
		})
	}
}
func TestSupplementalDeltaChecksumNeverOverridesFull(t *testing.T) {
	full, patch := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, item := range []string{"", patch + "  update.delta\n", full + "  update.delta\n", strings.Repeat(patch+"  update.delta\n", 2)} {
		c := candidate{Version: "1.5.0", Archive: asset{Name: "setup.exe", Digest: "sha256:" + full}, Delta: &asset{Name: "update.delta", Digest: "sha256:" + patch}, Checksums: asset{URL: catalog.DownloadBase("1.5.0") + "SHA256SUMS"}}
		got, err := verifyReleaseDigests(context.Background(), responseClient(full+"  setup.exe\n"+item, 200), &c)
		if err != nil || got != full || (c.Delta != nil) != (item == patch+"  update.delta\n") {
			t.Fatalf("supplemental checksum %q: %v %q %v", item, err, got, c.Delta)
		}
	}
}

func TestChecksumListMustAgreeAndBelongToSameRelease(t *testing.T) {
	r := fixtureRelease("0.2.0", false)
	a := r.Assets[0]
	c := candidate{Version: "0.2.0", Archive: a, Checksums: asset{Name: "SHA256SUMS", URL: catalog.DownloadBase("0.2.0") + "SHA256SUMS"}}
	valid := strings.Repeat("a", 64) + "  " + a.Name + "\n"
	if _, err := verifyReleaseDigests(context.Background(), responseClient(valid, 200), &c); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{strings.Repeat("b", 64) + "  " + a.Name, valid + valid, "invalid"} {
		if _, err := verifyReleaseDigests(context.Background(), responseClient(body, 200), &c); err == nil {
			t.Fatal("invalid list passed")
		}
	}
	c.Checksums.URL = catalog.DownloadBase("0.1.0") + "SHA256SUMS"
	if _, err := verifyReleaseDigests(context.Background(), responseClient(valid, 200), &c); err == nil {
		t.Fatal("cross-version list passed")
	}
}
func TestPrivateReleaseAndMissingProxyDoNotReportCurrent(t *testing.T) {
	// Keep this failure test independent of the host's actual network settings.
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")
	if _, err := findRelease(context.Background(), responseClient(`{"message":"Not Found"}`, 404), "0.1.0"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if code := Run(filepath.Join(t.TempDir(), "config.json"), []string{"check"}, &output); code == 0 || strings.Contains(output.String(), `"phase":"current"`) {
		t.Fatal(code, output.String())
	}
}

func TestLinuxPackageRequiresExactSignatureFromOfficialChannel(t *testing.T) {
	const name = "CCBox-1.2.8-linux-amd64.deb"
	archive := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(archive, []byte("not a package"), 0600); err != nil {
		t.Fatal(err)
	}
	source := catalog.DownloadBase("1.2.8") + name
	for _, size := range []int{0, 63, 64, 65, 8192} {
		requests := 0
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			requests++
			if r.URL.String() != source+".sig" || r.Method != "GET" {
				t.Fatalf("unexpected signature request: %s", r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(make([]byte, size))), ContentLength: int64(size)}, nil
		})}
		for _, invalid := range []string{"https://example.com/" + name, source + ".sig", strings.Replace(source, "1.2.8", "1.2.7", 1)} {
			if err := verifyLinuxDownload(context.Background(), client, archive, invalid, "1.2.7"); err == nil || requests != 0 {
				t.Fatalf("invalid signature source: %s", invalid)
			}
		}
		if err := verifyLinuxDownload(context.Background(), client, archive, source, "1.2.7"); err == nil || requests != 1 {
			t.Fatalf("invalid signature length %d or forged signature accepted, requests=%d", size, requests)
		}
	}
}
