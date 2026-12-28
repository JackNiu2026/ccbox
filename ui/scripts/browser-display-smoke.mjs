import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

let actual = { mode: "vnc", reason: "driver" };
const { browser, page, state, errors } = await createWorkbench({
  viewport: { width: 1080, height: 720 },
  clientContext: { mode: "local", connection_id: "local", client_platform: "windows", server_platform: "windows" },
  beforeNavigate: async (page, state) => {
    Object.assign(state.settings, { browser_vnc_only: false, balanced_display: true });
    Object.assign(state.status, { ready: true, vm_running: true, safety: readySafety(), browser_display_supported: true });
    await page.route("**/api/environment/browser-display", route => route.fulfill({ json: actual }));
  },
});
try {
  page.setDefaultTimeout(6000);
  await page.getByRole("button", {name:"设置",exact:true}).click();
  await page.getByPlaceholder("搜索设置").fill("VNC");
  await page.getByRole("navigation", {name:"设置分组"}).getByRole("button", {name:"通用",exact:true}).click();
  const choice = page.getByLabel("浏览器显示方式", {exact:true});
  const refresh = page.getByRole("button", {name:"重新检测显示方式"});
  await page.getByText("当前 Linux 内核缺少 virtio_gpu 驱动。").waitFor();
  assert.equal(await choice.innerText(), "自动（GPU 优先）");
  await choice.scrollIntoViewIfNeeded();
  if (process.env.CCBOX_DISPLAY_SCREENSHOT) await page.screenshot({path:process.env.CCBOX_DISPLAY_SCREENSHOT});
  actual = { mode: "unknown" };
  await refresh.click();
  await page.getByText("暂时无法确认当前显示方式。").waitFor();
  actual = { mode: "gpu" };
  await refresh.click();
  await page.getByText("当前使用 GPU 输出").waitFor();
  await choice.click();
  await page.getByRole("option", {name:"仅 VNC"}).click();
  assert.ok(await page.getByText("当前使用 GPU 输出").isVisible());
  await page.getByRole("button", {name:"保存设置",exact:true}).click();
  await page.waitForResponse(res => res.url().endsWith("/api/status"));
  assert.equal(state.saves.at(-1)?.browser_vnc_only, true);
  assert.equal(state.saves.at(-1)?.balanced_display, true);
  assert.ok(state.status.vm_running);
  assert.deepEqual(errors, []);
  console.log("PASS browser display mode, live fallback reason, refresh, VNC-only save without a restart");
} finally { await browser.close(); }
