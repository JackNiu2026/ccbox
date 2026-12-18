// Uses the built app, real workbench APIs, real Mihomo, and local CONNECT
// fixtures on a separate Docker bridge. No user profile or subscription needed.
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import http from "node:http";
import net from "node:net";
import path from "node:path";
import os from "node:os";
import { openTestWorkspace, proxyState } from "./proxy-test-setup.mjs";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
const run = promisify(execFile);
const root = path.resolve(import.meta.dirname, "../..");
const appBundle = process.env.CAGE_QA_APP_BUNDLE || path.join(root, "_output/ccBox.app");
const executable = process.env.CAGE_SUBSCRIPTION_QA_EXECUTABLE || path.join(appBundle, "Contents/Resources/cage");
const output = path.resolve(process.env.CAGE_PROXY_QA_OUTPUT || path.join(root, "_output/managed-proxy"));
await fs.mkdir(output, { recursive: true });
await fs.writeFile(path.join(output, "result.json"), JSON.stringify({ passed: false, state: "running" }));
const profile = await fs.mkdtemp(path.join(process.env.CCBOX_QA_TMP || os.tmpdir(), "cage-proxy-qa-"));
const config = path.join(profile, "config.json");
const env = { ...process.env, ...(process.env.CCBOX_QA_TMP ? { TMP: profile, TEMP: profile, USERPROFILE: profile } : {}), CCBOX_CONFIG: config };
await run(executable, ["init"], { env });
const fixtureIP = process.env.CCBOX_TEST_UPSTREAM;
assert.ok(net.isIPv4(fixtureIP), "Run the private test upstream in Docker and set CCBOX_TEST_UPSTREAM to its bridge IP");
const requests = async port => Number(await (await fetch("http://" + fixtureIP + ":" + port + "/")).text());
const conflict = http.createServer();
await new Promise(resolve => conflict.listen(0, "127.0.0.1", resolve));
const fixture = `proxies:
  - {name: QA A, type: http, server: ${fixtureIP}, port: 18101}
  - {name: QA B, type: http, server: ${fixtureIP}, port: 18102}
`;
const file = path.join(profile, "nodes.yaml"); await fs.writeFile(file, fixture);
const reserved = net.createServer(); await new Promise((resolve) => reserved.listen(0, "127.0.0.1", resolve));
const port = reserved.address().port; await new Promise((resolve) => reserved.close(resolve));
let browser;
const errors = [];
try {
  const launch = JSON.parse((await run(executable, ["desktop", "--json"], { env })).stdout);
  assert.equal(launch.status, "ready");
  const unauth = await fetch(new URL("/api/proxy", launch.url));
  assert.equal(unauth.status, 401);
  browser = await chromium.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
  const page = await browser.newPage({ viewport: { width: 1280, height: 850 } });
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(launch.url); await openTestWorkspace(page, profile); console.log("QA: workbench loaded");
  await page.getByRole("button", { name: /^设置/ }).click();
  await page.getByRole("button", { name: "网络与代理", exact: true }).click();
  await page.getByRole("heading", { name: "内置代理", exact: true }).waitFor();
  await page.screenshot({ path: path.join(output, "empty.png") });
  await page.getByRole("button", { name: "本地 YAML", exact: true }).click();
  await page.locator('input[type="file"]').setInputFiles(file);
  await page.getByRole("button", { name: "导入并验证", exact: true }).click();
  await page.locator(".proxy-notice").filter({hasText:"已导入 2 个节点"}).waitFor(); console.log("QA: file imported");
  await page.getByRole("tab", { name: "节点", exact: true }).click();
  await page.getByRole("button", { name: "选择节点 QA A", exact: true }).waitFor();
  await page.getByRole("tab", { name: "诊断", exact: true }).click();
  await page.getByLabel("独立代理端口", { exact: true }).fill(String(port));
  await page.getByRole("tab", { name: "节点", exact: true }).click();
  await page.getByRole("button", { name: "选择节点 QA A", exact: true }).click();
  await page.getByRole("button", { name: "应用代理", exact: true }).click();
  await page.getByText("CCBox 自带核心运行中", { exact: false }).waitFor();
  await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
  await page.locator(".settings-footer").waitFor({state:"hidden"});
  async function state() { return proxyState(page); }
  let p = await state(); assert.equal(p.running, true); assert.equal(p.active, true); assert.equal(p.port, port);
  const firstRevision = p.revision;
  async function through() {
    const stored = JSON.parse(await fs.readFile(path.join(profile, "proxy/sources.json")));
    const file=path.join(profile,"curl.conf");await fs.writeFile(file,`proxy = "socks5h://cage:${stored.auth}@127.0.0.1:${stored.port}"\n`,{mode:0o600});
    return (await run("curl", ["--config",file,"--noproxy", "", "--fail", "--silent", "--show-error", "--max-time", "10", "http://example.invalid/"])).stdout;
  }
  console.log("QA: core selected A"); assert.equal(await through(), "via-A"); assert.ok(await requests(18101) > 0);
  await page.getByLabel("搜索节点", { exact: true }).fill("QA B");
  assert.equal(await page.getByRole("button", { name: "选择节点 QA A", exact: true }).count(), 0);
  await page.getByLabel("搜索节点", { exact: true }).fill("");
  await page.screenshot({ path: path.join(output, "nodes.png") });
  await page.getByRole("button", { name: "选择节点 QA B", exact: true }).click();
  await page.getByRole("button", { name: "应用代理", exact: true }).click();
  await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
  p = await state(); assert.notEqual(p.revision, firstRevision);
  assert.equal(await through(), "via-B"); assert.ok(await requests(18102) > 0);
  await assert.rejects(run("curl", ["--noproxy", "", "--fail", "--silent", "--max-time", "5", "--proxy", `socks5h://127.0.0.1:${port}`, "http://example.invalid/"]));
  await page.getByRole("tab", { name: "订阅", exact: true }).click();
  await page.getByRole("button", { name: "编辑 nodes", exact: true }).click();
  await page.getByLabel("来源名称", { exact: true }).fill("QA imported");
  await page.getByRole("button", { name: "保存来源", exact: true }).click();
  await page.getByRole("button", { name: "编辑 QA imported", exact: true }).waitFor();
  await page.reload();
  await openTestWorkspace(page, profile);
  await page.getByRole("button", { name: /^设置/ }).click();
  await page.getByRole("button", { name: "网络与代理", exact: true }).click();
  await page.getByRole("tab", { name: "节点", exact: true }).click();
  assert.equal((await state()).selected, p.selected);
  await page.getByRole("tab", { name: "诊断", exact: true }).click();
  await page.getByLabel("独立代理端口", { exact: true }).fill(String(conflict.address().port));
  await page.getByRole("button", { name: "应用端口并重启核心", exact: true }).click();
  await page.getByRole("region", { name: "设置", exact: true }).getByRole("alert").filter({ hasText: "CCBox 代理端口已被占用，请更换独立端口" }).waitFor();
  assert.equal(conflict.listening, true);
  assert.equal((await state()).port, port, "port conflict replaced the saved profile");
  await page.getByLabel("独立代理端口", { exact:true }).fill(String(port));
  await page.getByRole("button", { name: "应用端口并重启核心", exact: true }).click();
  await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
  assert.equal(await through(), "via-B");
  await page.getByRole("button", { name: "停止核心", exact: true }).click();
  await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
  await assert.rejects(through());
  await page.screenshot({ path: path.join(output, "stopped.png") });
  let realHTTPS = false;
  if (process.env.CAGE_QA_REAL_CONFIG) {
    await page.getByRole("tab", { name: "订阅", exact: true }).click();
    await page.getByRole("button", { name: "添加来源", exact: true }).click();
    await page.getByRole("button", { name: "本地 YAML", exact: true }).click();
    await page.locator('input[type="file"]').setInputFiles(process.env.CAGE_QA_REAL_CONFIG);
    const sourceName = path.basename(process.env.CAGE_QA_REAL_CONFIG, path.extname(process.env.CAGE_QA_REAL_CONFIG));
    await page.getByRole("button", { name: "导入并验证", exact: true }).click();
    await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
    const importedJob = await page.evaluate(async () => {
      const {connection_id} = await (await fetch("/api/client/context")).json();
      return (await (await fetch("/api/status", {headers: {"X-Cage-Connection": connection_id}})).json()).job;
    });
    assert.equal(importedJob.error || "", "", "real node import rejected: " + (importedJob.error || ""));
    await page.getByText(sourceName, { exact: true }).waitFor();
    const imported = (await state()).sources.find((s) => s.name === sourceName);
    await page.getByRole("tab", { name: "节点", exact: true }).click();
    await page.getByRole("button", { name: `选择节点 ${imported.nodes.at(-1).name}`, exact: true }).click();
  await page.getByRole("button", { name: "应用代理", exact: true }).click();
    await page.waitForFunction(() => !document.querySelector(".proxy-progress"));
    const stored = JSON.parse(await fs.readFile(path.join(profile, "proxy/sources.json")));
    const file=path.join(profile,"curl.conf");await fs.writeFile(file,`proxy = "socks5h://cage:${stored.auth}@127.0.0.1:${stored.port}"\n`,{mode:0o600});
    const trace = (await run("curl", ["--config",file,"--noproxy", "", "--fail", "--silent", "--show-error", "--max-time", "25", "https://1.1.1.1/cdn-cgi/trace"])).stdout;
    assert.match(trace, /^ip=/m); realHTTPS = true;
    console.log("QA: real HTTPS through imported node and bundled core verified (exit address withheld)");
  }
  assert.deepEqual(errors, []);
  await fs.writeFile(path.join(output, "result.json"), JSON.stringify({ passed: true, realCore: true, realWorkbench: true, browserErrors: errors, upstreamARequests: await requests(18101), upstreamBRequests: await requests(18102), realHTTPS, guestVMTested: false }, null, 2));
  console.log("Proxy UI and real bundled core: PASS; independent upstream switching, authentication, persistence and stop verified.");
} catch (err) {
  const p = browser?.contexts()[0]?.pages()[0];
  if (p) {
    console.log("UI alerts", await p.getByRole("alert").allTextContents());
    console.log("Current operation", await p.locator(".proxy-notice").allTextContents());
  }
  throw err;
} finally {
  if (browser) await browser.close();
  await run(executable, ["proxy-stop"], { env }).catch(() => {});
  await run(executable, ["prepare-update","--json"], { env }).catch(() => {});
  conflict.close();
  // Keep only this test's private logs on failure for diagnosis. No credentials
  // or control URLs are copied into the repository report.
  console.log(`Private QA profile retained at ${profile}`);
}
