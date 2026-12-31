import test from "node:test";
import assert from "node:assert/strict";
import { statSync, copyFileSync, mkdirSync, readdirSync, readFileSync, mkdtempSync, writeFileSync, rmSync } from "node:fs";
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
  assert.notEqual(spawnSync(process.execPath,["scripts/stage-base-image.mjs",dir,"amd64"],{env:{...process.env,CCBOX_PACKAGE_MODE:"lite",CCBOX_DEBIAN_IMAGE:file}}).status,0,"never package unverified media");
  assert.notEqual(mode("lite",file,pin),0);
  assert.equal(mode("full",file,pin),0);
  assert.notEqual(mode("lite"),0);
  assert.notEqual(mode("update"),0, "reject stale staging directory");
});
test("first installers use the matching Debian pin and host updates never stage the disk", t => {
  const dir = mkdtempSync(join(tmpdir(), "ccbox-debian-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const template = join(dir, "third_party/lima/templates/_images");
  mkdirSync(template, { recursive: true });
  mkdirSync(join(dir, "scripts"));
  const script = join(dir, "scripts/stage-base-image.mjs");
  copyFileSync("scripts/stage-base-image.mjs", script);
  const definitions = [];
  const media = {};
  for (const [cpu, arch] of [["amd64", "x86_64"], ["arm64", "aarch64"]]) {
    const data = Buffer.alloc(512);
    data.writeUInt32BE(0x514649fb);
    data.writeUInt32BE(3, 4);
    data.write(cpu, 120);
    const sha = createHash("sha512").update(data).digest("hex");
    media[cpu] = join(dir, cpu + ".qcow2");
    writeFileSync(media[cpu], data, {mode: 0o600});
    definitions.push("- arch: '" + arch + "'\n  location: " + 'https://cloud.debian.org/images/cloud/trixie/test/debian-13-genericcloud-' + cpu +
      '-test.qcow2\n  digest: "sha512:' + sha + '"');
  }
  writeFileSync(join(template, "debian-13.yaml"), "images:\n" + definitions.join("\n"));
  const stage = (mode, cpu, source, target) => spawnSync(process.execPath, [script, target, cpu], {
    encoding: "utf8", env: { ...process.env, CCBOX_PACKAGE_MODE: mode, CCBOX_DEBIAN_IMAGE: source, CCBOX_DEBIAN_CACHE: join(dir, "cache"),
      CCBOX_BASE_IMAGE_FILE: "", CCBOX_BASE_IMAGE_SHA512: "" }
  });
  for (const cpu of Object.keys(media)) {
    const target = join(dir, cpu);
    const other = cpu === "amd64" ? "arm64" : "amd64";
    const wrong = stage("lite", cpu, media[other], target);
    assert.match(wrong.stderr, /digest mismatch/);

    assert.deepEqual(readdirSync(target), []);
    const first = stage("lite", cpu, media[cpu], target);
    assert.equal(first.status, 0, first.stderr);
    assert.notEqual(stage("lite", cpu, media[cpu], target).status, 0, "keep existing artifact");
    const cached = stage("lite", cpu, "", join(dir, "cache-hit-" + cpu));
    assert.equal(cached.status, 0, cached.stderr);
    if (process.platform !== "win32") {
      for (const root of [target, join(dir, "cache-hit-" + cpu)]) {
        const images = join(root, "base-images");
        assert.equal(statSync(images).mode & 0o777, 0o755, "all installed users can enter the media directory");
        assert.equal(statSync(join(images, "ccbox-base-debian13-" + cpu + ".qcow2")).mode & 0o777, 0o644);
      }
      assert.equal(statSync(media[cpu]).mode & 0o777, 0o600, "source permissions are unchanged");
    }
    assert.deepEqual(readFileSync(join(target, "base-images/ccbox-base-debian13-" + cpu + ".qcow2")), readFileSync(media[cpu]));
    assert.notEqual(stage("update", cpu, media[cpu], target).status, 0);
    const clean = join(dir, "update-" + cpu);
    mkdirSync(clean);
    assert.equal(stage("update", cpu, media[cpu], clean).status, 0);
    assert.deepEqual(readdirSync(clean), []);
  }
  writeFileSync(join(template, "debian-13.yaml"), "images:\n" + definitions[1].replace("aarch64", "x86_64"));
  assert.match(stage("lite", "amd64", media.arm64, join(dir, "bad-arch")).stderr, /Unexpected Debian image/);
});
test("whole package rejects additional, relocated and disguised images", async t => {
  const {verifyPackageMedia} = await import("./verify-package-media.mjs");
  const dir = mkdtempSync(join(tmpdir(),"package-tree-"));
  t.after(() => rmSync(dir,{recursive:true,force:true}));
  const verify = mode => verifyPackageMedia(dir, "resources", "amd64", mode);
  await verify("update");
  await assert.rejects(verify("lite"), /Missing/);
  mkdirSync(join(dir, "resources/base-images"), {recursive:true});
  const data = Buffer.from("514649fb", "hex");
  writeFileSync(join(dir,"resources/base-images/ccbox-base-debian13-amd64.qcow2"),data);
  await verify("lite");
  await assert.rejects(verify("update"), /Unexpected/);
  for (const name of ["extra.qcow2","other.DAT"]) {
    const file = join(dir,name);
    writeFileSync(file,data);
    await assert.rejects(verify("lite"), /Unexpected/);
    rmSync(file);
  }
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
