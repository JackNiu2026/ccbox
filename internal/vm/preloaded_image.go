package vm

import (
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/opencontainers/go-digest"

	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/limaembed"
)

// Set only when building a client for a reviewed, architecture-specific
// artifact. A checksum shipped next to an arbitrary file is never trusted.
var baseImageSHA512 string
var baseImageMode string

func LiteInstaller() bool { return baseImageMode == "lite" }
func FullInstaller() bool { return baseImageMode == "full" }

func DebianImagePlan() (hostimage.Plan, error) {
	template, err := limaembed.ReadImageTemplate("debian-13")
	if err != nil {
		return hostimage.Plan{}, err
	}
	return hostimage.PinnedLinux(hostimage.Identity{System: "debian-13", Version: "13", Arch: runtime.GOARCH}, template)
}

func BundledDebianPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "base-images", "ccbox-base-debian13-"+runtime.GOARCH+".qcow2"), nil
}

// Verify the installed backend next to its own payload, without consulting
// any profile, network, or fallback cache. Called only by packaging checks.
func VerifyInstallMedia(mode string) error {
	if mode == "" || mode == "legacy" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Join(filepath.Dir(exe), "base-images")
	switch mode {
	case "full":
		if baseImageMode == "full" {
			var img limatype.Image
			img.Arch = map[string]limatype.Arch{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
			_, err := offlineBase(img, runtime.GOARCH, baseImageSHA512, []string{dir})
			return err
		}
	case "lite":
		if LiteInstaller() && baseImageSHA512 == "" {
			plan, err := DebianImagePlan()
			if err != nil {
				return err
			}
			disk, err := BundledDebianPath()
			if err != nil {
				return err
			}
			if validBase(disk, digest.Digest(plan.Digest)) {
				return nil
			}
		}
	case "update":
		if _, err := os.Lstat(dir); os.IsNotExist(err) && baseImageMode == "" && baseImageSHA512 == "" {
			return nil
		}
	}
	return errors.New("CCBox installer payload does not match the requested package mode")
}

// A damaged full install must not silently restart a multi-GB download.
func offlineBase(img limatype.Image, arch, pin string, dirs []string) ([]limatype.Image, error) {
	images := preloadImages(img, arch, pin, dirs)
	if len(images) > 0 && filepath.IsAbs(images[0].Location) && images[0].Digest.String() == "sha512:"+pin {
		return images[:1], nil
	}
	return nil, errors.New("本地 Debian 基础镜像缺失或校验失败，请重新安装对应架构的 CCBox 完整安装包。已有环境无需重建。")
}

func baseLocations() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "base-images"))
	}
	if config := os.Getenv("CCBOX_CONFIG"); filepath.IsAbs(config) {
		dirs = append(dirs, filepath.Join(filepath.Dir(config), "state", "guest-media", "debian-13"))
	}
	return dirs
}

func validBase(path string, hash digest.Digest) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha512.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == hash.Encoded()
}

func preloadImages(img limatype.Image, arch, pin string, dirs []string) []limatype.Image {
	if arch != "amd64" && arch != "arm64" || string(img.Arch) != map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[arch] {
		return nil
	}
	var result []limatype.Image
	addLocal := func(name string, expected digest.Digest) {
		for _, dir := range dirs {
			candidate := img
			candidate.Location = filepath.Join(dir, name)
			candidate.Digest = expected
			if validBase(candidate.Location, expected) {
				result = append(result, candidate)
				break
			}
		}
	}
	sum, err := hex.DecodeString(pin)
	if err == nil && len(sum) == sha512.Size && pin == strings.ToLower(pin) {
		name := "ccbox-base-debian13-" + arch + ".qcow2"
		candidate := img
		candidate.Digest = digest.Digest("sha512:" + pin)
		addLocal(name, candidate.Digest)
		candidate.Location = "https://ccbox.org/downloads/images/" + pin + "/" + name
		result = append(result, candidate)
	}
	// The Lite wizard stores the verified official image under its digest.
	// Re-check it before passing a local file to Lima on the first start.
	if img.Digest.Validate() == nil && img.Digest.Algorithm() == digest.SHA512 {
		addLocal("sha512-"+img.Digest.Encoded()+".qcow2", img.Digest)
	}
	addLocal(path.Base(img.Location), img.Digest)
	return result
}

func desktopPreloads(img limatype.Image) []limatype.Image {
	return preloadImages(img, runtime.GOARCH, baseImageSHA512, baseLocations())
}
