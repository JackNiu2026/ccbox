package workbench

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestClaudeDesktopUpdateBoundary(t *testing.T) {
	s := testServer(t)
	path := "/api/claude-desktop/update-check"
	if w := request(s, "GET", path, "", "", false); w.Code != 401 {
		t.Fatalf("unauthenticated check returned %d", w.Code)
	}
	s.ready, s.networkPaused = true, true
	if w := request(s, "GET", path, "", "", true); w.Code != 200 || !strings.Contains(w.Body.String(), `"checked":false`) {
		t.Fatalf("paused check returned %d: %s", w.Code, w.Body)
	}
}

func TestClaudeDesktopUpdateCache(t *testing.T) {
	var cache desktopStatusCache
	calls := 0
	load := func(context.Context) ([]byte, error) {
		calls++
		return desktopUpdateResult([]byte("1.9 1.10"))
	}
	read := func() {
		t.Helper()
		if _, err := cache.readFor(t.Context(), t.Context(), time.Hour, load); err != nil {
			t.Fatal(err)
		}
	}
	read()
	read()
	if calls != 1 || time.Until(cache.expires) < 59*time.Minute {
		t.Fatal("expected one cached hourly check")
	}
	cache.invalidate()
	read()
	if calls != 2 {
		t.Fatal("update must expire the previous result")
	}
	for _, raw := range []string{"", "1.9 (none)", "1.9 2.0 junk", "bad"} {
		if _, err := desktopUpdateResult([]byte(raw)); err == nil {
			t.Fatalf("accepted malformed response %q", raw)
		}
	}
}

func TestClaudeDesktopUpdateProbe(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash unavailable")
	}
	// No network, system package operations or system keyring required.
	probe := strings.ReplaceAll(desktopUpdateProbe, "/usr/share/keyrings/claude-desktop-archive-keyring.asc", "/dev/null")
	stubs := `
dpkg-query() { if [[ "$2" == *Status* ]]; then echo "install ok installed"; else echo 1.9; fi; }
apt-get() {
  [[ "$*" == "-o APT::Update::Error-Mode=any update" ]] || exit 8
  grep -q "Dir::State::lists" "$APT_CONFIG" || exit 9
  [[ "$1" && "$candidate_test" != failed ]]
}
apt-cache() { echo "  Candidate: $candidate_test"; }
dpkg() {
  if [[ "$1" == --validate-version ]]; then [[ -n "$2" ]]; return; fi
  [[ "$*" == "--compare-versions 1.10 gt 1.9" ]]
}
sudo() { exit 10; }
`
	for _, v := range []string{"1.10", "1.9", "1.8", "failed"} {
		cmd := exec.Command(bash, "-c", "candidate_test="+v+"\n"+stubs+probe)
		out, err := cmd.CombinedOutput()
		if v == "failed" {
			if err == nil || len(out) != 0 {
				t.Fatalf("failed metadata refresh: %v %q", err, out)
			}
			continue
		}
		if err != nil {
			t.Fatalf("probe: %v %s", err, out)
		}
		data, err := desktopUpdateResult(out)
		if err != nil || strings.Contains(string(data), `"available":"1.10"`) != (v == "1.10") {
			t.Fatalf("candidate %s: %s %v", v, data, err)
		}
	}
}
