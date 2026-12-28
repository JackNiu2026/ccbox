#!/bin/bash
# NoCloud payload for TestDebianRuntimeE2E. Never run this on a host.
set -Eeuo pipefail
[[ $0 == /var/lib/cloud/instances/*/scripts/* || $0 == /var/lib/cloud/instance/scripts/* ]] || exit 2
[[ $(cat /var/lib/cloud/data/instance-id) == ccbox-runtime-qa ]] || exit 2
exec >/dev/ttyS1 2>&1
finish() {
  local status=$?
  trap - EXIT
  set +e
  if ((status)); then
    systemctl show -p ActiveState -p Result cage-editor.service cage-editor-forward.service cage-editor.socket
  fi
  echo "CCBOX_QA_EXIT=$status"
  sync
  systemctl poweroff --no-block
}
trap finish EXIT
trap 'echo "QA_ERROR_LINE=$LINENO"' ERR
echo "CCBOX_QA_BEGIN $(uname -r)"
mkdir /mnt/qa
mount -o ro /dev/disk/by-label/cidata /mnt/qa
cd /mnt/qa
useradd -m -s /bin/bash cage
install -d -o cage -g cage /home/cage/qa /home/cage/run-tmp
export TMPDIR=/home/cage/run-tmp
cp *.test guest-wait-services.py display.py display_test.py /home/cage/qa/
chmod 755 /home/cage/qa/*.test
(
  cd /home/cage/qa
  runuser -u cage -- python3 -B display_test.py -v
  runuser -u cage -- ./cage.test -test.v -test.run '^Test(GuestManifestInterruptedStartThenRetryPublishesManifest|GuestStartRecoversFromTruncatedGuestFiles|GuestReadinessBudgetAndStage|EditorSocketActivation|InputStopWaitsOnlyForLiveApp)$'
  runuser -u cage -- ./workbench.test -test.v -test.run '^Test(BrowserAssistRevocationOverSSH|ClaudeTerminalRunsSavedCommandOnceAndReturnsToShell|ManagedTerminalPreservesTheSelectedProfileInTheGuestShell|DefaultClaudeProbeUsesRegularLoginEnvironment)$'
)

# Take a real frontend lock. The tested code must wait for its release.
source ./apt-wait.sh
python3 - <<'PY' &
import time, fcntl, pathlib
with open('/var/lib/dpkg/lock-frontend', 'a') as f:
    fcntl.lockf(f, fcntl.LOCK_EX)
    pathlib.Path('/run/qa-lock').touch()
    time.sleep(5)
PY
owner=$!
until test -f /run/qa-lock; do kill -0 "$owner"; sleep 0.1; done
ccbox_wait_package env LC_ALL=C apt-get -o DPkg::Lock::Timeout=0 --no-download -y install apt
wait "$owner"
test "$ccbox_lock_spent" -gt 0
echo "CCBOX_QA_APT_WAITED=$ccbox_lock_spent"

# Interrupt only our own test package in this disposable VM. Replaying dpkg's
# journal must finish its postinst without touching any unrelated service.
mkdir -p /run/fixture/DEBIAN
cat >/run/fixture/DEBIAN/control <<'CTL'
Package: ccbox-qa
Version: 1
Architecture: all
Maintainer: QA <qa@example.test>
Description: CCBox package recovery fixture
CTL
cat >/run/fixture/DEBIAN/postinst <<'POST'
#!/bin/sh
set -eu
if ! test -f /run/first-configure; then
  touch /run/first-configure
  exec sleep 60
fi
touch /run/recovered
POST
chmod 755 /run/fixture/DEBIAN/postinst
dpkg-deb --build /run/fixture /run/ccbox-qa.deb
python3 - <<'PY'
import os, pathlib, signal, subprocess, time
with subprocess.Popen(['dpkg', '-i', '/run/ccbox-qa.deb'], start_new_session=True) as p:
    for _ in range(300):
        if pathlib.Path('/run/first-configure').exists():
            os.killpg(p.pid, signal.SIGKILL)
            break
        if p.poll() is not None:
            raise SystemExit('unexpected dpkg exit')
        time.sleep(0.1)
    else:
        raise SystemExit('fixture never reached postinst')
PY
test ! -e /run/recovered
sh ./recover.sh
test -f /run/recovered
test "$(dpkg-query -W -f='${Status}' ccbox-qa)" = "install ok installed"
echo CCBOX_QA_DPKG_RECOVERED

dpkg-deb -x editor.deb /
install -m755 log-run /usr/local/bin/cage-log-run
mkdir -p /etc/claude-cage
touch /etc/claude-cage/environment
runuser -u cage -- bash -eu ./credentials.sh
echo /home/cage > /home/cage/.config/claude-cage/editor-workspace
source ./guest-units.sh
source ./editor.sh
ccbox_reload_units
systemctl start cage-editor.socket
if systemctl is-active --quiet cage-editor.service; then exit 20; fi
echo CCBOX_QA_EDITOR_LAZY
checkpair(){
  curl --noproxy '*' -fsS --max-time 30 http://127.0.0.1:18080/healthz > /run/qa-one &
  local first=$!
  curl --noproxy '*' -fsS --max-time 30 http://127.0.0.1:18080/healthz > /run/qa-two &
  local second=$!
  wait "$first"
  wait "$second"
  grep -q status /run/qa-one
  grep -q status /run/qa-two
  for unit in cage-editor.service cage-editor-forward.service cage-editor.socket; do
    systemctl is-active --quiet "$unit"
  done
  test "$(systemctl show --property=NRestarts --value cage-editor.service)" = 0
  python3 - <<'PY'
import http.client, pathlib, urllib.parse
cfg = pathlib.Path('/home/cage/.config/claude-cage/code-server.yaml').read_text()
password = next(line.split(': ', 1)[1] for line in cfg.splitlines() if line.startswith('password: '))
conn = http.client.HTTPConnection("127.0.0.1", 18080, timeout=15)
conn.request("POST", "/login", urllib.parse.urlencode(dict(password=password)),
             {"Content-Type": "application/x-www-form-urlencoded"})
reply = conn.getresponse()
if reply.status not in (302, 303) or not reply.getheader("Set-Cookie"):
    raise SystemExit(f"login failed: HTTP {reply.status}")
conn.close()
PY
}
checkpair
echo CCBOX_QA_EDITOR_FIRST_OK
systemctl stop cage-editor.socket cage-editor.service
systemctl start cage-editor.socket
checkpair
echo CCBOX_QA_EDITOR_RESTART_OK
systemctl stop cage-editor.socket cage-editor.service
