import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const proxy = { sources: [], selected: "", route: [], active: false, core_available: true, port: 17896 };
const saved = [];
const { browser, page, errors } = await createWorkbench({
  waitForReady: false,
  async beforeNavigate(page,state) {
    await page.route("**/api/proxy", r => r.fulfill({ json: proxy }));
    await page.route("**/api/proxy/route", r => {
      const input=r.request().postDataJSON();
      saved.push(input);
      Object.assign(proxy,{selected:input.node_ids.at(-1),route:input.node_ids,active:true,running:true});
      state.status.job={id:"route-"+saved.length,kind:"proxy",running:false};
      return r.fulfill({json:state.status.job});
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
  await lines.getByText("已保存 东京 02",{exact:false}).waitFor({timeout:5000});
  assert.equal(await lines.getByRole("button",{name:"确认切换线路"}).count(),0);
  await lines.locator(".proxy-node").first().getByRole("button",{name:/^测速/}).getByText("测速").waitFor({timeout:5000});
  await home.click();
  await lines.waitFor({ state: "hidden" });
  assert.deepEqual(saved, [{node_ids:["b"],port:17896}]);
  assert.deepEqual(errors, []);
  console.log("PASS inline import, draft retention, explicit node selection applies once and exits cleanly");
} finally { await browser.close(); }
