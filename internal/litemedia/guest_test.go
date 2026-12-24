package litemedia

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiteGuestAcceptsOnlyAuthenticatedCandidates(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		python, err = exec.LookPath("python")
		if err != nil {
			t.Skip("Python unavailable")
		}
	}
	cmd := exec.CommandContext(t.Context(), python, "-I", "-")
	cmd.Dir = t.TempDir()
	cmd.Stdin = strings.NewReader(strings.Split(seed, "if __name__")[0] + `
from contextlib import nullcontext
from types import SimpleNamespace as ns
import sys
if sys.version_info < (3,11):
    sys.exit(77)
source = Path("cache")
dest = Path("archives")
source.mkdir()
dest.mkdir()
packages = {}
for name in ("git","stale","unsigned","other","installed"):
    (source/(name+".deb")).write_bytes(b"xxxx" if name=="stale" else b"test")
    origin = ns(origin="Other" if name=="other" else "Debian", trusted=name!="unsigned")
    candidate = ns(sha256=hashlib.sha256(b"test").hexdigest(),size=4,origins=[origin],version="1:2",architecture="amd64")
    packages[name] = ns(candidate=candidate,is_installed=name=="installed",is_upgradable=False)
seed(ns(Cache=lambda:packages),ns(config=ns(find_dir=lambda _:str(dest)),FileLock=lambda _:nullcontext()),source)
assert list(dest.iterdir()) == [dest/"git_1%3a2_amd64.deb"]
assert not list(source.iterdir())
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 77 {
			t.Skip("requires Python 3.11")
		}
		t.Fatalf("%v %s", err, out)
	}
}

func TestLiteMiseSeed(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	dir := t.TempDir()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	tw := tar.NewWriter(z)
	if err := tw.WriteHeader(&tar.Header{Name: "package/bin/mise", Size: 4, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	ioErr := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := tw.Write([]byte("mise"))
	ioErr(err)
	ioErr(tw.Close())
	ioErr(z.Close())
	ioErr(os.WriteFile(filepath.Join(dir, "mise.tgz"), buf.Bytes(), 0600))
	cmd := exec.CommandContext(t.Context(), "bash", "-s")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader("set -euo pipefail\nHOME=$PWD\n" + strings.ReplaceAll(GuestHook(), "/var/cache/ccbox-lite", ".") + `
dpkg(){ echo amd64; }
# The Debian guest reads checksums from stdin. macOS sha256sum requires
# a manifest path, so use the same shasum adapter as guest_mise_test.go.
if [[ "$(uname -s)" == Darwin ]]; then
  sha256sum(){ shasum -a 256 "$@"; }
fi
CAGE_MISE_NPM_AMD64_SHA256=` + hash("different archive") + `
if cage_seed_lite_mise; then exit 1; fi
[[ ! -e .local/bin/mise ]]
CAGE_MISE_NPM_AMD64_SHA256=` + hash(buf.String()) + `
cage_seed_lite_mise
[[ "$(cat .local/bin/mise)" == mise ]]
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
