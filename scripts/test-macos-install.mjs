// Exercise the manual macOS installation path in a disposable user directory.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import fs from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { seed, verify } from "./personal-data-fixture.mjs";

const [source, updateSource] = process.argv.slice(2);
if (updateSource && (!path.isAbsolute(updateSource) || !updateSource.endsWith(".app") || updateSource === source))
  throw Error("Provide an independent absolute host-update bundle path");
if (process.platform !== "darwin" || !source || !path.isAbsolute(source) || !source.endsWith(".app")) {
  throw new Error("Usage on macOS: node scripts/test-macos-install.mjs /absolute/path/to/CCBox.app [host-update.app]");
}
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
const qaRoot = process.env.CCBOX_QA_TMP || path.resolve("tmp/q");
await fs.mkdir(qaRoot, {recursive:true});
const root = await fs.mkdtemp(path.join(qaRoot, "ccbox-mac-"));
const qaHome = path.join(root, "user");
const manifest = path.join(root, "personal-data.json");
// The preservation fixtures contain marker bytes. Use a separate valid profile for login.
const profile = path.join(root, "runtime-profile");
const env = { ...process.env, HOME: qaHome, CCBOX_CONFIG: path.join(profile, "config.json") };
const installed = path.join(qaHome, "Applications", "Cage.app");
const mount = path.join(root, "mount");
const image = path.join(root, "manual-install.dmg");
const stage = path.join(root, "volume");
const run = (exe, args, options = {}) => execFileSync(exe, args, { encoding: "utf8", timeout: 180000, ...options });
const cli = (...args) => run(path.join(installed, "Contents/Resources/cage"), args, { env });
const hash = async file => {
  const digest = createHash("sha256");
  const handle = await fs.open(file, "r");
  for await (const chunk of handle.createReadStream()) digest.update(chunk);
  return digest.digest("hex");
};
const password = randomUUID() + "7z";
const username = "install_smoke";
const evidence = process.env.CAGE_REMOTE_QA_DIR;
let browser, mounted = false, running = false;

