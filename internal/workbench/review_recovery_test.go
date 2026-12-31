package workbench

import (
	"context"
	"crypto/sha512"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

func TestReviewArchiveDeleteRequiresReadyManifest(t *testing.T) {
	for _, body := range []string{"{", `{"id":"0123456789abcdef","state":"ready","runtime_kind":"qemu","has_instance":true}`, `{"id":"0123456789abcdef","state":"staging"}`, `{"id":"0123456789abcdef","state":"ready","runtime_kind":"container","container_archive_id":"0123456789abcdef"}`} {
		s := testServer(t)
		root := filepath.Join(s.deviceResetArchivesRoot(), "0123456789abcdef")
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "manifest.json")
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		w := desktopRequestForTest(s, http.MethodPost, "/api/environment/device-reset/delete-archive", []byte(`{"kind":"archive","id":"0123456789abcdef"}`))
		if _, err := os.Stat(path); err != nil || w.Code == 200 {
			t.Error("unsafe delete", body, w.Code, err)
		}
	}
}

func TestReviewArchiveRollbackFailure(t *testing.T) {
	s := testServer(t)
	seedFakeLimaEnvironment(t, s.profile, "KEEP-OLD1")
	stopped := false
	s.deviceReset = deviceResetHooks{stopEnv: func() error {
		if stopped {
			return errors.New("stop failed")
		}
		stopped = true
		return nil
	}, startEnv: func(bool) error { return errors.New("start failed") }}
	w := desktopRequestForTest(s, http.MethodPost, "/api/environment/device-reset/execute", []byte(`{"mode":"rebuild","items":[]}`))
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	job := waitDeviceResetJob(t, s)
	dirs, err := os.ReadDir(s.deviceResetArchivesRoot())
	if err != nil || len(dirs) != 1 || !strings.Contains(job.Error, dirs[0].Name()) || !strings.Contains(job.Error, "stop failed") || !strings.Contains(job.Error, "start failed") {
		t.Fatal(job.Error, err)
	}
}
func TestReviewArchiveResultMalformed(t *testing.T) {
	s := testServer(t)
	if err := os.MkdirAll(filepath.Dir(s.deviceResetLastResultPath()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.deviceResetLastResultPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	w := desktopRequestForTest(s, http.MethodGet, "/api/environment/device-reset", nil)
	if !strings.Contains(w.Body.String(), "上次换机结果") {
		t.Fatal(w.Code)
	}
}

func TestReviewBundledCacheRepair(t *testing.T) {
	plan, err := liteImagePlan()
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	data := []byte("valid bundled media")
	plan.Digest = fmt.Sprintf("sha512:%x", sha512.Sum512(data))
	src := filepath.Join(t.TempDir(), "base.qcow2")
	for _, bad := range []string{"bad", ""} {
		if err := os.WriteFile(plan.CachedPath(cache), []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(src, data, 0600); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := hostimage.ImportBundled(t.Context(), cache, plan, nil, src, nil); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestReviewBundledReserve(t *testing.T) {
	s := testServer(t)
	plan, err := liteImagePlan()
	if err != nil {
		t.Fatal(err)
	}
	old := installFreeGiB
	defer func() { installFreeGiB = old }()
	installFreeGiB = func(string) (int, bool) { return hostCloneSystemReserve(plan), true }
	src := filepath.Join(t.TempDir(), "base.qcow2")
	if err := os.WriteFile(src, []byte("disk"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = s.submitJob("setup", func() error { return s.prepareLiteMedia(guestInstallRequest{System: "debian-13"}, plan, nil, src) })
	if err != nil {
		t.Fatal(err)
	}
	if job := awaitJobIdle(t, &s.jobs); !strings.Contains(job.Error, "空间不足") {
		t.Fatal(job.Error)
	}
}
func TestReviewProxyRestore(t *testing.T) {
	s := testServer(t)
	previous, err := managedproxy.Load(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	v, r, st := validateProxyCore, proxyInterfaceCoreRunning, startProxyCore
	defer func() { validateProxyCore, proxyInterfaceCoreRunning, startProxyCore = v, r, st }()
	validateProxyCore = func(context.Context, string, managedproxy.Store) error { return nil }
	proxyInterfaceCoreRunning = func(context.Context, string, managedproxy.Store) bool { return true }
	restored := false
	startProxyCore = func(_ context.Context, _ string, p managedproxy.Store) error {
		if p.Revision == previous.Revision {
			restored = true
			return nil
		}
		return errors.New("fail new core")
	}
	if err := s.changeProxy("select", proxyInput{NodeID: previous.Selected}, nil); err == nil || !restored {
		t.Fatal("previous core not restored", err)
	}
}

func TestReviewArchivePlanBeforeMoves(t *testing.T) {
	s := testServer(t)
	_, inst, _ := seedFakeLimaEnvironment(t, s.profile, "KEEP-OLD1")
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "manifest.json"), 0700); err != nil {
		t.Fatal(err)
	}
	s.deviceReset = deviceResetHooks{stopEnv: func() error { return errors.New("do not hide moves via rollback") }}
	err := s.executeLimaRebuild(t.Context(), nil, deviceResetSummary{}, dir, deviceResetArchive{ID: "0123456789abcdef", State: "staging"}, false)
	if _, e := os.Stat(inst); err == nil || e != nil {
		t.Fatal(err, e)
	}
}

func TestReviewProjectCorrupt(t *testing.T) {
	s := testServer(t)
	path := filepath.Join(s.profile, "projects.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	s.restoreProjectShares()
	if data, err := os.ReadFile(path); len(s.projectErrors) == 0 || err != nil || string(data) != "{" {
		t.Fatal(s.projectErrors, err)
	}
}

func TestReviewSwitchSaveBeforeRelease(t *testing.T) {
	s := testServer(t)
	old := &terminalSession{id: "old"}
	s.terminals.sessions = map[string]*terminalSession{"old": old}
	if err := s.commitClaudeHandoff(&mobileRecord{}, "old"); err == nil || s.terminals.get("old") != old {
		t.Fatal("lost terminal after failed persistence", err)
	}
}
