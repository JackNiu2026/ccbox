package cage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorageSourceChangesDuringCopy(t *testing.T) {
	_, root := newStorageFixture(t)
	src := filepath.Join(root, "source")
	writeStorageFixture(t, src, []byte("aaaa"))
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	err = copyStorageFile(t.Context(), src, filepath.Join(root, "target"), info, make([]byte, 2), make([]byte, 2), func(int) {
		ts := info.ModTime().Add(-time.Hour)
		if e := os.Chtimes(src, ts, ts); e != nil {
			t.Fatal(e)
		}
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "源文件") {
		t.Fatal(err)
	}
}
func TestStoragePartialClaim(t *testing.T) {
	profile, root := newStorageFixture(t)
	dst := filepath.Join(root, "target")
	writeStorageFixture(t, filepath.Join(dst, storageMarker), nil)
	if err := ValidateStorageTarget(profile, dst); err == nil || !strings.Contains(err.Error(), "标记") {
		t.Fatal(err)
	}
	if err := claimStorageTarget(dst, "another"); err == nil {
		t.Fatal("overwrote marker")
	}
	if b, e := os.ReadFile(filepath.Join(dst, storageMarker)); e != nil || len(b) != 0 {
		t.Fatal(e, b)
	}
}

func TestStorageReportsVerification(t *testing.T) {
	profile, root := newStorageFixture(t)
	writeStorageFixture(t, filepath.Join(profile, "state", "lima", "instance", "disk"), []byte("disk"))
	phases := map[string]bool{}
	_, err := MoveStorageWithProgress(t.Context(), profile, filepath.Join(root, "target"), storageExpectation(t, profile), nil, func(p StorageProgress) { phases[p.Phase] = true })
	if err != nil || !phases["copy"] || !phases["verify"] || !phases["switch"] {
		t.Fatal(err, phases)
	}
}
