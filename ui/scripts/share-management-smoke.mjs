import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const root = "D:\\Projects\\Studio";
const assets = "D:\\Design\\Assets";
const docs = "D:\\Projects\\Docs";
const inbox = "D:\\Shared\\References";
const files = [root, assets, docs, inbox].map((path, i) => ({
  path, mode: ["write", "read", "write", "read"][i], project: i !== 3,
}));
const { browser, page, state, errors } = await createWorkbench({
  sidebarPlatforms: ["claude"],
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    await page.addInitScript(() => localStorage.setItem("ccbox-browser-assist", "true"));
    state.account.guest_system = "debian-13";
    state.settings.workspace = root;
    Object.assign(state.status, {
      local_vm_storage: true, environment_workspace: false, projects: [root, assets, docs],
      project_groups: [
        { name: "Studio", workspace: root, folders: [root, assets] },
        { name: "文档中心", workspace: docs, folders: [docs] },
      ],
    });
    let paused = false;
    await page.route("**/api/projects/shares", route => {
      const input = route.request().postDataJSON() || {};
      if (input.action === "pause" || input.action === "resume") paused = input.action === "pause";
      if (input.action === "add") files.push({ ...input, project: false });
      if (input.action === "mode") files.find(f => f.path === input.path).mode = input.mode;
      if (input.action === "remove") files.splice(files.findIndex(f => f.path === input.path), 1);
      return route.fulfill({ json: { paused, folders: files.map(f => {
        const connected = state.status.ready && !paused && f.mode !== "off";
        return { ...f, connected, guest_path: connected ? "/mnt/host/" + f.path.split("\\").at(-1) : "" };
      }) } });
    });
  },
});
const button = (name, scope = page) => scope.getByRole("button", { name, exact: true });
const dialog = page.getByRole("dialog");
const panel = page.locator(".file-shares");
try {
  page.setDefaultTimeout(6000);
  const nav = page.getByRole("navigation", { name: "主导航" });
  const shares = button("共享文件", nav);
  const code = button("打开 Claude Code");
  await page.getByRole("button", { name: "展开 Claude", exact: true }).click();
  await shares.waitFor();
  assert.deepEqual(await page.locator(".sidebar-clients .client-name").allTextContents(),
    ["网页版", "客户端", "Claude Code"]);
  assert.ok(await code.isDisabled());
  await shares.click();
  await page.getByRole("heading", { name: "共享文件", exact: true, level: 1 }).waitFor();
  assert.equal(await shares.getAttribute("aria-current"), "page");
  await panel.getByText(root, { exact: true }).waitFor();
  assert.equal(await panel.locator(".share-row").count(), 4);
  assert.ok(await button("创建项目", panel).isDisabled());
  await panel.getByRole("searchbox").fill("Studio");
  assert.equal(await panel.locator(".share-row").count(), 2);
  await panel.getByRole("searchbox").fill("");
  await panel.locator(".share-row").filter({ hasText: assets }).locator(".inline-select-trigger").click();
  await page.getByRole("option", { name: "禁止访问" }).click();
  await panel.getByText("已禁止").waitFor();
  assert.equal(files[1].mode, "off");
  await button("暂停共享", panel).click();
  await button("暂停共享", dialog).click();
  await button("恢复共享", panel).click();
  await button("暂停共享", panel).waitFor();
  assert.equal(files[1].mode, "off");
  await button("添加共享文件夹").click();
  await button("选择文件夹…", dialog).click();
  await button("添加共享", dialog).click();
  await panel.getByText(state.chosenFolder, { exact: true }).waitFor();
  assert.equal(files.at(-1).mode, "read");
  await button("移除共享 " + state.chosenFolder).click();
  await button("移除共享", dialog).click();
  await panel.getByText(state.chosenFolder, { exact: true }).waitFor({ state: "detached" });
  assert.equal(files.length, 4);
  state.status.ready = state.status.vm_running = true;
  await page.reload();
  await shares.waitFor();
  if (process.env.CAGE_SHARES_SCREENSHOT) await page.screenshot({ path: process.env.CAGE_SHARES_SCREENSHOT.replace(/\.png$/, "-home.png") });
  await code.click();
  await page.locator(".terminal-lane:not([hidden])").waitFor();
  const launch = state.requests.find(r => r.path === "/terminals" && r.method === "POST");
  assert.equal(launch.body.kind, "claude");
  assert.equal(launch.body.workspace, root);
  await shares.click();
  await panel.getByText("已连接 3 / 4 个文件夹").waitFor();
  if (process.env.CAGE_SHARES_SCREENSHOT) await page.screenshot({ path: process.env.CAGE_SHARES_SCREENSHOT });
  await button("创建项目", panel).click();
  assert.equal(await dialog.locator("#project-path").inputValue(), "");
  await button("取消", dialog).click();
  await button("移除项目 Studio", panel).click();
  await button("取消移除", dialog).click();
  assert.equal(state.status.projects.length, 3);
  const inboxRow = panel.locator(".share-row").filter({ hasText: inbox });
  await inboxRow.locator(".inline-select-trigger").click();
  await page.getByRole("option", { name: "读写" }).click();
  await button("允许读写", dialog).click();
  await inboxRow.getByText("读写", { exact: true }).waitFor();
  assert.equal(files.at(-1).mode, "write");
  await button("添加共享文件夹").click();
  await button("选择文件夹…", dialog).click();
  await dialog.getByRole("checkbox").check();
  await button("添加共享", dialog).click();
  await panel.getByText("临时", { exact: true }).waitFor();
  assert.equal(files.at(-1).temporary, true);
  await panel.getByRole("button", { name: /^全部/ }).click();
  await button("编辑项目", panel).first().click();
  await dialog.getByText(assets, { exact: true }).waitFor();
  await button("取消", dialog).click();
  await page.setViewportSize({ width: 860, height: 700 });
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1));
  await button("Claude Code", panel).first().click();
  await panel.waitFor({ state: "hidden" });
  assert.equal(state.terminals.at(-1).workspace, root);
  assert.ok(state.requests.some(r => r.path === "/terminals" && r.body?.kind === "claude" &&
    r.body.workspace === root && r.body.browser_assist === true));
  state.status.local_vm_storage = false;
  await page.reload();
  await button("打开 Claude Code").waitFor();
  await shares.click();
  await page.getByRole("region", {name:"工作目录"}).waitFor();
  assert.equal(await panel.count(), 0, "unsupported hosts must never expose the share permission controls");
  assert.deepEqual(errors, []);
  console.log("Shared file management smoke passed");
} finally {
  await browser.close();
}
