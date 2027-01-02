import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { selectMedia } from "./ci-desktop-media.mjs";
test("installer inputs cannot silently use a different architecture, artifact or URL", () => {
  const a="1".repeat(128), b="2".repeat(128), media=`123:${a}:${b}`;
  assert.deepEqual(selectMedia("amd64",""),{mode:"update"});
  for(const arch of ["amd64","arm64"]) assert.deepEqual(selectMedia(arch,"lite"),{mode:"lite"});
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
  assert.ok(win.includes("CCBOX_PACKAGE_MODE -in @('full', 'lite')"));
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

test("public desktop packages default to bundled setup, with updates kept separate", () => {
  const workflow = name => read(".github/workflows/" + name + ".yml");
  const release = workflow("release-platforms");
  for (const file of [release,workflow("ci")]) {
    assert.match(file, /update_only:\n +description:.*\n +type: boolean\n +default: false/);
    assert.doesNotMatch(file,/inputs\.offline_media|unsigned_full|full_dmg|boot-offline/);
    assert.equal(file.split("offline_media: ${{ !inputs.update_only && 'lite' || '' }}").length,5);
  }
  for (const platform of ["windows","linux","macos","macos-intel"]) {
    const call = release.split("\n  " + platform + ":\n")[1].split(/\n  [a-z-]+:\n/)[0];
    assert.ok(call.includes("release: true"));
  }
  for (const [os, step, arch] of [
    ["windows","Build, sign, test and install the release candidate","amd64"],
    ["linux","Build Linux application and package","amd64"],
    ["macos","Build the release app and verify the single-app ZIP","${{ inputs.architecture }}"]
  ]) {
    const [before,after] = workflow(os+"-build").split("- name: "+step);
    const media = before.slice(before.lastIndexOf("- uses: ./.github/actions/desktop-media"));
    assert.ok(media.includes("inputs.offline_media != ''"));
    assert.ok(media.includes("arch: "+arch));
    assert.ok(media.includes("id: media"));
    for (const [key, field] of [["PACKAGE_MODE","mode"],["BASE_IMAGE_FILE","image"],["BASE_IMAGE_SHA512","pin"]]) {
      assert.ok(after.split("\n        run:")[0].includes("CCBOX_"+key+": ${{ steps.media.outputs."+field+" }}"));
    }
  }
});

test("signing inputs cannot trigger a Windows or Linux signature", () => {
  const flow = read(".github/workflows/release-platforms.yml");
  assert.ok(flow.includes("unsigned_preview: ${{ inputs.unsigned_preview || inputs.signing_inputs_only }}"));
  assert.ok(flow.split("  sign-linux:")[1].split("runs-on:")[0].includes("!inputs.signing_inputs_only"));
});

test("Linux signing stays mandatory and website assembly rejects offline packages", () => {
  const release = read(".github/workflows/release-platforms.yml");
  assert.match(release, /if: .*needs.linux.result == 'success'/);
  assert.match(release, /artifact_name: candidate-linux/);
  assert.match(read(".github/workflows/website-release.yml"), /Unsupported desktop package mode/);
  const pack = read("scripts/package-macos.sh");
  assert.match(pack, /--unsigned-full-dmg\)/);
  assert.ok(pack.indexOf("macos-signing-zip.sh") < pack.indexOf("hdiutil create"));
  assert.match(read("scripts/verify-macos-release.sh"), /verify-vm-assets/);
  assert.match(read("scripts/test-linux-install.sh"), /verify-vm-assets/);
});

test("Windows setup and removal use Simplified Chinese and a Unicode license", () => {
  const nsis = read("packaging/windows/CCBox.nsi");
  assert.deepEqual(nsis.match(/^!insertmacro MUI_LANGUAGE .*$/gm), ['!insertmacro MUI_LANGUAGE "SimpChinese"']);
  assert.match(nsis, /^!insertmacro MUI_PAGE_LICENSE "License-SimpChinese.txt"$/m);
  const license = read("packaging/windows/License-SimpChinese.txt");
  assert.ok(license.startsWith("\uFEFFCCBox 专有商业软件许可协议"));
  assert.ok(license.includes(read("LICENSE").split("一、适用范围")[1].split("English summary")[0].trimEnd()));
  assert.ok(license.endsWith("MIT License\n" + read("LICENSE").split("\nMIT License\n").at(-1).trimEnd() + "\n"));
  assert.doesNotMatch(nsis, /LANG_ENGLISH|MUI_LANGDLL_DISPLAY|Keep my Debian|Uninstall cancelled/);
  assert.match(nsis, /保留我的 Debian 环境（推荐）/);
  assert.match(read("internal/cage/uninstall_windows.go"), /永久删除此 CCBox Debian 环境/);
  for (const line of nsis.match(/^LangString .+$/gm)) {
    assert.match(line, /LANG_SIMPCHINESE.*[\u4e00-\u9fff]/);
  }
  assert.match(nsis, /SetDetailsPrint listonly[\s\S]*File \/r[\s\S]*SetDetailsPrint both/);
});

test("only an interactive Windows uninstall can request Debian removal", () => {
  const nsis = read("packaging/windows/CCBox.nsi");
  assert.match(nsis, /NSD_SetState\} \$KeepEnvironmentControl \$\{BST_CHECKED\}/);
  assert.match(nsis, /Function un\.onInit\s+StrCpy \$KeepEnvironment \$\{BST_CHECKED\}/);
  const uninstall = nsis.slice(nsis.indexOf('Section "Uninstall"'));
  assert.equal(nsis.split(" uninstall-debian").length, 2);
  assert.match(uninstall, /\$\{IfNot\} \$\{Silent\}\s+\$\{AndIf\} \$KeepEnvironment == \$\{BST_UNCHECKED\}\s+!insertmacro [^\n]+\s+nsExec::ExecToStack [^\n]* uninstall-debian/);
  assert.ok(uninstall.indexOf(" uninstall-debian") < uninstall.indexOf("-Operation uninstall"));
  assert.match(read("internal/cage/uninstall_windows.go"), /MB_YESNO.*MB_DEFBUTTON2/);
});

