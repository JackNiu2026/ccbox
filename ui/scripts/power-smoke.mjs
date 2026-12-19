import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench();
const power = page.locator(".cc-power");
const progress = page.locator(".cc-progress");
const step = (id, state = "done") => ({ id, state });
const job = (kind, steps, running = true) => ({
  kind, id: "power-" + kind, running, power: { steps },
  message: kind === "start" ? "正在验证代理出口…" : "正在停止 CCBox 环境…",
});
let stops = 0;
try {
  page.setDefaultTimeout(8500);
  await page.route("**/api/start", route => {
    state.status.job = job("start", [step("prepare"), step("proxy"), step("inspect"), step("exit", "running")]);
    return route.fulfill({ json: state.status.job });
  });
  await page.route("**/api/stop", route => {
    stops++;
    state.status.job = job("stop", [step("disconnect"), step("memory", "running")]);
    state.status.job.message = "正在备份本机记忆…";
    return route.fulfill({ json: state.status.job });
  });
  const single = async () => {
    assert.equal(await power.count(), 1);
    assert.equal(await page.locator('.cc-stop, .status-bar button[title="停止当前环境"]').count(), 0);
  };
  await single();
  await power.click();
  await progress.locator('[data-state="running"]').filter({hasText:"验证代理出口"}).waitFor();
  await single();
  assert.equal(await power.getAttribute("aria-label"), "取消启动");
  assert.equal(await progress.locator('[data-state="done"]').count(), 3);
  await power.click();
  await page.getByRole("dialog", { name: "取消启动并停止环境？" }).waitFor();
  await page.keyboard.press("Escape");
  await page.getByRole("dialog").waitFor({state:"hidden"});
  await page.waitForTimeout(600);
  if (process.env.CAGE_START_SCREENSHOT) await page.screenshot({path:process.env.CAGE_START_SCREENSHOT});
  Object.assign(state.status, { vm_running: true, ready: true, local_vm_storage: true,
    safety: { gate: { mode: "closed" } }, job: job("start", [step("services"), step("attach"), step("network","skipped")], false) });
  await page.getByRole("heading", { name: "外网已暂停" }).waitFor();
  assert.equal(await power.getAttribute("aria-pressed"), "true");
  await page.getByRole("button", { name: "检测并恢复联网" }).waitFor();
  const dialog = page.getByRole("dialog", {name:"停止当前环境？"});
  await power.click();
  await dialog.waitFor();
  await page.keyboard.press("Escape");
  await dialog.waitFor({state:"hidden"});
  assert.equal(stops, 0);
  await power.click();
  await dialog.getByRole("button", { name: "停止环境", exact:true }).click();
  await progress.locator('[data-state="running"]').filter({hasText:"备份记忆"}).waitFor();
  await single();
  assert.equal(await power.isDisabled(), true);
  const finished = ["disconnect","memory","watcher","terminals","shares"].map(id => step(id));
  state.status.ready = false;
  state.status.job = job("stop", [...finished, step("environment","running")]);
  await progress.locator('[data-state="running"]').filter({hasText:"停止环境"}).waitFor();
  assert.equal(await progress.locator('[data-state="done"]').count(), 5);
  if (process.env.CAGE_POWER_SCREENSHOT) {
    await page.waitForTimeout(600);
    await page.screenshot({path:process.env.CAGE_POWER_SCREENSHOT});
  }
  await page.setViewportSize({width:740,height:720});
  assert.equal(await progress.evaluate(node => node.scrollWidth <= node.clientWidth), true);
  state.status.vm_running = false;
  state.status.job = job("stop", [...finished, step("environment"), step("proxy","failed")], false);
  state.status.job.error = "测试代理未能停止";
  await progress.locator('[data-state="failed"]').filter({hasText:"停止代理"}).waitFor();
  assert.equal(await power.getAttribute("aria-pressed"), "false");
  assert.equal(stops, 1);
  assert.equal(state.requests.some(r => r.path === "/safety/close"), false);
  assert.deepEqual(errors, []);
  console.log("PASS: one switch, startup, offline recovery, cancel, shutdown, service progress and errors");
} finally {
  await browser.close();
}
