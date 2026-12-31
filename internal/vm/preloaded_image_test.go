package vm

import (
	"crypto/sha512"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/opencontainers/go-digest"
)

func TestLocalPreload(t *testing.T) {
	dir := t.TempDir()
	img := limatype.Image{File: limatype.File{Arch: "x86_64", Location: "https://cloud.debian.org/images/cloud/trixie/base.qcow2", Digest: digest.Digest(fmt.Sprintf("sha512:%x", sha512.Sum512([]byte("original"))))}, Variant: "genericcloud"}
	pin := fmt.Sprintf("%x", sha512.Sum512([]byte("prebuilt")))
	find := func(sha string) []limatype.Image { return preloadImages(img, "amd64", sha, []string{dir}) }
	if len(find("")) != 0 {
		t.Fatal("unexpected local image")
	}
	cached := filepath.Join(dir, "sha512-"+img.Digest.Encoded()+".qcow2")
	if err := os.WriteFile(cached, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if images := find(""); len(images) != 1 || images[0].Location != cached {
		t.Fatal("verified Lite cache not reused", images)
	}
	if err := os.WriteFile(cached, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(find("")) != 0 {
		t.Fatal("modified Lite image accepted")
	}
	path := filepath.Join(dir, "ccbox-base-debian13-amd64.qcow2")
	if err := os.WriteFile(path, []byte("prebuilt"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(find("")) != 0 || len(find("invalid")) != 0 {
		t.Fatal("unpinned image")
	}
	got, err := offlineBase(img, "amd64", pin, []string{dir})
	if err != nil || len(got) != 1 || got[0].Location != path {
		t.Fatal("full install must not append a network fallback", got, err)
	}
	candidates := find(pin)
	if len(candidates) != 2 || candidates[0].Location != path || candidates[0].Digest.String() != "sha512:"+pin {
		t.Fatal(candidates)
	}
	if preloadImages(img, "arm64", pin, []string{dir}) != nil {
		t.Fatal("cross architecture")
	}
	if err := os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if len(find(pin)) != 1 {
		t.Fatal("corrupt local file must fall back to pinned download")
	}
	if got, err := offlineBase(img, "amd64", pin, []string{dir}); err == nil || len(got) != 0 {
		t.Fatal("full install silently fell back to the network", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "base.qcow2"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if images := find(""); len(images) != 1 || images[0].Digest != img.Digest {
		t.Fatal(images)
	}
}

func TestLiteInstallerRequiresSeparateMode(t *testing.T) {
	mode, pin := baseImageMode, baseImageSHA512
	defer func() { baseImageMode, baseImageSHA512 = mode, pin }()
	baseImageMode, baseImageSHA512 = "lite", ""
	if !LiteInstaller() || FullInstaller() || VerifyInstallMedia("lite") == nil || VerifyInstallMedia("update") == nil {
		t.Fatal("lite installer must reject missing media and cannot be an update")
	}
	baseImageSHA512 = "unexpected"
	if VerifyInstallMedia("lite") == nil {
		t.Fatal("lite allowed a pin")
	}
}
