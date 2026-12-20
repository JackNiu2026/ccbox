package env

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sylvinus/agent-vm/internal/paths"
)

// A project reached through a link, with Windows path semantics on any host.
func TestProjectRelWindows(t *testing.T) {
	old := paths.Windows
	paths.Windows = func() bool { return true }
	t.Cleanup(func() { paths.Windows = old })
	dir := t.TempDir()
	t.Chdir(dir)
	root := "C:/"
	if runtime.GOOS == "windows" {
		root = filepath.ToSlash(dir) + "/"
	}
	if err := os.MkdirAll(root+"p", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("p", root+"link"); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{"p/.env": ".env", "link/.env": ".env", "link/sub/x": "sub/x"} {
		if rel, ok := ProjectRel(root+"p", root+target); !ok || rel != want {
			t.Errorf("ProjectRel(C:/p, %q) = %q, %v", target, rel, ok)
		}
	}
	if _, ok := ProjectRel(root+"p", root+"other/.env"); ok {
		t.Error("C:/other is not in the project")
	}
}
