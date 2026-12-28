package catalog

import (
	"strings"
	"testing"
)

func TestInvalidDeltaNames(t *testing.T) {
	for _, version := range []string{"1.5", "1.5.0+build", "1.5.0/../1.5.1", "1.05.0"} {
		if DeltaBase(version, "CCBox-"+version+"-windows-amd64-from-1.4.0.delta") != "" {
			t.Errorf("accepted invalid target %q", version)
		}
	}
	for _, from := range []string{"1.5.0", "1.6.0", "1.4", "1.4.0+build", "../1.4.0", "01.4.0"} {
		if IsDownloadPath("/downloads/1.5.0/CCBox-1.5.0-windows-amd64-from-" + from + ".delta") {
			t.Errorf("accepted invalid base %q", from)
		}
	}
}

func TestOptionalDeltaBoundToExactSignedWindowsRelease(t *testing.T) {
	const name = "CCBox-1.5.0-windows-amd64-from-1.4.0.delta"
	const full = "CCBox-1.5.0-windows-amd64-setup.exe"
	base := DownloadBase("1.5.0")
	makeAsset := func(n string, size int64) Asset {
		return Asset{Name: n, URL: base + n, Size: size, State: "uploaded", Digest: "sha256:" + strings.Repeat("a", 64)}
	}
	a, d, s := makeAsset(full, 100000), makeAsset(name, 10000), makeAsset("SHA256SUMS", 300)
	d.BaseDigest = "sha256:" + strings.Repeat("b", 64)
	if !IsDownloadPath("/downloads/1.5.0/" + name) {
		t.Fatal("missing official path")
	}
	for i, change := range []func(*Asset, *Asset){
		func(*Asset, *Asset) {}, func(a, d *Asset) { a.Manual = true }, func(a, d *Asset) { d.Size = 99000 }, func(a, d *Asset) { d.URL = "https://example.org/" + name }, func(a, d *Asset) { d.BaseDigest = "" }, func(a, d *Asset) { d.Name = full + ".delta" }, func(a, d *Asset) { d.Digest = "invalid" },
	} {
		archive, patch := a, d
		change(&archive, &patch)
		releases := []Release{{Tag: "v1.5.0", Assets: []Asset{archive, s, patch}}}
		c, err := Select(releases, "1.4.0", "windows", "amd64")
		if err != nil || c == nil || c.Archive != archive || (c.Delta != nil) != (i == 0) {
			t.Fatalf("case %d, %v %#v", i, err, c)
		}
		other, _ := Select(releases, "1.3.1", "windows", "amd64")
		if other.Delta != nil {
			t.Fatal("wrong base accepted")
		}
	}
}
