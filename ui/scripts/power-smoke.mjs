import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench({
  beforeNavigate: async (_, state) => {
    state.account.guest_system = "debian-13";
    state.status.local_vm_storage = true;
  },
});
const power = page.locator(".cc-power");
const row = page.locator(".cc-overview > .cc-path");
const progress = row.locator("ol");
const serviceStatus = async text => {
  await row.getByText(text, { exact: true }).waitFor();
  assert.equal(await row.count(), 1);
  assert.equal(await row.locator("strong").textContent(), "服务状态");
  assert.equal(await row.locator("button").count(), 0);
  assert.equal(await row.getByLabel("连接路径").count(), 0);
  assert.equal(await progress.count(), 0);
};
const currentStep = async (text, completed = 0) => {
  const active = progress.locator('[data-state="running"]');
  await active.filter({ hasText: text }).waitFor();
  assert.equal(await row.count(), 1);
  assert.equal(await row.locator("button").count(), 0);
  assert.equal(await row.getByLabel("连接路径").count(), 0);
  assert.equal(await active.count(), 1);
  assert.equal(await progress.locator('[data-state="done"]').count(), completed);
  assert.ok(await active.evaluate(el => {
    const item = el.getBoundingClientRect();
    const list = el.parentElement.getBoundingClientRect();
    return item.left >= list.left - 1 && item.right <= list.right + 1 &&
      [...el.parentElement.children].every(step => Math.abs(step.getBoundingClientRect().top - item.top) < 2);
  }), "steps stay on one line with the current step visible");
};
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
    state.status.job = job("stop", [step("disconnect", "running")]);
    return route.fulfill({ json: state.status.job });
  });
  const single = async () => {
    assert.equal(await power.count(), 1);
    assert.equal(await page.locator('.cc-stop, .status-bar button[title="停止当前环境"]').count(), 0);
  };
  await single();
  await serviceStatus("待启动");
  await page.getByRole("navigation", { name: "主导航" }).getByRole("button", { name: "共享文件" }).waitFor();
  if (process.env.CAGE_IDLE_SCREENSHOT) await page.screenshot({path:process.env.CAGE_IDLE_SCREENSHOT});
  const idleHeight = (await row.boundingBox()).height;
  await power.click();
  await currentStep("验证代理出口", 3);
  assert.equal((await row.boundingBox()).height, idleHeight);
  assert.equal(await row.locator("strong").textContent(), "启动服务");
  await single();
  assert.equal(await power.getAttribute("aria-label"), "取消启动");
  assert.equal(await page.locator(".cc-signal").getByText(/验证代理出口/).count(), 0);
  await power.click();
  await page.getByRole("dialog", { name: "取消启动并停止环境？" }).waitFor();
  await page.keyboard.press("Escape");
  await page.getByRole("dialog").waitFor({state:"hidden"});
  await page.waitForTimeout(600);
  if (process.env.CAGE_START_SCREENSHOT) await page.screenshot({path:process.env.CAGE_START_SCREENSHOT});
  state.status.job = job("start", [step("exit"), step("services","running")]);
  await currentStep("启动应用服务", 1);
  assert.match(await progress.locator('[data-state="running"]').getAttribute("title"), /启动浏览器、编辑器与文件共享/);
  Object.assign(state.status, { vm_running: true, ready: true, local_vm_storage: true,
    safety: { gate: { mode: "closed" } }, job: job("start", [step("services"), step("attach"), step("network","skipped")], false) });
  await page.getByRole("heading", { name: "外网已暂停" }).waitFor();
  await serviceStatus("环境运行中");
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
  await currentStep("断开外网");
  state.status.job = job("stop", [step("disconnect"), step("memory", "running")]);
  await currentStep("备份记忆", 1);
  assert.equal(await row.locator("strong").textContent(), "关闭服务");
  if (process.env.CAGE_BACKUP_SCREENSHOT) await page.screenshot({path:process.env.CAGE_BACKUP_SCREENSHOT});
  await single();
  assert.equal(await power.isDisabled(), true);
  const finished = ["disconnect","memory","watcher","terminals","shares"].map(id => step(id));
  state.status.ready = false;
  state.status.job = job("stop", [...finished, step("environment","running")]);
  await currentStep("停止环境", 5);
  if (process.env.CAGE_POWER_SCREENSHOT) {
    await page.waitForTimeout(600);
    await page.screenshot({path:process.env.CAGE_POWER_SCREENSHOT});
  }
  await page.setViewportSize({width:740,height:720});
  await currentStep("停止环境", 5);
  await page.getByRole("button", {name:"收起侧栏"}).click();
  await page.setViewportSize({width:375,height:812});
  await currentStep("停止环境", 5);
  if (process.env.CAGE_NARROW_SCREENSHOT) await page.screenshot({path:process.env.CAGE_NARROW_SCREENSHOT});
  await page.setViewportSize({width:1280,height:850});
  state.status.vm_running = false;
  state.status.job = job("stop", [...finished, step("environment"), step("proxy")], false);
  await serviceStatus("环境已停止");
  assert.equal(await page.locator(".cc-power-warning").count(), 0);
  state.status.job = job("stop", [step("memory","partial"), step("proxy","running")]);
  await currentStep("停止代理");
  await progress.locator('[data-state="partial"]').filter({hasText:"部分未备份"}).waitFor();
  state.status.job = job("stop", [step("memory","partial"), step("proxy","failed")], false);
  state.status.job.error = "测试代理未能停止";
  await page.locator(".cc-power-warning").filter({hasText:"停止代理"}).waitFor();
  await serviceStatus("停止未完成");
  assert.equal(await power.getAttribute("aria-pressed"), "false");
  assert.equal(stops, 1);
  assert.equal(state.requests.some(r => r.path === "/safety/close"), false);
  assert.deepEqual(errors, []);
  console.log("PASS: one switch, startup, offline recovery, cancel, shutdown, service progress and errors");
} finally {
  await browser.close();
}
