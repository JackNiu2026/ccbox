package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateStorageProtectsNewAndReplacedRecords(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	if err := EnsurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "credential")
	if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ProtectFile(path); err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivateFile(path); err != nil {
		t.Fatal(err)
	}
	replacement, err := os.CreateTemp(dir, ".replacement-")
	if err != nil {
		t.Fatal(err)
	}
	if err := ProtectFile(replacement.Name()); err != nil {
		t.Fatal(err)
	}
	replacement.Close()
	if err := os.Rename(replacement.Name(), path); err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivateFile(path); err != nil {
		t.Fatalf("atomic replacement lost private permissions: %v", err)
	}
	if err := CheckPrivateFile(dir); err == nil {
		t.Fatal("directory accepted as credential record")
	}
}

func TestCreatePrivateFileNeverReplacesOrLeavesPartialFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := CreatePrivateFile(path, []byte("first\n")); err != nil {
		t.Fatal(err)
	}
	if err := CreatePrivateFile(path, []byte("second\n")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing file: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "first\n" {
		t.Fatalf("existing content changed: %q %v", b, err)
	}
	if err := CheckPrivateFile(path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v %v", entries, err)
	}
}

func TestPrivateRecordFlushIsRequired(t *testing.T) {
	dir := t.TempDir()
	previous := syncPrivateDirectory
	defer func() { syncPrivateDirectory = previous }()
	failure := errors.New("sync failed")
	syncPrivateDirectory = func(path string) error {
		if filepath.Clean(path) != dir {
			t.Fatalf("wrong directory %q", path)
		}
		return failure
	}
	file := filepath.Join(dir, "new.json")
	if err := CreatePrivateFile(file, []byte("complete")); !errors.Is(err, failure) {
		t.Fatalf("missing durability error: %v", err)
	}
	if err := CreatePrivateFile(file, []byte("replaced")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("recreated record: %v", err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "complete" {
		t.Fatalf("wrong record %q %v", data, err)
	}
}
