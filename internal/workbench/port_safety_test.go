package workbench

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestPortProfileAcrossVolumes(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "guest-profile.json"), filepath.Join(d, "archived")
	if err := os.WriteFile(a, []byte("profile"), 0600); err != nil {
		t.Fatal(err)
	}
	cross := func(string, string) error { return &os.LinkError{Err: syscall.EXDEV} }
	if err := moveArchiveWith(a, b, cross); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.WriteFile(a, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := moveArchiveWith(b, a, cross); err == nil {
		t.Fatal("destination replaced")
	}
	x, _ := os.ReadFile(a)
	y, _ := os.ReadFile(b)
	if string(x) != "new" || string(y) != "profile" {
		t.Fatal("lost copy")
	}
	if moveArchiveWith(d, b+"dir", cross) == nil {
		t.Fatal("directory crossed volumes")
	}
	if !errors.Is(moveArchiveWith(b, b+"2", func(string, string) error { return os.ErrPermission }), os.ErrPermission) {
		t.Fatal("unexpected fallback")
	}
}

func TestPortArchivePartialCopy(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "guest-profile.json"), filepath.Join(dir, "copy")
	if err := os.WriteFile(src, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	err := copyArchiveFile(src, dst, func(out io.Writer, in io.Reader) (int64, error) {
		n, _ := io.CopyN(out, in, 2)
		return n, syscall.ENOSPC
	})
	data, readErr := os.ReadFile(src)
	_, statErr := os.Stat(dst)
	if !errors.Is(err, syscall.ENOSPC) || readErr != nil || string(data) != "source" || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal(err, readErr, statErr)
	}
	if runtime.GOOS == "windows" {
		if err := moveArchiveWith(src, dst, func(string, string) error { return &os.LinkError{Err: syscall.Errno(17)} }); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortArchiveDoesNotExposePartialOrOverwriteNewTarget(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "guest-profile.json"), filepath.Join(dir, "archived")
	if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	err := copyArchiveFile(src, dst, func(out io.Writer, in io.Reader) (int64, error) {
		if _, err := os.Stat(dst); !os.IsNotExist(err) {
			t.Error("incomplete copy visible at final path")
		}
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return 0, err
		}
		if _, err = f.WriteString("other"); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		return io.Copy(out, in)
	})
	a, _ := os.ReadFile(src)
	b, _ := os.ReadFile(dst)
	entries, _ := os.ReadDir(dir)
	if err == nil || string(a) != "original" || string(b) != "other" || len(entries) != 2 {
		t.Fatal(err, string(a), string(b), len(entries))
	}
}

func TestPortDesktopFileBinding(t *testing.T) {
	s := new(Server)
	const chooser = "61c716bb-5e8f-4a32-b872-cfa099a695ef"
	const upload = "769fca45-8026-44bc-8952-79a4501f6998"
	if !s.bindTransfer(upload, transferOwner{slot: "2"}, time.Now()) {
		t.Fatal("bind")
	}
	s.rememberDesktopChoosers(map[string]any{"uploads": []any{
		map[string]any{"id": chooser}, map[string]any{"id": upload}, map[string]any{"id": testBrowserFileID, "kind": "paste"},
	}})
	if _, ok := s.fileTransferSlot(testBrowserFileID); ok {
		t.Fatal("not a chooser")
	}
	if slot, ok := s.fileTransferSlot(chooser); !ok || slot != "" {
		t.Fatal("lost chooser")
	}
	if slot, ok := s.fileTransferSlot(upload); !ok || slot != "2" {
		t.Fatal("rebound to primary")
	}
	if s.takeTransfer(upload, transferOwner{}, time.Now()) || !s.takeTransfer(upload, transferOwner{slot: "2"}, time.Now()) {
		t.Fatal("wrong desktop")
	}
	if _, ok := s.fileTransferSlot(upload); ok {
		t.Fatal("finished request can upload")
	}
}

func TestPortTransferOwnership(t *testing.T) {
	s := new(Server)
	now := time.Now()
	owner := transferOwner{slot: "2", image: true, window: 21, pid: 23}
	if !s.bindTransfer("demo", owner, now) || s.bindTransfer("demo", transferOwner{}, now) {
		t.Fatal("duplicate binding")
	}
	for _, wrong := range []transferOwner{{slot: "3", image: true, window: 21, pid: 23}, {slot: "2", window: 21, pid: 23}, {slot: "2", image: true, window: 22, pid: 23}} {
		if s.takeTransfer("demo", wrong, now) {
			t.Fatal("wrong destination")
		}
	}
	if !s.takeTransfer("demo", owner, now) || s.takeTransfer("demo", owner, now) {
		t.Fatal("consumed twice")
	}
	if !s.bindTransfer("old", owner, now) || s.takeTransfer("old", owner, now.Add(time.Hour)) {
		t.Fatal("expired")
	}
	if _, err := desktopTransferSocket("../3"); err == nil {
		t.Fatal("invalid slot")
	}
	if sock, err := desktopTransferSocket("2"); err != nil || sock != "/run/ccbox-claude-desktop-2/files.sock" {
		t.Fatal(sock, err)
	}
}
