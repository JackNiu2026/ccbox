import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const summary = "Windows 虚拟机监控程序平台（Windows Hypervisor Platform）尚未启用。";
const clientContext = { mode: "local", desktop_gateway: true, connection_id: "local", client_platform: "windows", server_platform: "windows", connection: { state: "connected" } };
for (const mode of ["full", "proxy", "resume", "lite"]) {
  const lite = mode === "lite";
  const proxy = mode === "proxy";
  const resume = mode === "resume";
  const starts = [], actions = [];
  const off = { ready: false, can_enable: true, summary, steps: ["请点击一键启用，确认 Windows 管理员授权。", "启用后请重启电脑。", "也可以手动启用 Windows 虚拟机监控程序平台。"] };
  let report = lite ? { ready: true } : off;
  const { page, browser, errors } = await createWorkbench({
    waitForReady: false, clientContext,
    initialization: { required: true, full: !lite, started: resume, lite },
    beforeNavigate: async (page, state) => {
      state.status.local_vm_storage = true;
      state.status.job.message = "已完成";
      await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "active", expires: Math.floor(Date.now()/1000)+86400 } }));
      await page.route("**/api/environment/storage", r => r.fulfill({ json: { directory: "D:\\CCBox\\BoxData", has_environment: false } }));
      await page.route("**/api/environment/guest-systems", r => r.fulfill({ json: {
        fresh: true, available: true, system: "debian-13", linux_systems: ["debian-13"],
        pending: resume ? { system: "debian-13" } : undefined,
      } }));
      await page.route("**/api/environment/virtualization", r => {
        if (r.request().method() === "POST") {
          actions.push(r.request().postDataJSON().action);
          if (actions.at(-1) === "restart") return r.fulfill({ json: { restarting: true } });
          report = { ready: false, needs_restart: true, summary: "请重启电脑。" };
        }
        return r.fulfill({ json: report });
      });
      const start = r => {
        starts.push(r.request().postDataJSON());
        if (!report.ready) return r.fulfill({
          status: 409, contentType: "text/plain; charset=utf-8",
          headers: resume ? {} : { "X-Cage-Recovery": "virtualization" },
          body: summary + (resume ? "请按客户机系统选项下方的提示处理后再安装。" : ""),
        });
        state.status.job = { id: "launch", running: true, kind: lite ? "setup" : "start", message: "正在准备虚拟机" };
        return r.fulfill({ json: state.status.job });
      };
      if (lite) await page.route("**/api/environment/initialization", r =>
        r.request().method() === "POST" && r.request().postDataJSON().action === "prepare-media" ? start(r) : r.fallback());
      await page.route("**/api/start", start);
    },
  });
  try {
    page.setDefaultTimeout(5500);
    const button = name => page.getByRole("button", { name, exact: true });
    if (lite) {
      await page.locator(".virtualization-ready").waitFor();
      report = off;
    }
    if (proxy) {
      await page.setViewportSize({ width: 1024, height: 650 });
      await button("更改环境设置").click();
      await page.locator(".virtualization-notice").waitFor();
      report = { ready: true };
      await button("重新检测").click();
      await button("保存并进入工作台").click();
      report = off;
    }
    await button(lite ? "开始安装" : resume ? "继续安装" : "首次启动 CCBox 环境").click();
    if (proxy) await button("创建并启动环境").click();
    await button("一键启用").waitFor();
    if (proxy) assert.ok(await button("一键启用").evaluate(el => el.getBoundingClientRect().bottom <= innerHeight), "repair button below viewport");
    assert.equal(await page.getByText(/客户机系统选项下方/).count(), 0);
    if (!lite && !proxy) {
      assert.equal(await page.getByText("已完成", { exact: true }).count(), 0);
      await button("上一步").click();
      await page.getByRole("heading", { name: "选择你的线路" }).waitFor();
      await button("一键启用").waitFor();
    }
    const retry = button(lite ? "开始安装" : resume ? "继续启动" : "创建并启动环境");
    assert.ok(await retry.isDisabled());
    await button("一键启用").click();
    await button("立即重启").click();
    await button("确定重启").waitFor();
    await button("取消").click();
    assert.deepEqual(actions, ["enable"]);
    assert.equal(starts.length, 1);
    if (resume) {
      await button("立即重启").click();
      await button("确定重启").click();
      await page.getByText(/电脑将在 15 秒内重启/).waitFor();
      assert.deepEqual(actions, ["enable", "restart"]);
      report = { ready: true };
      await page.reload();
      await button("继续安装").waitFor();
      assert.equal(starts.length, 1);
    } else {
      report = { ready: true };
      await button("重新检测").click();
    }
    const accepted = page.waitForResponse(r => r.request().method() === "POST" && r.url().endsWith(lite ? "/api/environment/initialization" : "/api/start"));
    await (resume ? button("继续安装") : retry).click();
    assert.ok((await accepted).ok());
    assert.deepEqual(starts[1], starts[0]);
    assert.deepEqual(errors, []);
    console.log("PASS virtualization recovery", mode);
  } finally { await browser.close(); }
}
