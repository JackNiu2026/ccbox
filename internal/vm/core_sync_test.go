package vm

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartLogRejectsLinkAndPrioritizesLoader(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ha.stderr.log")
	cause := errors.New("stopped")
	if err := os.WriteFile(log, []byte("qemu[loader]: missing library\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := vmStartError(cause, dir, time.Time{}); !strings.Contains(got.Error(), "missing library") || !errors.Is(got, cause) {
		t.Errorf("lost loader cause: %v", got)
	}
	other := filepath.Join(dir, "other")
	if err := os.WriteFile(other, []byte("qemu[stderr]: do-not-read\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, log); err != nil {
		t.Fatal(err)
	}
	if got := vmStartError(cause, dir, time.Time{}); got != cause {
		t.Errorf("read redirected boot log")
	}
}
