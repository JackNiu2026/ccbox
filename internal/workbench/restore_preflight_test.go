package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortRestoreRejectsInconsistentArchiveBeforeStop(t *testing.T) {
	for _, kind := range []string{"unlisted", "missing", "wrong type", "invalid name", "empty"} {
		t.Run(kind, func(t *testing.T) {
			s := testServer(t)
			inst, _, _ := seedFakeLimaEnvironment(t, s.profile, "ORIGINAL")
			stopped := false
			s.deviceReset = deviceResetHooks{stopEnv: func() error { stopped = true; return nil }, startEnv: func(bool) error { return nil }}
			a := deviceResetArchive{ID: "aabbccddeeff0011", State: "ready", InstanceName: inst, HasInstance: true}
			dir := filepath.Join(s.deviceResetArchivesRoot(), a.ID)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			disk := filepath.Join(dir, "lima-instance")
			switch kind {
			case "empty":
				a.HasInstance = false
			case "unlisted":
				a.HasInstance = false
				if err := os.Mkdir(disk, 0700); err != nil {
					t.Fatal(err)
				}
			case "wrong type":
				if err := os.WriteFile(disk, []byte("file"), 0600); err != nil {
					t.Fatal(err)
				}
			case "invalid name":
				a.InstanceName = "../elsewhere"
				if err := os.Mkdir(disk, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := writePrivate(filepath.Join(dir, "manifest.json"), a); err != nil {
				t.Fatal(err)
			}
			if err := s.restoreDeviceArchive(a.ID); err == nil || stopped {
				t.Fatalf("bad archive touched live environment: stopped=%v err=%v", stopped, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