test("Windows Lite prepares WebView2 before replacing application files", () => {
  const installer = read("packaging/windows/CCBox.nsi");
  const setup = installer.indexOf('"$StageDir\\CCBox.exe" --setup-webview2 $LANGUAGE $1');
  assert.ok(setup > installer.indexOf("!ifdef CCBOX_LITE_INSTALL"));
  assert.ok(setup < installer.indexOf('InstallPhase "preparing_file_transaction"'));
  assert.match(installer.slice(setup, installer.indexOf("!ifdef CCBOX_LIGHT_UPDATE", setup)),
    /RMDir \/r "\$StageDir"[\s\S]*Abort "\$\(CageWebViewFailed\)"/);
  const build = read("scripts/build-windows.ps1");
  assert.match(build, /CCBoxLite=\$\(\$env:CCBOX_PACKAGE_MODE -eq 'lite'\)/);
  assert.match(build, /CCBOX_PACKAGE_MODE -notin @\('update', 'lite'\)[^{]*\{\s*\$webviewArchive/);
  const pin = JSON.parse(read("packaging/windows/dependencies.json")).webview2;
  assert.equal(pin.algorithm, "SHA256");
  assert.equal(new URL(pin.url).pathname.split("/").at(-1), pin.file);
  assert.match(pin.hash, /^[0-9a-f]{64}$/);
  assert.ok(pin.size > 0);
});

test("cross-package CI exercises first install then host update on disposable runners", () => {
  for (const file of ["scripts/ci-windows-build.ps1","scripts/test-windows-install.ps1"]) {
    assert.match(read(file), /CCBOX_PACKAGE_MODE -(?:not)?in @\('full', 'lite'\)/);
  }
  assert.match(read("scripts/package-windows.ps1"), /Get-WindowsPackagePaths/);
  assert.match(read("scripts/build-windows.ps1"), /Get-WindowsPackagePaths/);
  assert.match(read("scripts/test-linux-install.sh"), /dpkg -i "\$update"/);
  assert.match(read("scripts/test-macos-install.mjs"), /updateSource/);
  assert.match(read(".github/workflows/windows-build.yml"), /CCBOX_QA_VERIFY_MEDIA:/);
});