try {
  await seed(qaHome, manifest);
  await fs.mkdir(path.dirname(installed), { recursive: true });
  await fs.mkdir(stage);
  await fs.mkdir(mount);
  run("ditto", [source, path.join(stage, "Cage.app")]);
  run("hdiutil", ["create", "-quiet", "-volname", "Cage-Isolated-QA", "-srcfolder", stage, "-format", "UDZO", image]);
  run("hdiutil", ["attach", "-nobrowse", "-readonly", "-mountpoint", mount, image]);
  mounted = true;
  const result = {
    dmg_sha256: await hash(image),
    backend_sha256: await hash(path.join(source, "Contents/Resources/cage")),
    launcher_sha256: await hash(path.join(source, "Contents/MacOS/Cage")),
  };

  if (evidence) await fs.mkdir(evidence, { recursive: true });
  browser = await chromium.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
  const accountHash = () => hash(path.join(profile, "account.json")).catch(e => {
    if (e.code !== "ENOENT") throw e;
    return null;
  });
  let savedAccountHash;
  for (const phase of ["install", "reinstall"]) {
    if (phase === "reinstall") await fs.rm(installed, { recursive: true });
    const upgrade = phase === "reinstall" && updateSource;
    const input = upgrade || path.join(mount, "Cage.app");
    run("ditto", [input, installed]);
    if (phase === "reinstall") assert.equal(await accountHash(), savedAccountHash, "reinstall changed the account file");
    run("codesign", ["--verify", "--deep", "--strict", installed]);
    const expectedHash = await hash(path.join(input, "Contents/Resources/cage"));
    if (upgrade) assert.notEqual(expectedHash, result.backend_sha256, "update must be a separate host build");
    assert.equal(await hash(path.join(installed, "Contents/Resources/cage")), expectedHash);
    env.CCBOX_PACKAGE_MODE = upgrade ? "update" : process.env.CCBOX_PACKAGE_MODE || "";
    if (env.CCBOX_PACKAGE_MODE) cli("verify-vm-assets");
    cli("verify-web-assets");
    if (process.arch === "arm64") cli("verify-macos-guest");
    running = true;
    const entry = JSON.parse(cli("desktop", "--json"));
    assert.equal(entry.status, "ready");
    const page = await browser.newPage();
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    try {
      await page.goto(entry.url);
      const home = page.getByRole("region", {name:"工作台首页"});
      const register = page.getByRole("button", {name:"创建本地账户", exact:true});
      const unlock = page.getByRole("button", {name:"解锁 CCBox", exact:true});
      const native = page.getByRole("button", {name:"保存账密并继续", exact:true});
      await home.or(register).or(unlock).or(native).first().waitFor();
      const auth = [];
      if (await register.isVisible()) {
        assert.equal(phase, "install", "upgrade unexpectedly required registration");
        auth.push("local-password");
        await page.getByRole("checkbox", { name: /^记住我/ }).uncheck();
        await page.getByLabel("用户名", { exact: true }).fill(username);
        await page.getByLabel("设置密码", { exact: true }).fill(password);
        await page.getByLabel("确认密码", { exact: true }).fill(password);
        await register.click();
      } else if (await unlock.isVisible()) {
        assert.equal(phase, "reinstall");
        auth.push("unlock");
        await page.getByLabel("账户密码", { exact: true }).fill(password);
        await unlock.click();
      }
      await home.or(native).first().waitFor();
      if (await native.isVisible()) {
        auth.push("native-credentials");
        const field = page.getByLabel("用户名", {exact:true});
        if (await field.isEditable()) await field.fill(username);
        await page.getByLabel(/^(设置密码|当前 CCBox 密码)$/).fill(password);
        await page.getByLabel("确认密码", {exact:true}).fill(password);
        await native.click();
      }
      if (!auth.length) auth.push("trusted-local");
      await home.waitFor();
      assert.equal(await page.getByRole("navigation", { name: "主导航" }).count(), 1);
      await page.getByRole("region", { name: "工作台首页" }).waitFor();
      assert.equal(await page.locator(".cc-apps,.cc-power").count(), 0);
      if (evidence) await page.screenshot({ animations: "disabled", path: path.join(evidence, `${phase}-initialization.png`) });
      // Leave the VM stopped and keep real network credentials out of package QA.
      const account = await page.evaluate(async () => {
        const context = await (await fetch("/api/client/context")).json();
        return (await fetch("/api/account", { headers: { "X-Cage-Connection": context.connection_id } })).json();
      });
      if (auth.includes("trusted-local")) assert.ok(account.trusted_local || account.unlocked);
      else assert.equal(account.username, username);
      assert.equal(account.unlocked, true);
      const status = await page.evaluate(async () => (await fetch("/api/client/local-status")).json());
      assert.ok(status.known && status.service_running && !status.running, "installation QA must leave the VM stopped");
      assert.deepEqual(errors, []);
      result[phase] = { auth, host_update: Boolean(upgrade), backend_sha256: expectedHash, initialization_wizard: true, vm_stopped: true, preserved: await verify(qaHome, manifest) };
    } finally {
      await page.close();
    }
    cli("prepare-update", "--json");
    running = false;
    savedAccountHash = await accountHash();
  }
  await fs.rm(installed, { recursive: true });
  assert.equal(await accountHash(), savedAccountHash);
  result.uninstall = { account_preserved: true, preserved: await verify(qaHome, manifest) };
  if (evidence) await fs.writeFile(path.join(evidence, "result.json"), JSON.stringify(result, null, 2));
  console.log(JSON.stringify(result, null, 2));
} finally {
  try {
    if (running) cli("prepare-update", "--json");
  } finally {
    try {
      if (browser) await browser.close();
    } finally {
      if (mounted) run("hdiutil", ["detach", mount]);
      await fs.rm(root, { recursive: true });
    }
  }
}
