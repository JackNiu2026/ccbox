import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

for (const failure of ["status", "settings", "slow"]) {
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  let reconnected = 0;
  let failing = true;
  const { page, browser, errors } = await createWorkbench({
    waitForReady: false,
    nativeRequest: async body => {
      if (body.action === "reconnect") reconnected++;
      return true;
    },
    beforeNavigate: async page => {
      const endpoint = failure === "settings" ? "settings" : "status";
      await page.route("**/api/" + endpoint, async route => {
        if (failure === "slow") await gate;
        if (failing) return route.fulfill({ status: 503, body: "服务暂不可用" });
        return route.fallback();
      });
    },
  });
  try {
    const boot = page.locator(".boot-screen");
    if (failure === "slow") {
      await boot.getByText("正在连接工作区…").waitFor();
      await boot.getByText(/连接时间较长/).waitFor({ timeout: 12000 });
    }
    if (failure === "status") await boot.getByText(/正在自动重试/).waitFor();
    const retry = boot.getByRole("button", { name: "重新连接", exact: true });
    await retry.waitFor();
    assert.doesNotMatch(await boot.innerText(), /cage/i);
    await boot.getByText("日志与诊断", { exact: true }).first().click();
    await boot.getByRole("button", { name: "导出诊断包" }).waitFor();
    await retry.click();
    assert.equal(reconnected, 1);
    failing = false;
    release();
    if (failure === "settings") await page.reload();
    await page.getByRole("heading", { name: "先启动 CCBox 环境" }).waitFor();
    assert.deepEqual(errors, []);
    console.log("PASS", failure, "startup feedback, diagnostics and recovery");
  } finally {
    release();
    await browser.close();
  }
}
