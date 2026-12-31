import assert from "node:assert/strict";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { createRequire } from "node:module";

const run = promisify(execFile);
const target = process.argv[2];
assert.ok(path.isAbsolute(target || ""), "supply an absolute Cage.app or full CCBox helper path");
const packaged = target.endsWith(".app");
const cage = packaged ? path.join(target, "Contents/Resources/cage") : target;
const evidence = process.env.CAGE_REMOTE_QA_DIR;
if (evidence) await fs.mkdir(evidence, { recursive: true });
if (process.env.CCBOX_QA_TMP) await fs.mkdir(process.env.CCBOX_QA_TMP, {recursive:true});
// Only the disposable Windows upgrade harness passes a shared QA identifier.
// The runner owns cleanup of this profile, which must survive two process exits.
const [phase, key] = process.argv.slice(3);
const resume = phase === "reopen" || phase === "after-update";
if (phase) {
  assert.ok(process.env.GITHUB_ACTIONS === "true" && process.env.CCBOX_QA_TMP && /^(prepare|reopen|after-update)$/.test(phase));
  assert.match(key, /^[a-f0-9]{32}$/);
}
const root = phase ? path.join(process.env.CCBOX_QA_TMP, "handoff-" + key)
  : await fs.mkdtemp(path.join(process.env.CCBOX_QA_TMP || os.tmpdir(), "cage-packaged-"));
