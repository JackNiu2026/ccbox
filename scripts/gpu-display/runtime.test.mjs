import test from "node:test";
import assert from "node:assert/strict";
import {readFile, readdir} from "node:fs/promises";

const file = path => readFile(new URL(path,import.meta.url),"utf8");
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
