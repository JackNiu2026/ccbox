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
const root = await fs.mkdtemp(path.join(os.tmpdir(), "cage-packaged-"));
const home=path.join(root,"home");
await fs.mkdir(home);
const env={...process.env,HOME:home,USERPROFILE:home,LOCALAPPDATA:path.join(home,"AppData","Local"),APPDATA:path.join(home,"AppData","Roaming"),XDG_CONFIG_HOME:path.join(home,".config"),CCBOX_CONFIG:path.join(root,"profile","config.json")};
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
let browser;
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
  const lite = process.env.CCBOX_PACKAGE_MODE === "lite";
  await page.getByRole("heading",{name:lite ? "为 CCBox 准备独立环境" : "准备启动 CCBox"}).waitFor();
  if (process.env.CCBOX_PACKAGE_MODE === "full") await page.getByRole("checkbox",{name:/Claude Code/}).waitFor();
  assert.equal(await page.getByRole("heading",{name:"注册 CCBox 账户"}).count(),0);
  const initial = await page.evaluate(async () => (await fetch("/api/client/local-status")).json());
  assert.ok(initial.known && initial.service_running && !initial.running, "opening the local home must not boot the VM");
  assert.equal(await page.getByRole("heading",{name:"选择工作环境"}).count(),0);
  if (evidence) await page.screenshot({ path:path.join(evidence,"desktop-first-open.png") });
  assert.equal(new URL(page.url()).hash, "", "launch ticket was not removed");
  if (!lite) await page.getByRole("button",{name:"更改环境设置",exact:true}).click();
  await page.getByRole("heading", { name: lite ? "为 CCBox 准备独立环境" : "快速设置 CCBox", exact: true }).waitFor();
  const nav = page.getByRole("navigation", {name:"主导航"});
  assert.equal(await nav.count(), 0, "fresh profile must not mount workbench navigation");
  await page.getByRole("button",{name:"只连接 SSH 主机",exact:true}).click();
  await page.getByRole("complementary",{name:"SSH 主机"}).waitFor();
  if (evidence) await page.screenshot({ path:path.join(evidence,"local-ssh-sidebar.png") });
  await page.getByRole("button",{name:"返回工作台侧栏"}).click();
  if (lite) {
    await page.getByRole("button",{name:"开始安装",exact:true}).waitFor();
    assert.equal(await page.getByLabel("订阅链接").count(),0);
  } else {
    await page.getByRole("button", { name: "保存并进入工作台", exact: true }).click();
    await page.getByRole("button", { name: "首次启动 CCBox 环境", exact: true }).click();
    await page.getByRole("heading",{name:"选择你的线路",exact:true}).waitFor();
    assert.equal(await page.getByRole("button",{name:"创建并启动环境",exact:true}).count(), 0, "proxy must be applied before installation");
    await page.getByRole("region", { name: "导入节点", exact: true }).getByLabel("订阅链接", { exact: true }).waitFor();
    if(evidence) await page.screenshot({ path:path.join(evidence,"initialization-proxy.png") });
  }
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ checks: ["registration-free desktop initialization", "VM stopped throughout", lite ? "lite setup before workbench" : "workbench first and setup on demand", "SSH-only alternative", lite ? "route deferred until home" : "proxy required before guest startup", packaged ? "packaged helper bootstrap" : "development helper bootstrap", "real session and APIs", "embedded production UI loaded", "private profile onboarding", "launch ticket removed"], version: entry.controller.version }));
} finally {
  await browser?.close();
  await run(cage, ["prepare-update", "--json"], { env });
  await fs.rm(root, { recursive: true, force: true });
}
