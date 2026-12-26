package workbench

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// Exit without running defers after writing a real partial file. Retry must
// publish only a fresh copy and must not delete a previous run's scratch.
func TestPortRealVolumeInterruptedCopy(t *testing.T) {
	base := os.Getenv("CAGE_TEST_STORAGE_VOLUME")
	if base == "" {
		t.Skip("requires a disposable runner with a second filesystem")
	}
	if dir := os.Getenv("CCBOX_QA_ARCHIVE_CHILD"); dir != "" {
		err := copyArchiveFile("original.json", filepath.Join(dir, "restored.json"), func(out io.Writer, in io.Reader) (int64, error) {
			if _, err := io.CopyN(out, in, 4); err != nil {
				t.Fatal(err)
			}
			os.Exit(73)
			return 0, nil
		})
		t.Fatalf("did not interrupt copy: %v", err)
	}
	dir, err := os.MkdirTemp(base, "ccbox-interrupt-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	local := t.TempDir()
	src, dst := filepath.Join(local, "original.json"), filepath.Join(dir, "restored.json")
	const data = "original profile"
	if err := os.WriteFile(src, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), exe, "-test.run=^TestPortRealVolumeInterruptedCopy$")
	child.Dir = local
	child.Env = append(os.Environ(), "CCBOX_QA_ARCHIVE_CHILD="+dir)
	out, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 73 {
		t.Fatalf("unexpected child result: %v %s", err, out)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial published: %v", err)
	}
	if b, err := os.ReadFile(src); err != nil || string(b) != data {
		t.Fatal("original changed", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, ".ccbox-archive-*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("scratch: %v %v", files, err)
	}
	if err := moveArchive(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != data {
		t.Fatal("retry lost data", err)
	}
	if b, err := os.ReadFile(files[0]); err != nil || string(b) != data[:4] {
		t.Fatal("unowned file changed", err)
	}
}

// Opt in only on a disposable runner. Exercise the real rename boundary in
// both directions, including the final restore into a new private file.
func TestPortRealVolumeArchive(t *testing.T) {
	base := os.Getenv("CAGE_TEST_STORAGE_VOLUME")
	if base == "" {
		t.Skip("requires a disposable runner with a second filesystem")
	}
	dir, err := os.MkdirTemp(base, "ccbox-archive-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(t.TempDir(), "guest-profile.json")
	dst := filepath.Join(dir, "guest-profile.json")
	if err = os.WriteFile(src, []byte("test-profile"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(src, dst); err == nil || !(errors.Is(err, syscall.EXDEV) || runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(17))) {
		t.Fatalf("not a cross-volume fixture: %v", err)
	}
	for _, pair := range [][2]string{{src, dst}, {dst, src}} {
		if err = moveArchive(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Lstat(pair[0]); !os.IsNotExist(err) {
			t.Fatalf("source after move: %v", err)
		}
		b, e := os.ReadFile(pair[1])
		if e != nil || string(b) != "test-profile" {
			t.Fatal(string(b), e)
		}
		if fi, e := os.Stat(pair[1]); e != nil || runtime.GOOS != "windows" && fi.Mode().Perm()&0077 != 0 {
			t.Fatalf("unexpected permissions: %v %v", fi, e)
		}
	}
}
