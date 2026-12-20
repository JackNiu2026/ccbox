package workbench

import (
	"github.com/sylvinus/agent-vm/internal/cage"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestControllerDetectsLiveDriverWithoutProfile(t *testing.T) {
	for _, name := range []string{"ha.pid", "qemu.pid"} {
		profile := t.TempDir()
		dir := filepath.Join(profile, "state", "lima", "base-building")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			t.Fatal(err)
		}
		live, err := cage.InstanceRunning(dir)
		if err != nil || !live {
			t.Fatal(live, err)
		}
		running, err := controllerVMState(profile)
		t.Logf("%s stopCheck=%v controllerCheck=%v err=%v", name, live, running, err)
		if err != nil || !running {
			t.Errorf("controller ignores live %s without profile record", name)
		}
	}
}
