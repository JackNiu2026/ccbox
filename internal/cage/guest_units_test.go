package cage

import (
	"os/exec"
	"strings"
	"testing"
)

func TestUnitReloadCoalescesAndRecovers(t *testing.T) {
	script := DefaultConfig().SetupScript()
	_, helper, ok := strings.Cut(script, "# BEGIN CCBox unit helpers")
	if !ok {
		t.Fatal("missing service helpers")
	}
	helper, _, ok = strings.Cut(helper, "# END CCBox unit helpers")
	if !ok {
		t.Fatal("unterminated helpers")
	}
	helper = strings.NewReplacer("/etc/systemd/system/", "./", "/run/ccbox-units-synced", "./synced").Replace(helper)
	cmd := exec.Command("bash", "-seu")
	cmd.Dir = t.TempDir()
	cmd.Stdin = strings.NewReader(`
sudo(){ "$@"; }
systemctl(){
 case $1 in
  show) printf '%s\n\n%s\n' "$state" "$state";;
  daemon-reload) echo reload; test "$state" != error ;;
  *) exit 90 ;;
 esac
}
apply(){
` + helper + `
 ccbox_unit cage-a.service <<< "$1"
 ccbox_unit cage-b.socket <<< "$1"
 ccbox_reload_units
}
state=no
apply initial
test -f synced
apply initial
apply changed
test "$(cat cage-a.service)" = changed
state=error
if apply interrupted; then exit 2; fi
test ! -f synced
state=no
apply interrupted
apply interrupted
state=yes
apply interrupted
state=unknown
apply interrupted
`)
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != strings.Repeat("reload\n", 6) {
		t.Fatalf("%v: %s", err, out)
	}
	for _, s := range []string{script, DefaultConfig().StartScript()} {
		if strings.Count(s, "\nccbox_reload_units\n") != 1 || strings.Contains(s, "\nsudo systemctl daemon-reload\n") || strings.Index(s, "\nccbox_reload_units\n") < strings.Index(s, "ccbox_unit cage-webvnc.service") {
			t.Fatal("activate only after installing all services")
		}
	}
}
