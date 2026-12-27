package cage

import (
	"os/exec"
	"strings"
	"testing"
)

func TestGuestPackageWaitBudget(t *testing.T) {
	// Only exercise the shell helper. No apt, sudo, system paths or guest.
	start := strings.Index(APTBootstrapScript, "ccbox_wait_package() {")
	if start < 0 {
		t.Fatal("no bounded package wait in guest setup")
	}
	body, _, ok := strings.Cut(APTBootstrapScript[start:], "\n} 4>&1")
	if !ok {
		t.Fatal("incomplete helper")
	}
	for _, tc := range []struct {
		mode     string
		ok       bool
		attempts int
	}{
		{"resume", true, 2}, {"busy", false, 3}, {"denied", false, 1}, {"oom", false, 1}, {"mixed", false, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			script := "set -eu\n" + body + "\n} 4>&1\n" + `
ccbox_lock_spent=298
sleep(){ :; }
fixture(){
 echo attempt
 echo x >> counts
 case "$1" in
 resume) [ "$(wc -l < counts)" -lt 2 ] || return 0 ;;
 denied) echo 'E: Could not open lock file /var/lib/dpkg/lock-frontend - open (13: Permission denied)' >&2; return 100 ;;
 oom) return 137 ;;
 mixed) echo 'E: Failed to fetch package' >&2 ;;
 esac
 echo 'E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 32' >&2
 echo 'E: Unable to acquire the dpkg frontend lock' >&2
 return 100
}
ccbox_wait_package fixture "$1"
`
			cmd := exec.Command("sh", "-c", script, "test", tc.mode)
			cmd.Dir = t.TempDir()
			out, err := cmd.CombinedOutput()
			text := string(out)
			if (err == nil) != tc.ok || strings.Count(text, "attempt") != tc.attempts {
				t.Fatalf("%v %s", err, out)
			}
			if tc.mode == "resume" && (!strings.Contains(text, "CAGE_APT_WAIT 0") || !strings.Contains(text, "CAGE_APT_RESUME")) {
				t.Fatal(text)
			}
			if tc.mode == "busy" && !strings.Contains(text, "APT_LOCK_WAIT seconds=2") {
				t.Fatal(text)
			}
			if tc.mode == "oom" && cmd.ProcessState.ExitCode() != 137 {
				t.Fatal("lost exit code")
			}
		})
	}
}
