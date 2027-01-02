import assert from "node:assert/strict";
import fs from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { platformStorageKey } from "../src/client-view-state.mjs";
import { readySafety, createWorkbench } from "./workbench-fixture.mjs";
const output = new URL(
  "../../_output/ui-smoke/claude-desktop/",
  import.meta.url,
);
await fs.mkdir(output, { recursive: true });
const { browser, page, state, errors } = await createWorkbench();
await page.addInitScript(() => {
  window.EventSource = class extends EventTarget {
    constructor() { super(); window.desktopBrowserEvents = this; }
    close() {}
  };
});
const desktop = {
  installed: false,
  running: false,
  version: "",
  failed: false,
};
let failInstall = true;
const actions = [];
await page.route("**/api/claude-desktop**", async (route) => {
  const path = new URL(route.request().url()).pathname;
  if (path.endsWith("/vnc-credentials"))
    return route.fulfill({ json: { password: "fixture-only" } });
  if (route.request().method() === "GET")
    return route.fulfill({ json: desktop });
  if (path.endsWith("/resize")) return route.fulfill({ json: { ok: true } });
  const action = path.split("/").at(-1);
  actions.push(action);
  const job = {
    id: "desktop-" + actions.length,
    kind: "claude-desktop-" + action,
    running: false,
    message: "已完成",
  };
  if (action === "install" && failInstall)
    job.error = "测试：安装源暂时不可用，请重试";
  else if (action === "install")
    Object.assign(desktop, { installed: true, version: "4.4212.0" });
  else if (action === "start") desktop.running = true;
  else if (action === "stop") desktop.running = false;
  state.status.job = job;
  await route.fulfill({ json: job });
});
try {
  state.status.vm_running = true;
  state.status.ready = true;
  state.status.safety = readySafety();
  await page.reload();
  await page.getByRole("button", { name: "展开 Claude", exact: true }).click();
  await page.getByRole("button", { name: "打开 Claude 网页版", exact: true }).click();
  assert.equal(
    state.requests.find((x) => x.path === "/browser/new").body.url,
    "https://claude.ai/",
  );
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  await page.getByRole("button", { name: "打开 Claude 桌面版", exact: true }).click();
  const desktopToolbar = page.locator(".claude-desktop-toolbar");
  const topDownload = desktopToolbar.getByRole("button", {name:"下载",exact:true});
  await topDownload.waitFor({timeout:5000});
  await page.getByRole("button", { name: "下载并安装", exact: true }).waitFor();
  for (const width of [820,1280]) {
    await page.setViewportSize({ width, height: 720 });
    const platform = await desktopToolbar.locator(".desktop-version").boundingBox();
    const download = await topDownload.boundingBox();
    assert.ok(download.x >= platform.x+platform.width && download.x+download.width <= width);
    assert.ok(Math.abs(download.y+download.height/2-platform.y-platform.height/2)<=2);
  }
  assert.deepEqual(
    actions,
    [],
    "opening the entry must not download without clicking install",
  );
  await page.screenshot({
    path: fileURLToPath(new URL("desktop-install.png", output)),
  });
  await topDownload.click();
  await page
    .getByRole("alert")
    .filter({ hasText: "安装源暂时不可用" })
    .waitFor();
  const preference = platformStorageKey(state.status,state.account.guest_system);
  const installed = () => page.evaluate(key => JSON.parse(localStorage.getItem(key) || "[]").includes("claude"),preference);
  assert.equal(desktop.installed, false);
  assert.equal(await installed(),false,"a failed install must not enable offline account management");
  failInstall = false;
  await page.getByRole("button", { name: "下载并安装", exact: true }).click();
  await page.getByRole("button", { name: "关闭应用", exact: true }).waitFor();
  assert.deepEqual(actions, ["install", "install", "start"]);
  assert.equal(await topDownload.count(),0);
  assert.equal(await installed(),true,"the default Desktop must be verified before enabling offline accounts");
  const sendBrowserState = (focus) => page.evaluate((snapshot) => {
    window.desktopBrowserEvents.onmessage({ data: JSON.stringify(snapshot) });
  }, { tabs: state.tabs, active: state.active, focus });
  await sendBrowserState(false);
  await desktopToolbar.waitFor();
  const loginTab = { id: "desktop-login", kind: "web", title: "Desktop sign in", url: "https://claude.com/cai/login/app-google-auth" };
  state.tabs.push(loginTab);
  state.active = loginTab.id;
  await sendBrowserState(true);
  await desktopToolbar.waitFor({ state: "hidden" });
  assert.equal(desktop.running, true, "opening an external login page must preserve Desktop");
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  await page.getByRole("button", { name: "打开 Claude 桌面版", exact: true }).click();
  await sendBrowserState(false);
  await desktopToolbar.waitFor();
  state.tabs.push({ ...loginTab, id: "desktop-login-poll" });
  state.active = "desktop-login-poll";
  await desktopToolbar.waitFor({ state: "hidden" });
  assert.equal(await page.getByRole("textbox", { name: "网页地址或搜索" }).inputValue(), loginTab.url);
  await page.getByRole("button", { name: "打开浏览器", exact: true }).click();
  assert.equal(
    desktop.running,
    true,
    "changing views must not stop the desktop",
  );
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  await page.getByRole("button", { name: "打开 Claude 桌面版", exact: true }).click();
  await page.getByRole("button", { name: "关闭应用", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "关闭应用", exact: true })
    .click();
  await page
    .getByRole("button", { name: "打开 Claude Desktop", exact: true })
    .waitFor();
  assert.equal(desktop.running, false);
  const stoppedActions = actions.length;
  await page.getByRole("button", { name: "刷新 Claude Desktop 状态" }).click();
  assert.equal(
    actions.length,
    stoppedActions,
    "refresh must not reopen a stopped app",
  );
  await page.getByRole("button", { name: /^设置/ }).click();
  await page
    .getByLabel("Claude 终端启动命令", { exact: true })
    .fill("claude --continue --model sonnet");
  await page.getByRole("button", { name: "保存设置", exact: true }).click();
  await page
    .getByLabel("Claude 终端启动命令", { exact: true })
    .waitFor({ state: "hidden" });
  assert.equal(
    state.settings.claude_terminal_command,
    "claude --continue --model sonnet",
  );
  await page.getByRole("button", { name: "终端与会话", exact: true }).click();
  await page.getByRole("button", { name: /^在 .* 新建终端$/ }).click();
  const claudeTerminal = page.getByRole("menu").getByRole("menuitem", { name: /Claude 终端$/ });
  await claudeTerminal.waitFor();
  await page.screenshot({
    path: fileURLToPath(new URL("terminal-choice.png", output)),
  });
  await claudeTerminal.click();
  const terminalRequests = () =>
    state.requests.filter(
      (x) => x.path === "/terminals" && x.method === "POST",
    );
  assert.equal(terminalRequests().at(-1).body.kind, "claude");
  assert.equal(
    terminalRequests().at(-1).body.workspace,
    state.settings.workspace,
  );
  const before = terminalRequests().length;
  await page.reload();
  await page.getByRole("button", { name: /^在 .* 新建终端$/ }).waitFor();
  assert.equal(
    terminalRequests().length,
    before,
    "reconnect must not relaunch Claude",
  );
  await page.getByRole("button", { name: /^在 .* 新建终端$/ }).click();
  await page.getByRole("menuitem", { name: "普通终端", exact: true }).click();
  assert.equal(terminalRequests().at(-1).body.kind, "shell");
  await page.setViewportSize({ width: 820, height: 558 });
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  await page.getByRole("button", { name: "打开 Claude 桌面版", exact: true }).click();
  await page.screenshot({
    path: fileURLToPath(new URL("desktop-small.png", output)),
  });
  assert.deepEqual(errors, []);
  console.log(
    "PASS: sidebar, optional installation, failure/retry, Desktop login handoff via events and polling, background updates, lifecycle, terminal choice, settings and reconnect",
  );
} catch (error) {
  console.error(JSON.stringify({ actions, desktop, status: state.status, errors, body: await page.locator("body").innerText() }));
  throw error;
} finally {
  await browser.close();
}
