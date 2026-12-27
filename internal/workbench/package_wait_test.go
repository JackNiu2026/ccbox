package workbench

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestSetupWaitRestoresInterruptedPackage(t *testing.T) {
	var m jobManager
	var op sync.Mutex
	_, err := m.submit(&op, "setup", 0, nil, nil, func() error {
		e := m.execution()
		e.setSetupProgress(&SetupProgress{Phase: "packages", System: "debian-13", Label: "正在安装 Chromium 浏览器"})
		send := func(line string) *SetupProgress {
			_, _ = e.Write([]byte(line + "\n"))
			return m.snapshot().SetupProgress
		}
		for _, line := range []string{"CAGE_APT_WAIT 0", "CAGE_APT_WAIT 15", "Waiting for cache lock: held by another process"} {
			p := send(line)
			if p.Label != "正在等待软件包锁" || p.Phase != "packages" || p.System != "debian-13" {
				t.Errorf("missing lock wait after %q: %+v", line, p)
			}
		}
		if p := send("CAGE_APT_RESUME"); p.Label != "正在安装 Chromium 浏览器" || p.System != "debian-13" {
			t.Errorf("lost previous install state: %+v", p)
		}
		send("CAGE_APT_WAIT 3")
		if p := send("Installing Claude Code..."); p.Label != "正在安装 Claude Code" {
			t.Errorf("lost next phase: %+v", p)
		}
		if p := send("CAGE_APT_RESUME"); p.Label != "正在安装 Claude Code" {
			t.Errorf("stale resume: %+v", p)
		}
		if p := send("CAGE_APT_WAIT 30 private-token"); p.Label != "正在安装 Claude Code" {
			t.Errorf("accepted extra data: %+v", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	awaitJobIdle(t, &m)
}

func TestPackageFailureDistinguishesLockAndPermission(t *testing.T) {
	const failure = "APT_FAILED exit=100 command=apt-get install git\n"
	for _, tc := range []struct{ line, want string }{
		{"E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 321\nAPT_LOCK_WAIT seconds=30\n", "已等待 30 秒"},
		{"E: Could not open lock file /var/lib/dpkg/lock-frontend - open (13: Permission denied)\n", "权限不足"},
		{"E: Could not get lock /var/lib/dpkg/lock-frontend\n" + failure + "No space left on device\n", "磁盘空间不足"},
	} {
		err := packageInstallFailure("安装", errors.New("exit 100"), tc.line+failure)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("wanted %q, got %v", tc.want, err)
		}
	}
}
