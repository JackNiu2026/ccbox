// Command ccbox-delta runs during release staging only. It never executes
// the supplied archives or changes the installed application.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
	"github.com/sylvinus/agent-vm/internal/appupdate/delta"
	"golang.org/x/mod/semver"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: ccbox-delta PREVIOUS_SETUP STAGED_SETUP")
		os.Exit(2)
	}
	a, err := create(os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err = json.NewEncoder(os.Stdout).Encode(a); err != nil {
		os.Exit(1)
	}
}

func inspect(path string) (string, *os.File, int64, [32]byte, error) {
	var sum [32]byte
	bad := errors.New("expected a canonical Windows CCBox setup file")
	name := filepath.Base(path)
	version := strings.TrimSuffix(strings.TrimPrefix(name, "CCBox-"), "-windows-amd64-setup.exe")
	if name != "CCBox-"+version+"-windows-amd64-setup.exe" || !semver.IsValid("v"+version) || semver.Canonical("v"+version) != "v"+version {
		return "", nil, 0, sum, bad
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > delta.MaxSize {
		return "", nil, 0, sum, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, 0, sum, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return "", nil, 0, sum, bad
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, info.Size()+1))
	if err != nil || n != info.Size() {
		f.Close()
		return "", nil, 0, sum, bad
	}
	copy(sum[:], hash.Sum(nil))
	return version, f, n, sum, nil
}

func create(previous, target string) (catalog.Asset, error) {
	var a catalog.Asset
	from, base, _, before, err := inspect(previous)
	if err != nil {
		return a, err
	}
	defer base.Close()
	version, next, size, want, err := inspect(target)
	if err != nil {
		return a, err
	}
	defer next.Close()
	name := "CCBox-" + version + "-windows-amd64-from-" + from + ".delta"
	if catalog.DeltaBase(version, name) != from {
		return a, errors.New("expected an older base version")
	}
	path := filepath.Join(filepath.Dir(target), name)
	patch, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return a, err
	}
	keep := false
	defer func() {
		patch.Close()
		if !keep {
			_ = os.Remove(path)
		}
	}()
	hash := sha256.New()
	if err := delta.Build(base, next, io.MultiWriter(patch, hash)); err != nil {
		return a, err
	}
	length, err := patch.Seek(0, io.SeekCurrent)
	if err != nil {
		return a, err
	}
	if length > size*4/5 {
		return a, nil
	}
	if _, err := patch.Seek(0, io.SeekStart); err != nil {
		return a, err
	}
	if err := delta.Apply(context.Background(), base, patch, io.Discard, size, want); err != nil {
		return a, err
	}
	if err := patch.Sync(); err != nil {
		return a, err
	}
	if err := patch.Close(); err != nil {
		return a, err
	}
	keep = true
	return catalog.Asset{Name: name, Size: length, State: "uploaded", URL: catalog.DownloadBase(version) + name, BaseDigest: fmt.Sprintf("sha256:%x", before), Digest: fmt.Sprintf("sha256:%x", hash.Sum(nil))}, nil
}
