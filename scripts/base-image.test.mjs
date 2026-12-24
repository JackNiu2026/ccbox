import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, mkdtempSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";

test("installer copies only a build-pinned local image", t=>{
  const dir=mkdtempSync(join(tmpdir(),"ccbox-preload-"));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  const file=join(dir,"source");
  writeFileSync(file,"sample");
  const pin=createHash("sha512").update("sample").digest("hex");
  const stage=sha=>spawnSync(process.execPath,["scripts/stage-base-image.mjs",dir,"amd64"],{
    env:{...process.env,CCBOX_PACKAGE_MODE:'legacy',CCBOX_BASE_IMAGE_FILE:file,CCBOX_BASE_IMAGE_SHA512:sha}
  }).status;
  assert.notEqual(stage(""),0);
  assert.notEqual(stage("0".repeat(128)),0);
  assert.equal(stage(pin),0);
  assert.equal(readFileSync(join(dir,"base-images/ccbox-base-debian13-amd64.qcow2"),"utf8"),"sample");
});
test("full builds require an architecture-specific disk, updates refuse embedded payloads", t=>{
  const dir=mkdtempSync(join(tmpdir(),"ccbox-modes-"));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  const file=join(dir,"ccbox-base-debian13-amd64.qcow2");
  const data=Buffer.alloc(512);
  data.writeUInt32BE(0x514649fb);
  data.writeUInt32BE(3,4);
  writeFileSync(file,data);
  const pin=createHash("sha512").update(data).digest("hex");
  function mode(flavor, source="", hash="",arch="amd64"){
    return spawnSync(process.execPath,["scripts/stage-base-image.mjs",dir,arch],{
      env:{...process.env,CCBOX_PACKAGE_MODE:flavor,CCBOX_BASE_IMAGE_FILE:source,CCBOX_BASE_IMAGE_SHA512:hash}
    }).status;
  }
  assert.notEqual(mode("full"),0);
  assert.notEqual(mode("full","",pin),0);
  assert.notEqual(mode("full",file,pin,"arm64"),0);
  assert.notEqual(mode("update",file,pin),0);
  assert.notEqual(mode("typo"),0);
  assert.equal(mode("update"),0);
  assert.equal(mode("lite"),0);
  assert.notEqual(mode("lite",file,pin),0);
  assert.equal(mode("full",file,pin),0);
  assert.notEqual(mode("lite"),0);
  assert.notEqual(mode("update"),0, "reject stale staging directory");
});
test("both CPU images keep runtime identities and Claude out of the image",()=>{
  const source=readFileSync("scripts/base-image/build.sh","utf8");
  assert.match(source,/sha512sum/);
  assert.match(source,/virt-sysprep/);
  assert.match(source,/machine-id/);
  const guest=readFileSync("scripts/base-image/provision.sh","utf8");
  assert.match(guest,/chromium-l10n/);
  for (const dependency of ["pulseaudio", "pulseaudio-utils", "rsync", "iptables", "sshfs", "dbus-user-session"]) {
    assert.ok(guest.split(/\s+/).includes(dependency), dependency);
  }
  assert.match(guest, /offline-v1/);
  assert.match(source, /sha512sum "\$base" \| tee/);
  assert.match(guest,/code-server/);
  assert.doesNotMatch(guest,/claude-code|\.ssh\/id_/);
  const setup=readFileSync("agent-vm.setup.sh","utf8");
  assert.match(setup,/cage_install_tool code-server prefetch/);
  assert.match(setup,/cage_install_tool claude/);
});

test("standalone image runners handle missing KVM and use QEMU user networking", () => {
  const workflow = readFileSync(".github/workflows/ccbox-base-images.yml", "utf8");
  assert.match(workflow, /\bpasst-/);
  assert.match(workflow, /\bisc-dhcp-client\b/);
  assert.match(workflow, /\bipxe-qemu\b/);
  assert.match(workflow, /LIBGUESTFS_BACKEND_SETTINGS=force_tcg/);
  assert.match(workflow, /qemu-efi-aarch64/);
  assert.doesNotMatch(workflow, /sudo bash scripts\/base-image/);
});
