package workbench

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func TestLiteralRunningPaths(t *testing.T) {
	for _, name := range []string{"plain", "VM[1]", "VM["} {
		root := filepath.Join(t.TempDir(), name)
		state := filepath.Join(root, "state")
		dir := filepath.Join(state, "lima", "example")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		cfg := cage.DefaultConfig()
		if err := cfg.RecordRunningAt(dir); err != nil {
			t.Fatal(err)
		}
		cfg.Timezone = "Asia/Tokyo"
		running, err := controllerVMState(root)
		if err != nil || !running || cfg.CheckRunning(state) == nil {
			t.Errorf("name=%q controllerRunning=%t probeErr=%v configChangeErr=%v", name, running, err, cfg.CheckRunning(state))
		}
	}
}

type statusLockWriter struct {
	*httptest.ResponseRecorder
	s    *Server
	free bool
}

func (w *statusLockWriter) Write(b []byte) (int, error) {
	w.free = w.s.mu.TryLock()
	if w.free {
		w.s.mu.Unlock()
	}
	return w.ResponseRecorder.Write(b)
}

func TestStatusWriterUnlocked(t *testing.T) {
	s := testServer(t)
	w := &statusLockWriter{ResponseRecorder: httptest.NewRecorder(), s: s}
	s.status(w, httptest.NewRequest(http.MethodGet, "/status", nil))
	if w.Code != 200 {
		t.Fatalf("status code=%d", w.Code)
	}
	if !w.free {
		t.Fatal("status locks server during write")
	}
}

func TestBaseOwnerWithoutJob(t *testing.T) {
	root := t.TempDir()
	t.Setenv(cage.JobEnv, "")
	state := filepath.Join(root, "state")
	dir := filepath.Join(state, "lima", "base-building")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := cage.DefaultConfig()
	if err := cfg.RecordRunningAt(dir); err != nil {
		t.Fatal(err)
	}
	running, err := controllerVMState(root)
	if !running || err != nil {
		t.Fatal("fixture not running")
	}
	called := false
	if err := stopBaseInstance(dir, func() error { called = true; return nil }); !called || err == nil {
		t.Fatal("stop must verify owner exit")
	}
	if err := stopBaseInstance(dir, func() error { return os.Remove(filepath.Join(dir, "cage-running.json")) }); err != nil {
		t.Fatal(err)
	}
	if err := stopBaseInstance(dir, func() error { t.Fatal("stale job"); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestBaseInstanceChecksDriverAndUnreadableOwner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qemu.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stopBaseInstance(dir, func() error { return os.Remove(path) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("driver process ignored")
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stopBaseInstance(dir, func() error { t.Fatal("unknown owner"); return nil }); err == nil {
		t.Fatal("unreadable record should block")
	}
}