if (phase && !resume) await fs.mkdir(root);
const home=path.join(root,"home");
if (!resume) await fs.mkdir(home);
const env={...process.env,HOME:home,USERPROFILE:home,LOCALAPPDATA:path.join(home,"AppData","Local"),APPDATA:path.join(home,"AppData","Roaming"),XDG_CONFIG_HOME:path.join(home,".config"),CCBOX_CONFIG:path.join(root,"profile","config.json")};
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
let browser;
async function verifyResume(page) {
  const route = page.getByRole("heading", {name:"配置网络线路", exact:true});
  const configure = page.getByRole("button", {name:"配置网络线路", exact:true});
  await route.or(configure).first().waitFor();
  if (await configure.isVisible()) await configure.click();
  await route.waitFor();
  await page.getByLabel("订阅链接", {exact:true}).waitFor();
  const status = await page.evaluate(async () => (await fetch("/api/client/local-status")).json());
  assert.ok(status.known && status.service_running && !status.running);
  if (evidence) await page.screenshot({path:path.join(evidence, phase + "-network.png")});
  const report = {phase, networkConfiguration:"retained", guestBoot:"skipped"};
  if (evidence) await fs.writeFile(path.join(evidence, phase + ".json"), JSON.stringify(report));
  if (process.env.GITHUB_STEP_SUMMARY) await fs.appendFile(process.env.GITHUB_STEP_SUMMARY, JSON.stringify(report) + "\n");
}
try {
  const { stdout } = await run(cage, ["desktop", "--json"], { env });
  const entry = JSON.parse(stdout);
  assert.equal(entry.status, "ready");
  assert.equal(entry.controller.version, (await fs.readFile(new URL("../../VERSION", import.meta.url), "utf8")).trim());
  browser = await chromium.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto(entry.url);
  if (resume) {
    await verifyResume(page);
    assert.deepEqual(errors, []);
  } else {
    const lite = process.env.CCBOX_PACKAGE_MODE === "lite";
    await page.getByRole("heading",{name:lite ? "欢迎使用 CCBox" : "准备启动 CCBox"}).waitFor();
    if (process.env.CCBOX_PACKAGE_MODE === "full") await page.getByRole("checkbox",{name:/Claude Code/}).waitFor();
    assert.equal(await page.getByRole("heading",{name:"注册 CCBox 账户"}).count(),0);
    const initial = await page.evaluate(async () => (await fetch("/api/client/local-status")).json());
    assert.ok(initial.known && initial.service_running && !initial.running, "opening the local home must not boot the VM");
    assert.equal(await page.getByRole("heading",{name:"选择工作环境"}).count(),0);
    if (lite) {
      await page.getByText("已内置系统镜像", {exact:true}).waitFor();
      await page.locator(".virtualization-ready,.virtualization-notice").first().waitFor();
    }
    if (evidence) await page.screenshot({ path:path.join(evidence,"desktop-first-open.png") });
    assert.equal(new URL(page.url()).hash, "", "launch ticket was not removed");
    if (!lite) await page.getByRole("button",{name:"更改环境设置",exact:true}).click();
    await page.getByRole("heading", { name: lite ? "欢迎使用 CCBox" : "快速设置 CCBox", exact: true }).waitFor();
    const nav = page.getByRole("navigation", {name:"主导航"});
    assert.equal(await nav.count(), 1, "installation must stay inside the workbench");
    await page.getByRole("button",{name:"只连接 SSH 主机",exact:true}).click();
    await page.getByRole("complementary",{name:"SSH 主机"}).waitFor();
    if (evidence) await page.screenshot({ path:path.join(evidence,"local-ssh-sidebar.png") });
    await page.getByRole("button",{name:"返回工作台侧栏"}).click();
    const verifyMedia = lite && process.env.CCBOX_QA_VERIFY_MEDIA === "1";
    if (!lite || verifyMedia) {
      const storage = page.getByLabel("存储目录",{exact:true});
      await storage.fill(path.join(root,"qa-disk"));
    }
    if (lite) {
      await page.getByRole("button",{name:"开始安装",exact:true}).waitFor();
      assert.equal(await page.getByLabel("订阅链接").count(),0);
      if (verifyMedia) {
        const start = page.getByRole("button",{name:"开始安装",exact:true});
        assert.ok(await start.isEnabled(), "Test host must have virtualization available");
        await start.click();
        const network = page.getByRole("heading",{name:"配置网络线路",exact:true});
        await network.or(page.getByRole("alert")).first().waitFor({timeout:60000});
        if (!await network.isVisible()) throw Error(await page.getByRole("alert").first().innerText());
        await page.getByLabel("订阅链接",{exact:true}).waitFor();
        const stopped = await page.evaluate(async () => (await fetch("/api/client/local-status")).json());
        assert.ok(!stopped.running);
        if (evidence) await page.screenshot({path:path.join(evidence,"network-ready.png")});
        const report = {mediaCopy:"passed", networkConfiguration:"reached", guestBoot:"skipped"};
        if (evidence) await fs.writeFile(path.join(evidence,"media-check.json"), JSON.stringify(report));
        if (process.env.GITHUB_STEP_SUMMARY) await fs.appendFile(process.env.GITHUB_STEP_SUMMARY, JSON.stringify(report) + "\n");
      }
    } else {
      await page.getByRole("button", { name: "保存并继续", exact: true }).click();
      await page.locator(".cc-install-card").getByRole("heading",{name:"配置网络线路",exact:true}).waitFor();
      assert.equal(await page.getByRole("button",{name:"创建并启动环境",exact:true}).count(), 0, "proxy must be applied before installation");
      await page.getByRole("region", { name: "导入订阅", exact: true }).getByLabel("订阅链接", { exact: true }).waitFor();
      if(evidence) await page.screenshot({ path:path.join(evidence,"initialization-proxy.png") });
    }
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ checks: ["registration-free desktop initialization", "VM stopped throughout", lite ? "bundled setup in workbench" : "workbench first and setup on demand", "SSH-only alternative", verifyMedia ? "verified bundled image to inline route" : lite ? "route deferred until media" : "proxy required before guest startup", packaged ? "packaged helper bootstrap" : "development helper bootstrap", "real session and APIs", "embedded production UI loaded", "private profile onboarding", "launch ticket removed"], version: entry.controller.version }));
  }
} finally {
  await browser?.close();
  await run(cage, ["prepare-update", "--json"], { env });
  if (!phase) await fs.rm(root, { recursive: true, force: true });
}
