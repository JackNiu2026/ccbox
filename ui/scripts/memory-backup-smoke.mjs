import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const index = { enabled: false, entries: [] };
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
      if (body.action === "enable") index.enabled = body.enabled;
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
  const toggle = pane.getByRole("switch");
  await toggle.click();
  await pane.getByRole("button", { name: /网页端记忆/ }).click();
  assert.equal(await toggle.isChecked(), true);
  assert.deepEqual(calls, ["enable", "backup"]);
  await pane.getByLabel("粘贴记忆").fill("测试笔记 <b>plain text</b>");
  await pane.getByRole("button", { name: "保存文本" }).click();
  await pane.getByRole("button", { name: /手动导入/ }).click();
  assert.equal(await pane.getByLabel("备份内容").inputValue(), "测试笔记 <b>plain text</b>");
  await pane.getByRole("button", { name: "返回备份列表" }).click();
  if (process.env.CAGE_MEMORY_SCREENSHOT) await page.screenshot({path:process.env.CAGE_MEMORY_SCREENSHOT});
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
