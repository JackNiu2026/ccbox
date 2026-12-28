import test from "node:test";
import assert from "node:assert/strict";
import {readFile, readdir} from "node:fs/promises";
import {spawnSync} from "node:child_process";

const file = path => readFile(new URL(path,import.meta.url),"utf8");
test("browser display status verifies the live service instead of assuming a GPU from QEMU", async () => {
  const source = await file("../../internal/workbench/browser_display.go");
  const probe = source.split("const browserDisplayProbe = `")[1].split("`")[0]
    .replace('$(cat "/proc/$pid/comm" 2>/dev/null)', '"$pid"')
    .replace('< /sys/fs/cgroup/system.slice/cage-display.service/cgroup.procs', '<<< "$services"')
    .replace('[[ ! -d /sys/module/virtio_gpu ]] && ! /sbin/modinfo virtio_gpu', 'true');
  for (const [services, expected] of [
    ["sway\nXwayland\nX0tigervnc", "gpu"], ["Xtigervnc", "driver"],
    ["sway\nXwayland", "unknown"], ["", "unknown"],
  ]) {
    const result = spawnSync("bash", ["-seu"], {encoding:"utf8", input: `services='${services}'\n${probe}`});
    assert.equal(result.status, 0, result.stderr || result.error?.message);
    assert.equal(result.stdout.trim(), expected);
  }
});

test("optional build uses the repository's QEMU and isolated SDL/Mesa", async () => {
  const script = await file("build.ps1");
  assert.match(script,/build-windows\.ps1/);
  assert.match(script,/Get-VerifiedGitArchive \$base.qemuSource/);
  assert.match(script,/display\.json/);
  const windows = await file("../build-windows.ps1");
  assert.match(windows,/CCBOX_GPU_RUNTIME/);
  const workflow = await file("../../.github/workflows/windows-build.yml");
  assert.equal(workflow.match(/scripts\/gpu-display\/ci-build.ps1/g)?.length,2);
  const collector = await file("../bundle-qemu-sources.sh");
  assert.match(collector,/CCBOX_GPU_RUNTIME/);
  const sdl = await file("qemu/0005-sdl-embedded-windows.patch");
  assert.match(sdl,/CCBOX_DISPLAY_ID/);
  assert.match(sdl,/ccbox-%s-%d/);
  const patches = await readdir(new URL("qemu/",import.meta.url));
  assert.ok(patches.includes("0009-win32-hostmem-background.patch"));
  assert.ok(patches.includes("0010-whpx-retry-remapped-ram.patch"));
  assert.ok(patches.includes("0011-whpx-populate-blob.patch"));
  assert.match(await file("virglrenderer/0003-vrend-win32-measured-map-cache.patch"),/VIRGL_WIN32_MEASURE_MAP_CACHE/);
  const flags = await file("runtime.sh");
  assert.match(flags,/--enable-opengl --enable-virglrenderer --enable-sdl/);
  assert.doesNotMatch(flags,/--disable-whpx/);
});
test("only a new GPU template requests packages and an unavailable mirror retains VNC", async () => {
  const packages = (await file("debian-packages.txt")).trim();
  assert.match(packages, /^[a-z0-9-]+( [a-z0-9-]+)*$/);
  const script = (await file("provision.sh"))
    .replace("@CCBOX_GPU_PACKAGES@", packages)
    .replace(". /etc/os-release", "ID=debian VERSION_ID=13")
    .replace("$(uname -m)", "x86_64")
    .replaceAll("/sys/firmware/qemu_fw_cfg", "$fixture")
    .replace("/usr/local/share/ccbox/offline-v1", "$offline")
    .replace("/etc/claude-cage/components.json", "$manifest")
    .replace("/etc/claude-cage/components.updating", "$pending");
  const run = flags => {
    const result = spawnSync("bash", ["-seu"], {encoding:"utf8", input:`
fixture=. offline=./absent manifest=./absent pending=./absent
sudo(){ exit 90; }
ccbox_wait_package(){ echo "$*"; return 100; }
modinfo(){ return 1; }
${flags}
${script.replace("$fixture/by_name/opt/org.ccbox/display/raw","$device")}
`});
    assert.equal(result.status, 0, result.stderr || result.error?.message);
    return result;
  };
  for (const config of ["device=./absent","device=. offline=.","device=. manifest=.","device=. pending=."]) {
    assert.equal(run(config).stdout,"");
  }
  const cloud = run("device=.");
  assert.ok(cloud.stdout.includes(packages + " linux-image-amd64"));
  assert.match(cloud.stderr, /retaining VNC/);
  assert.doesNotMatch(run("device=.; modinfo(){ return 0; }").stdout, /linux-image/);
  assert.match(await file("../base-image/build.sh"), /scripts\/gpu-display\/debian-packages\.txt:/);
  assert.match(await file("../base-image/provision.sh"), /linux-image-amd64 "\$\{graphics\[@\]\}"/);
});
test("guest opt-in cannot modify package inventory, kernel, credentials or existing units",async()=>{
  const script = await file("maintain.sh");
  assert.doesNotMatch(script,/apt-get|update-grub|dpkg -i|usermod|systemctl (restart|stop|disable)|rm -rf|\.vnc\/passwd\s*>/);
  const guest = await file("../../internal/cage/guest-services.sh");
  const original = script.match(/^original="(.+)"$/m)[1].replace("$home","/home/cage-browser");
  assert.ok(guest.includes("ExecStart="+original+"\n"));
  assert.ok(script.includes("ExecStart="+original.replace("/usr/bin/Xtigervnc","$lib/display").replace("/home/cage-browser","$home")+"\n"));
  assert.match(script,/ccbox-gpu-id/);
  assert.match(script,/systemctl daemon-reload/);
  assert.match(script,/cage-display.service.d/);
});
