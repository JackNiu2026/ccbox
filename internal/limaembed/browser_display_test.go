package limaembed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrowserDisplayColdBoot(t *testing.T) {
	for _, tc := range []struct{ prefs, inherited, expected string }{
		{`{}`, "", ""},
		{`{"browser_vnc_only":true}`, "", "0"},
		{`{"browser_vnc_only":true}`, "1", "0"},
		{`{"browser_vnc_only":false}`, "", ""},
		{`{"browser_vnc_only":false}`, "0", "0"},
	} {
		dir := t.TempDir()
		t.Setenv("CCBOX_GPU_DISPLAY", tc.inherited)
		if err := os.WriteFile(filepath.Join(dir, "workbench.json"), []byte(tc.prefs), 0600); err != nil {
			t.Fatal(err)
		}
		if err := configureBrowserDisplay(filepath.Join(dir, "config.json")); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("CCBOX_GPU_DISPLAY"); got != tc.expected {
			t.Fatalf("%+v: got %q", tc, got)
		}
	}
}
