import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const requests = [];
const { browser, page, errors } = await createWorkbench({
  beforeNavigate: async (page, state) => {
    state.account.guest_system = "debian-13";
    Object.assign(state.status, {
      vm_running: true, ready: true, local_vm_storage: true,
      safety: { gate: { mode: "closed" }, report: { checks: [], share_repair_available: true } },
    });
    await page.route("**/api/safety/*", route => {
      requests.push(new URL(route.request().url()).pathname);
      return route.fulfill({ json: { running: false } });
    });
  },
});
try {
  page.setDefaultTimeout(8000);
  const check = page.getByRole("button", { name: "检测并恢复联网" });
  const dialog = page.getByRole("dialog", { name: "尝试重新连接下载共享目录？" });
  await check.click();
  await dialog.waitFor();
  assert.deepEqual(requests, []);
  const normal = page.waitForResponse("**/api/safety/check");
  await page.keyboard.press("Escape");
  await normal;
  assert.deepEqual(requests, ["/api/safety/check"]);
  await check.click();
  const repair = page.waitForResponse("**/api/safety/repair-share");
  await dialog.getByRole("button", { name: "重新连接并检测" }).click();
  await repair;
  assert.deepEqual(requests, ["/api/safety/check", "/api/safety/repair-share"]);
  assert.deepEqual(errors, []);
  console.log("PASS: only explicit confirmation requests a share repair");
} finally {
  await browser.close();
}
