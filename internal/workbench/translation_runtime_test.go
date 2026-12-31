package workbench

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func TestTranslationResume(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("requires bash")
	}
	script := resumeWithTranslation(cage.DefaultConfig().ResumeScript())
	if len(script) > 26000 || strings.Contains(script, "systemctl restart") || strings.Contains(script, "update-components") {
		t.Fatal("resume must stay lightweight and preserve active sessions")
	}
	cmd := exec.Command(bash, "-n")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, tc := range []struct{ active, status, want string }{
		{"0", "0", "resume"},
		{"1", "0", "plugin resume"},
		{"1", "1", "plugin resume"},
	} {
		mock := "systemctl() { return " + tc.active + "; }\nsudo() { printf 'plugin '; return " + tc.status + "; }\n"
		cmd := exec.Command(bash, "-c", mock+resumeWithTranslation("set -eu\nprintf resume"))
		if out, err := cmd.Output(); err != nil || string(out) != tc.want {
			t.Fatalf("%+v: %v %s", tc, err, out)
		}
	}
}
