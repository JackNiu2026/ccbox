import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { selectMedia } from "./ci-desktop-media.mjs";
test("installer inputs cannot silently use a different architecture, artifact or URL", () => {
  const a="1".repeat(128), b="2".repeat(128), media=`123:${a}:${b}`;
  assert.deepEqual(selectMedia("amd64",""),{mode:"update"});
  assert.equal(selectMedia("amd64",media).pin,a);
  assert.equal(selectMedia("arm64",media).pin,b);
  for(const bad of [media+"\n",a,"https://example.org",`1:${a}:${a}`]) assert.throws(()=>selectMedia("amd64",bad));
});
const read = name => readFileSync(name, "utf8").replaceAll("\r", "");
const setup = read("agent-vm.setup.sh");
test("offline editor schema generation includes its relative URL resolver", () => {
  const script = read("scripts/base-image/build.sh");
  for (const name of ["schema_url_resolve", "code_server_schemas"]) {
    assert.ok(script.includes("^" + name + "() {"), "missing " + name);
    assert.ok(setup.includes("\n" + name + "() {\n"));
  }
});
test("full media has a separate size budget and updates retain the original ceilings", () => {
  const win=read("scripts/package-windows.ps1"), mac=read("scripts/macos-signing-zip.sh");
  assert.match(win,/CCBOX_PACKAGE_MODE -eq 'full'/);
  assert.match(win,/512MB/);
  assert.match(mac,/CCBOX_PACKAGE_MODE/);
  assert.match(mac,/1_000_000_000/);
  assert.match(read("packaging/windows/CCBox.nsi"),/CCBOX_LIGHT_UPDATE/);
});
test("the guest service bootstrap skips package manager calls on verified media", () => {
  assert.match(read("internal/cage/guest.go"),/offline-v1/);
});
test("only a complete offline guest can defer the optional CLI", () => {
  assert.match(setup, /offline-v1/);
  assert.match(setup, /claude-pending/);
  assert.match(setup, /editor\.json/);
  assert.match(setup, /CAGE_MISE_ARM64_SHA256/);
  assert.match(read("internal/cage/debian-mirrors.sh"), /offline-v1/);
});
test("preloaded setup verifies packages locally with no APT requests", t => {
  if (process.platform === "win32") return t.skip("exercised on Linux and Mac");
  const shell = setup.slice(setup.indexOf("apt_get() {"), setup.indexOf("\n}", setup.indexOf("apt_get() {")) + 2);
  const run = command => spawnSync("bash", ["-c", shell + `
    sudo(){ exit 51; }
    dpkg-query(){ if [[ "$*" == *missing* ]]; then return 1; fi; printf 'install ok installed'; }
    ccbox_offline=1
    ` + command], { encoding: "utf8" });
  assert.equal(run("apt_get update && apt_get install -y --no-install-recommends git").status, 0);
  assert.notEqual(run("apt_get install -y missing").status, 0);
  assert.equal(run("ccbox_offline=0; apt_get update").status, 51);
});
