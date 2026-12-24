// The desktop backend explicitly retires /api/mobile-pair, including for SSH clients.
// The mobile CLI and connection tools must not expose the old pairing controls.
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench();
try {
  await page.getByRole("button", { name: "设置", exact: true }).click();
  const nav = page.getByRole("navigation", { name: "设置分组" });
  await nav.getByRole("button", { name: "通用", exact: true }).waitFor();
  assert.equal(await nav.getByRole("button", { name: "远程连接", exact: true }).count(), 0);
  await page.getByRole("button", { name: "返回工作台", exact: true }).click();
  await page.getByRole("button", { name: "连接工具", exact: true }).click();
  await page.getByRole("heading", { name: "连接工具", exact: true }).first().waitFor();
  assert.equal(await page.getByText(/手机配对二维码|用手机连接 CCBox/).count(), 0);
  assert.equal(state.requests.some(r => r.path === "/mobile-pair"), false);
  assert.deepEqual(errors, []);
  console.log("PASS: retired mobile pairing is unavailable and not polled");
} finally { await browser.close(); }
