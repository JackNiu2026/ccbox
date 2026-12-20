package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShareReconnectRejectsReplacement(t *testing.T) {
	s := testServer(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "project")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	id, err := projectDirectoryIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	share := &projectShare{origin: id, done: make(chan struct{})}
	defer close(share.done)
	s.projectShares = map[string]*projectShare{path: share}
	if err := s.ensureProjectShare(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.ensureProjectShare(path); err == nil {
		t.Fatal("replacement reused previous grant")
	}
}
