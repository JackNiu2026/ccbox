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
	old.Revision = "aeeb564e0df565e783afeb989112ce9d1e450caff43025d0a20a87939737c1b2"
	if old.Current() || !old.CanAttach() || !old.CanUpdateTools() {
		t.Fatal("the platform-only guest must still attach")
	}
	old.Revision = "6cacbd4d5617f5339e8abd42d97310c79bacb6975056071506eb60f91845b863"
	if old.Current() || !old.CanAttach() || !old.CanUpdateTools() {
		t.Fatal("existing account browser guest must attach")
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
