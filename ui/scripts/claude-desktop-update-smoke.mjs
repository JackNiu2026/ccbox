import { platformStorageKey } from "../src/client-view-state.mjs";
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench();
const desktop = { installed: true, running: true, version: "4.4212.0", failed: false };
const actions = [];
let checks = 0;
let offline = false;
page.setDefaultTimeout(12000);
let failUpdate = true;
await page.route("**/api/claude-desktop**", async route => {
  const path = new URL(route.request().url()).pathname;
  if (path.endsWith("/update-check")) {
    checks++;
    if (offline) return route.fulfill({ json: { checked: false } });
    return route.fulfill({ json: { installed: desktop.version, available: desktop.version === "4.4212.0" ? "4.4213.0" : undefined } });
  }
  if (path.endsWith("/vnc-credentials")) return route.fulfill({ json: { password: "fixture-only" } });
  if (route.request().method() === "GET") return route.fulfill({ json: desktop });
  if (path.endsWith("/resize")) return route.fulfill({ json: { ok: true } });
  const action = path.split("/").at(-1);
  actions.push(action);
  const job = { id: `desktop-${actions.length}`, kind: `claude-desktop-${action}`, running: false, message: "已完成" };
  if (action === "update") {
    desktop.running = false;
    if (failUpdate) job.error = "测试：下载失败，登录资料和已安装版本保留";
    else desktop.version = "4.4213.0";
  }
  if (action === "start") desktop.running = true;
  state.status.job = job;
  return route.fulfill({ json: job });
});
try {
  state.status.vm_running = state.status.ready = true;
  state.status.guest_system = "debian-13";
  for (const system of ["debian-13","windows-11"]) {
    await page.evaluate(key => localStorage.setItem(key,'["claude"]'), platformStorageKey(state.status,system));
  }
  const initialCheck = page.waitForResponse("**/api/claude-desktop/update-check");
  await page.reload();
  await initialCheck;
  const shortcuts = page.getByRole("group", { name: "客户端", exact: true });
  await page.getByRole("button", { name: "展开 Claude", exact: true }).click();
  const desktopCard = shortcuts.getByRole("button", { name: "打开 Claude 桌面版" });
  await page.getByRole("button", { name: "打开 Claude 网页版" }).waitFor();
  const checkLabels = async () => {
    assert.deepEqual(await shortcuts.locator(".client-name").allTextContents(), ["网页版", "客户端", "Claude Code"]);
    assert.doesNotMatch(await shortcuts.innerText(), /新版|更新|4\.421/);
  };
  await checkLabels();
  assert.equal(await shortcuts.locator(".client-launch").count(), 3);
  const nav = page.getByRole("navigation", { name: "主导航" });
  assert.equal(await nav.getByRole("button", { name: /claude\.ai|Claude Desktop|桌面版/i }).count(), 0);
  assert.equal(checks, 1);
  await desktopCard.click();
  const toolbar = page.locator(".claude-desktop-toolbar");
  const update = toolbar.getByRole("button", { name: "更新至 v4.4213.0", exact: true });
  await update.waitFor();
  await page.getByRole("button",{name:"停止 Claude Desktop",exact:true}).click();
  await page.getByRole("dialog").getByRole("button",{name:"取消",exact:true}).click();
  assert.deepEqual(actions, [], "checking must not stop or upgrade Desktop");
  for (const width of [1280, 960]) {
    await page.setViewportSize({ width, height: 850 });
    const version = await toolbar.locator(".desktop-version").boundingBox();
    const button = await update.boundingBox();
    const offset = button.x - version.x - version.width;
    assert.ok(offset >= 0 && offset <= 16 && Math.abs(button.y + button.height / 2 - version.y - version.height / 2) <= 2,
      "keep the update action next to the installed version at width " + width);
    assert.ok(button.x + button.width <= width, "update button stays in view");
  }
  await toolbar.getByRole("button", { name: "隐藏 Desktop 工具栏" }).click();
  await page.locator(".desktop-toolbar-reveal").getByRole("button", { name: "更新至 v4.4213.0", exact: true }).click();
  await page.getByRole("dialog").getByText("将 Claude Desktop 更新至 v4.4213.0？").waitFor();
  await page.getByRole("dialog").getByRole("button", { name: "取消", exact: true }).click();
  assert.deepEqual(actions, [], "cancelling must preserve the running application");
  assert.equal(desktop.running, true);
  await page.getByRole("button", { name: "显示 Desktop 工具栏" }).click();
  await page.setViewportSize({ width: 1280, height: 850 });
  await update.click();
  await page.getByRole("dialog").getByRole("button", { name: "更新应用", exact: true }).click();
  await page.getByRole("alert").filter({ hasText: "下载失败" }).waitFor();
  assert.deepEqual(actions, ["update"], "failed update must not start a partial installation");
  assert.equal(desktop.version, "4.4212.0");
  await page.getByRole("button", { name: "打开 Claude Desktop", exact: true }).waitFor();
  failUpdate = false;
  await update.click();
  await toolbar.getByText("v4.4213.0", { exact: true }).waitFor();
  await toolbar.getByRole("button", { name: "关闭应用", exact: true }).waitFor();
  assert.deepEqual(actions, ["update", "update", "start"]);
  assert.equal(desktop.installed, true);
  await toolbar.getByRole("button", { name: "更新应用", exact: true }).waitFor();
  assert.equal(await update.count(), 0, "a successful install clears the notice");
  await toolbar.getByRole("button", { name: "隐藏 Desktop 工具栏" }).click();
  assert.equal(await page.locator(".desktop-toolbar-reveal .desktop-update-button").count(), 0);
  await page.getByRole("button", { name: "显示 Desktop 工具栏" }).click();
  await nav.getByRole("button", { name: "工作台", exact: true }).click();
  await desktopCard.waitFor();
  await checkLabels();
  assert.equal(await desktopCard.getByRole("status").count(), 0);
  offline = true;
  desktop.version = "4.4212.0";
  const offlineCheck = page.waitForResponse("**/api/claude-desktop/update-check");
  await page.reload();
  await offlineCheck;
  await desktopCard.waitFor();
  await checkLabels();
  assert.equal(await desktopCard.getByRole("status").count(), 0, "a failed check must not advertise a version");
  await desktopCard.click();
  await toolbar.getByRole("button", { name: "更新应用", exact: true }).waitFor();
  assert.equal(await update.count(), 0);
  offline = false;
  desktop.version = "4.4213.0";
  const linuxChecks = checks;
  state.status.guest_system = "windows-11";
  await page.reload();
  await desktopCard.click();
  await toolbar.getByText("v4.4213.0", { exact: true }).waitFor();
  assert.equal(await toolbar.getByRole("button", { name: "更新应用", exact: true }).count(), 0, "Windows uses its official in-app updater");
  assert.equal(checks, linuxChecks);
  assert.deepEqual(errors, []);
  console.log("PASS: sidebar clients, Linux version notice, offline fallback, confirmation, retry/reopen, Windows boundary");
} finally {
  await browser.close();
}
