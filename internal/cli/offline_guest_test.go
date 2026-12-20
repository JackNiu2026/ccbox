package cli

import (
	"os"
	"path/filepath"
	"testing"

	agentvm "github.com/sylvinus/agent-vm"
	"github.com/sylvinus/agent-vm/internal/cage"
)

// Emit exactly the scripts used by setup/up for the disposable, NIC-less
// image test. Never execute them on the build host or touch a user profile.
func TestOfflineGuestScripts(t *testing.T) {
	dir := os.Getenv("CCBOX_OFFLINE_TEST_DIR")
	if dir == "" {
		t.Skip("only for the isolated image boot test")
	}
	t.Setenv(cage.ConfigEnv, filepath.Join(dir, "config.json"))
	in := install{}
	in.set("node", "python", "chromium", "gh", "claude", "code-server")
	cfg := cage.DefaultConfig()
	for name, body := range map[string]string{
		"tools":    cageInstallEnv() + in.exports() + agentvm.SetupScript,
		"services": cfg.SetupScript(),
		"start":    cfg.StartScript(),
	} {
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.WriteString(body); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
