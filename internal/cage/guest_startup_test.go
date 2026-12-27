package cage

import (
	"os/exec"
	"strings"
	"testing"
)

func TestInputStopWaitsOnlyForLiveApp(t *testing.T) {
	_, s, ok := strings.Cut(nativeIMESession, "cleanup() {")
	if !ok {
		t.Fatal("missing session cleanup")
	}
	body, _, ok := strings.Cut(s, "trap cleanup EXIT")
	if !ok {
		t.Fatal("cleanup is not registered")
	}
	for _, mode := range []string{"gone", "live"} {
		script := `set -eu
app_pid=101 bridge_pid=102 bus_pid=103 session_pid=104 input_root=.
kill(){ echo "signal $2"; [[ $2 != 101 || $mode == live ]]; }
wait(){ echo "wait $1"; }
rm(){ echo cleanup; }
mode=$1
cleanup() {` + body + "\ncleanup\n"
		cmd := exec.Command("bash", "-c", script, "fixture", mode)
		cmd.Dir = t.TempDir()
		out, err := cmd.CombinedOutput()
		want := "signal 101\n"
		if mode == "live" {
			want += "wait 101\n"
		}
		if err != nil || string(out) != want+"signal 102\nsignal 103\nsignal 104\ncleanup\n" {
			t.Errorf("%s: %v %s", mode, err, out)
		}
	}
}

func TestGuestReadinessBudgetAndStage(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	cmd := exec.Command(python, "-B", "-c", `
import runpy, tempfile, pathlib
from unittest.mock import patch
wait=runpy.run_path("guest-wait-services.py")["wait"]
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d)/"test.json"
 p.write_text('{"token":"test-secret"}')
 now=[0.]
 sleeps=[]
 def advance(n):
  assert n>0
  now[0]+=n
  sleeps.append(n)
 with patch("time.monotonic", lambda: now[0]), patch("time.sleep", advance), patch("urllib.request.OpenerDirector.open", side_effect=OSError("not ready")):
  try: wait(p,[("http://127.0.0.1:18500/health",True)],timeout=22.35)
  except SystemExit as e:
   assert "browser" in str(e) and "editor" not in str(e) and "secret" not in str(e), str(e)
  else: raise AssertionError("no timeout")
 assert sleeps[:90]==[.2]*90 and 1 in sleeps and abs(now[0]-22.35)<.001, sleeps
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestEditorSocketActivation(t *testing.T) {
	cfg := DefaultConfig()
	start := cfg.StartScript()
	resume := cfg.ResumeScript()
	for _, need := range []string{"ListenStream=127.0.0.1:18080", "Service=cage-editor-forward.service", "Requires=cage-editor.service", "After=cage-editor.service", "RuntimeDirectoryMode=0700", "--unix-socket", "systemd-socket-proxyd", "systemctl start cage-editor.socket"} {
		if !strings.Contains(start, need) {
			t.Errorf("missing %s", need)
		}
	}
	if strings.Index(start, "systemctl start cage-editor.socket") > strings.Index(start, "systemctl restart cage-display cage-window-manager cage-browser") {
		t.Error("restored tabs can reach the port before the listener starts")
	}
	if !strings.Contains(resume, "/etc/systemd/system/cage-editor.socket") || !strings.Contains(resume, "systemctl start cage-editor.socket") || !strings.Contains(resume, "systemctl start cage-display cage-window-manager cage-browser cage-webvnc cage-editor") {
		t.Error("resume needs installed capability detection and a legacy path")
	}
	if strings.Contains(guestWaitServices, "18080/healthz") {
		t.Error("readiness wakes idle editor")
	}
}
