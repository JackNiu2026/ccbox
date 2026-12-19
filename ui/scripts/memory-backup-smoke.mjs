import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const guestFolder = "~/.local/share/ccbox/memory-backups/3fe5909b5cc8c72bc81d1b2d1e386812";
const index = { options: {enabled: true, on_pause: true, minutes: 120, location: "guest", directory: ""}, entries: [], folder: guestFolder };
const calls = [];
let imported = "";
const { browser, page, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    Object.assign(state.status, { local_vm_storage: true, ready: true, vm_running: true });
    await page.route("**/api/memory", route => {
      const request = route.request();
      if (request.method() === "GET") return route.fulfill({ json: index });
      if (request.headers()["content-type"] === "application/octet-stream") {
        imported = request.postDataBuffer().toString();
        index.entries.unshift({ id: "1", kind: "web", size: imported.length, saved: Date.now() });
        return route.fulfill({ json: true });
      }
      const body = request.postDataJSON();
      calls.push(body.action);
      if (body.action === "configure") {
        index.options = body.options;
        index.folder = body.options.location === "guest" ? guestFolder : body.options.directory;
      }
      if (body.action === "open") return route.fulfill({ json: { text: imported } });
      return route.fulfill({ json: true });
    });
  },
});
try {
  page.setDefaultTimeout(8000);
  await page.getByRole("button", { name: "设置", exact: true }).click();
  const nav = page.getByRole("navigation", { name: "设置分组" });
  await nav.getByRole("button", { name: "记忆备份", exact: true }).click();
  const pane = page.getByRole("region", { name: "记忆备份" });
  const interval = pane.getByRole("spinbutton", { name: "备份间隔" });
  assert.equal(await interval.inputValue(), "2");
  assert.equal(await pane.getByRole("button", { name: "虚拟机内" }).getAttribute("aria-pressed"), "true");
  assert.equal(await pane.getByRole("switch").count(), 1);
  assert.equal(await pane.getByRole("switch").isChecked(), true);
  if (process.env.CAGE_MEMORY_SCREENSHOT) await page.screenshot({path:process.env.CAGE_MEMORY_SCREENSHOT});
  await interval.fill("4");
  await pane.getByRole("button", {name:"保存间隔"}).click();
  await pane.getByRole("button", {name:"选择本机文件夹"}).click();
  await pane.getByText("/Users/shihao/Projects/design-lab", {exact: true}).waitFor();
  assert.equal(index.options.minutes, 240);
  assert.equal(index.options.location, "host");
  await pane.getByRole("button", {name:"虚拟机内"}).click();
  await pane.getByText(guestFolder, {exact:true}).waitFor();
  const toggle = pane.getByRole("switch", {name:/自动备份/});
  await toggle.click();
  await page.waitForFunction(() => document.querySelector('.memory-plan [role="switch"]')?.checked === false);
  assert.equal(index.options.on_pause, false);
  await toggle.click();
  await pane.getByRole("button", { name: /网页端记忆/ }).click();
  assert.equal(await toggle.isChecked(), true);
  assert.deepEqual(calls, ["configure", "configure", "configure", "configure", "configure", "backup"]);
  await pane.getByLabel("粘贴记忆").fill("测试笔记 <b>plain text</b>");
  await pane.getByRole("button", { name: "保存文本" }).click();
  await pane.getByRole("button", { name: /手动导入/ }).click();
  assert.equal(await pane.getByLabel("备份内容").inputValue(), "测试笔记 <b>plain text</b>");
  await pane.getByRole("button", { name: "返回备份列表" }).click();
  const flushed = page.waitForRequest(r => r.url().endsWith("/api/memory") && r.postData()?.includes('"flush"'));
  await page.evaluate(() => {
    window.cageWindowVisible = false;
    window.dispatchEvent(new Event("cage-window-visibility"));
  });
  await flushed;
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
