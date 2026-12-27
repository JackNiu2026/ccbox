package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
	"github.com/sylvinus/agent-vm/internal/appupdate/delta"
)

func TestBuildDeltaOnlyForDistinctOrderedWindowsArchives(t *testing.T) {
	dir := t.TempDir()
	write := func(v string, b []byte) string {
		file := filepath.Join(dir, "CCBox-"+v+"-windows-amd64-setup.exe")
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	data := bytes.Repeat([]byte("test release bytes"), 100000)
	targetData := append(bytes.Clone(data), 1, 2, 3)
	old, target := write("1.1.0", data), write("1.2.0", targetData)
	if _, err := create(target, old); err == nil {
		t.Fatal("accepted downgrade")
	}
	a, err := create(old, target)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := os.ReadFile(filepath.Join(dir, a.Name))
	if err != nil {
		t.Fatal(err)
	}
	full := catalog.Asset{Name: filepath.Base(target), URL: catalog.DownloadBase("1.2.0") + filepath.Base(target), Size: int64(len(targetData)), State: "uploaded"}
	if !catalog.ValidDelta("1.2.0", full, a) || a.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(patch)) {
		t.Fatal(a)
	}
	var out bytes.Buffer
	if err := delta.Apply(t.Context(), bytes.NewReader(data), bytes.NewReader(patch), &out, full.Size, sha256.Sum256(targetData)); err != nil || !bytes.Equal(out.Bytes(), targetData) {
		t.Fatal(err)
	}
	if _, err := create(old, target); err == nil {
		t.Fatal("overwrote existing release artifact")
	}
}
