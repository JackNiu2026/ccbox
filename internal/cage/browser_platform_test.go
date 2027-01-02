package cage

import (
	"strings"
	"testing"
)

func TestPlatformBrowserGuestCompatibility(t *testing.T) {
	old := GuestManifest{Protocol: 1, AppVersion: "1.5.0", Revision: "93bace504515850077064504ff504fafed51900583effb3e3830ac7d7d3507ae"}
	if old.Current() || !old.CanAttach() || !old.CanUpdateTools() {
		t.Fatal("existing browser must attach before the explicit component update")
	}
	old.Updating = true
	if old.CanAttach() {
		t.Fatal("update in progress")
	}
	old.Updating = false
	old.Revision += "0"
	if old.CanAttach() {
		t.Fatal("unknown revision accepted")
	}
	for _, script := range []string{GuestSetup, componentStartScript()} {
		if !strings.Contains(script, "/usr/local/lib/browser-platform.mjs") || !strings.Contains(script, browserPlatform) || !strings.Contains(script, browserAgent) {
			t.Fatal("missing browser controller component")
		}
	}
}
