import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const proxy = { sources: [], selected: "", route: [], active: false, core_available: true, port: 17896 };
const saved = [];
const { browser, page, errors } = await createWorkbench({
  waitForReady: false,
  async beforeNavigate(page) {
    await page.route("**/api/proxy", r => r.fulfill({ json: proxy }));
    await page.route("**/api/proxy/route", r => {
      saved.push(r.request().postDataJSON());
      return r.fulfill({ status: 400, body: "Unexpected route change" });
    });
  },
});
try {
  const navigation = page.getByRole("navigation", { name: "主导航" });
  const home = navigation.getByRole("button", { name: "工作台", exact: true });
  const lines = page.getByRole("region", { name: "线路管理" });
  const dialog = page.getByRole("dialog");
  await navigation.getByRole("button", { name: "线路", exact: true }).click();
  const subscription = lines.getByLabel("订阅链接", { exact: true });
  await subscription.fill("https://example.invalid/test");
  await home.click();
  await dialog.getByRole("button", { name: "返回继续编辑" }).click();
  assert.equal(await subscription.inputValue(), "https://example.invalid/test");
  await home.click();
  await dialog.getByRole("button", { name: "放弃并离开" }).click();
  await lines.waitFor({ state: "hidden" });
  Object.assign(proxy, {
    sources: [{ id: "source", name: "线路", nodes: [
      { id: "a", name: "洛杉矶 01", type: "socks5" }, { id: "b", name: "东京 02", type: "socks5" },
    ] }], selected: "a", active: true, route: ["a"],
  });
  await navigation.getByRole("button", { name: "线路", exact: true }).click();
  await lines.getByRole("button", { name: "选择节点 东京 02" }).click();
  await lines.getByText("洛杉矶 01 → 东京 02").waitFor();
  await lines.getByRole("button", { name: "确认切换线路" }).waitFor();
  await home.click();
  await dialog.getByText(/东京 02.*尚未应用.*洛杉矶 01/).waitFor();
  await page.waitForFunction(() => document.activeElement?.textContent === "返回继续编辑");
  await page.keyboard.press("Enter");
  await dialog.waitFor({ state: "hidden" });
  await lines.getByText("洛杉矶 01 → 东京 02").waitFor();
  await home.click();
  await dialog.getByRole("button", { name: "放弃并离开" }).click();
  await lines.waitFor({ state: "hidden" });
  assert.deepEqual(saved, []);
  assert.deepEqual(errors, []);
  console.log("PASS: inline import, draft retention, preview, safe keyboard default and no automatic route change");
} finally { await browser.close(); }
