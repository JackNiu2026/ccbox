package workbench

import (
	"errors"
	"os"
	"path/filepath"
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
