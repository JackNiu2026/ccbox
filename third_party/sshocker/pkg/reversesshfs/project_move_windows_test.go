package reversesshfs

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIdleShareAllowsHostRename(t *testing.T) {
	for _, ro := range []bool{true, false} {
		dir := t.TempDir()
		a, b := filepath.Join(dir, "project"), filepath.Join(dir, "renamed")
		if err := os.Mkdir(a, 0700); err != nil {
			t.Fatal(err)
		}
		c, p := net.Pipe()
		defer c.Close()
		defer p.Close()
		srv, h, err := newRootedServer(c, a, ro, nil)
		if err != nil {
			t.Fatal(err)
		}
		e := os.Rename(a, b)
		if e == nil {
			if err := os.Mkdir(a, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(a, "replacement"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := h.root.Stat("replacement"); !os.IsNotExist(err) {
				t.Errorf("replacement visible: %v", err)
			}
			p.SetReadDeadline(time.Now().Add(4 * time.Second))
			if _, err := p.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
				t.Error("transport still open after rename")
			}
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		var retry error
		if e != nil {
			retry = os.Rename(a, b)
		}
		t.Logf("readOnly=%t renameWhileIdle=%v renameAfterClose=%v", ro, e, retry)
		if e != nil {
			t.Errorf("idle project could not be renamed")
		}
	}
}
