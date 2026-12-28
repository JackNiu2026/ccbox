import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const stages = [
  ["account", "正在读取本机账户…"],
  ["environment/initialization", "正在读取环境状态"],
  ["status", "正在连接工作区…"],
].map(([path, message]) => ({path, message, ...Promise.withResolvers()}));
let acknowledged = 0;
const { page, browser, errors } = await createWorkbench({
  waitForReady: false,
  nativeRequest: async body => {
    if (body.action === "workbenchReady") acknowledged++;
    return true;
  },
  beforeNavigate: async page => {
    for (const stage of stages) {
      await page.route("**/api/" + stage.path, async route => {
        await stage.promise;
        await route.fallback();
      });
    }
  },
});
try {
  const boot = page.locator(".boot-screen");
  let original;
  for (const stage of stages) {
    await boot.getByText(stage.message, {exact:true}).waitFor({timeout:4000});
    assert.equal(await page.locator(".account-gate").count(), 0);
    original ??= await boot.elementHandle();
    assert(await boot.evaluate((node, first) => node === first, original), "startup container was replaced");
    assert.equal(acknowledged, 0, "unconfirmed workspace acknowledged an upgrade");
    stage.resolve();
  }
  await page.getByRole("heading", {name:"先启动 CCBox 环境"}).waitFor();
  assert.equal(await boot.count(), 0);
  assert.deepEqual(errors, []);
  console.log("PASS stable startup and cleanup");
} finally {
  for (const stage of stages) stage.resolve();
  await browser.close();
}
