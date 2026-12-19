import assert from "node:assert/strict";
import fs from "node:fs/promises";
import { createWorkbench as createFixture } from "./workbench-fixture.mjs";

function createWorkbench({ beforeNavigate, ...options }) {
  return createFixture({
    ...options,
    beforeNavigate: async (page, state) => {
      await page.route("**/api/desktop-license", route => route.fulfill({ json: { state: "active" } }));
      await page.route("**/api/environment/virtualization", route => route.fulfill({ json: { ready: true } }));
      await beforeNavigate?.(page, state);
    },
  });
}

const evidence = process.env.CAGE_INITIALIZATION_EVIDENCE;
if (evidence) await fs.mkdir(evidence, { recursive: true });

{
  const ip = "203.0.113.10";
  let bindings = 0, stops = 0, starts = 0;
  let rejectBinding = true, disconnectOnStop = false, disconnected = false;
  const savedMessage = "已保存固定出口。请重启 macOS 客机，登录后重新检测。";
  const f = await createWorkbench({
    initialization: { required: true, tracked: true, started: true },
    beforeNavigate: async (page, state) => {
      state.account.guest_system = "macos";
      Object.assign(state.status, { guest_system: "macos", ready: true, vm_running: true, safety: { gate: { mode: "closed" } } });
      await page.route("**/api/status", route => disconnected
        ? route.fulfill({ status: 503, contentType: "text/plain; charset=utf-8", body: "测试：停止后连接中断" })
        : route.fulfill({ json: { ...state.status, workspace: state.settings.workspace } }));
      await page.route("**/api/macos/exit-policy", route => {
        assert.equal(route.request().method(), "POST");
        assert.deepEqual(route.request().postDataJSON(), { ip });
        bindings++;
        if (rejectBinding) return route.fulfill({ status: 409, contentType: "text/plain; charset=utf-8", body: "出口采样已过期，请重新运行联网检查" });
        state.status.job = { id: `bind-${bindings}`, kind: "settings", running: true, message: "正在保存固定出口" };
        return route.fulfill({ json: state.status.job });
      });
      await page.route("**/api/stop", route => {
        stops++;
        state.status.job = { id: `stop-${stops}`, kind: "stop", running: true, message: "正在停止客机" };
        if (disconnectOnStop) disconnected = true;
        return route.fulfill({ json: state.status.job });
      });
      await page.route("**/api/start", route => {
        assert.equal(state.status.vm_running, false, "start must wait for the accepted stop to finish");
        assert.equal(state.status.job.kind, "stop");
        assert.equal(state.status.job.running, false);
        assert.ok(!state.status.job.error);
        starts++;
        Object.assign(state.status, { ready: true, vm_running: true, job: { id: `start-${starts}`, kind: "start", running: true, message: "正在启动并检查客机" } });
        // The backend accepted the start, but its response did not reach the UI.
        return route.fulfill({ status: 502, contentType: "text/plain; charset=utf-8", body: "启动请求的响应传输中断" });
      });
    },
  });
  const { page, state } = f;
  page.setDefaultTimeout(5000);
  const bind = page.getByRole("button", { name: `绑定检测到的固定出口 ${ip}`, exact: true });
  const restart = () => page.getByRole("button", { name: /^(重启客机|启动客机)并重新检测$/ });
  const confirm = async (name) => {
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name, exact: true }).click();
  };
  try {
    await page.getByRole("heading", { name: "环境已启动，等待联网检查", exact: true }).waitFor();
    assert.equal(await bind.count(), 0, "no candidate must offer no binding");
    state.status.safety.macos_exit_candidate = { ip };
    await bind.waitFor(); // Red against the original initialization screen: the entry is missing.
    if (evidence) await page.screenshot({ path: `${evidence}/macos-exit-candidate.png`, fullPage: true });
    await bind.click();
    await page.getByRole("dialog").getByText(/保存后请重启客机并重新检测/).waitFor();
    await confirm("取消");
    assert.equal(bindings, 0, "cancel must not bind an exit");
    await bind.click(); await confirm("绑定固定出口");
    await page.getByRole("alert").filter({ hasText: "出口采样已过期" }).first().waitFor();
    assert.equal(bindings, 1);
    assert.equal(stops + starts, 0);

    rejectBinding = false;
    await bind.click(); await confirm("绑定固定出口");
    await page.getByText("正在保存固定出口", { exact: true }).waitFor();
    assert.ok(await bind.isDisabled());
    assert.equal(await restart().count(), 0, "an accepted settings job is not a saved exit");
    state.status.job = { ...state.status.job, running: false, error: "固定出口未保存：定位服务暂不可用" };
    await page.getByRole("alert").filter({ hasText: "固定出口未保存" }).first().waitFor();
    assert.equal(stops + starts, 0, "save failure must not restart");

    await bind.evaluate(button => { button.click(); button.click(); });
    await confirm("绑定固定出口");
    await page.getByText("正在保存固定出口", { exact: true }).waitFor();
    await bind.evaluate(button => { button.click(); button.click(); });
    assert.equal(bindings, 3, "duplicate clicks must not submit another binding");
    state.status.job = { ...state.status.job, running: false, message: "已完成" };
    delete state.status.safety.macos_exit_candidate;
    state.status.safety.error = savedMessage;
    await restart().waitFor();
    assert.equal(await page.getByRole("button", { name: "进入工作台", exact: true }).count(), 0);
    await page.setViewportSize({ width: 600, height: 650 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
    if (evidence) await page.screenshot({ path: `${evidence}/macos-exit-saved-compact.png`, fullPage: true });
    await page.setViewportSize({ width: 1280, height: 850 });
    await restart().click(); await confirm("取消");
    assert.equal(stops, 0, "cancel must preserve the running guest");
    await restart().click(); await confirm("重启并检查");
    await page.getByText("正在停止客机", { exact: true }).waitFor();
    assert.equal(starts, 0, "a running stop job must not start the guest");
    state.status.job = { ...state.status.job, running: false, error: "停止客机失败" };
    await page.getByRole("alert").filter({ hasText: "停止客机失败" }).first().waitFor();
    assert.equal(starts, 0, "stop failure must not start the guest");

    disconnectOnStop = true;
    await restart().click(); await confirm("重启并检查");
    await page.getByRole("alert").filter({ hasText: "停止后连接中断" }).first().waitFor();
    assert.equal(starts, 0, "lost status must not authorize a start");
    disconnected = false;
    disconnectOnStop = false;
    state.status.job = { id: "stop-2", kind: "stop", running: false, error: "停止请求中断，客机仍在运行" };
    await page.waitForFunction(() => [...document.querySelectorAll("button")].some(button => button.textContent === "重启客机并重新检测" && !button.disabled));
    await restart().click(); await confirm("重启并检查");
    await page.getByText("正在停止客机", { exact: true }).waitFor();
    assert.equal(starts, 0);
    Object.assign(state.status, { ready: false, vm_running: false, job: { id: "stop-3", kind: "stop", running: false } });
    await page.getByText("正在启动并检查客机", { exact: true }).waitFor();
    assert.equal(starts, 1);
    assert.equal(stops, 3);
    await page.getByRole("alert").filter({ hasText: "响应传输中断" }).first().waitFor();
    assert.equal(await page.getByRole("button", { name: "进入工作台", exact: true }).count(), 0);
    state.status.job = { ...state.status.job, running: false };
    state.status.safety = { gate: { mode: "open", until: new Date(Date.now() + 3600000).toISOString() } };
    await page.getByRole("button", { name: "进入工作台", exact: true }).waitFor();
    assert.equal(await restart().count(), 0, "a lost start response must not hide a later verified open gate");
    await page.reload();
    await page.getByRole("button", { name: "进入工作台", exact: true }).click();
    await page.getByRole("complementary", { name: "项目与终端" }).waitFor();
    assert.deepEqual(f.errors, []);
    console.log("PASS macOS exit: explicit binding, cancellation, save failures, stop-before-start, disconnect recovery, lost start response and network completion gate");
  } finally { await f.browser.close(); }
}

for (const [platform, hostSystem] of [["darwin", "macos"], ["windows", "windows-11"], ["linux", "ubuntu-22.04"]]) {
  const system = "debian-13";
  let starts = 0, rejectComplete = true;
  let directory = "/preview/cage-state";
  const initialDirectory = platform === "windows" ? "D:\\CCBox\\BoxData" : directory;
  const fixture = await createWorkbench({
    initialization: { required: true, tracked: true, started: false },
    clientContext: { mode: "local", connection_id: "local", client_platform: platform, server_platform: platform },
    beforeNavigate: async (page, state) => {
      // Audio is outside this initialization flow; avoid unrelated in-flight audio requests during reload.
      await page.addInitScript(() => localStorage.setItem("cage.audio", JSON.stringify({ muted: true })));
      state.status.local_vm_storage = true;
      await page.route("**/api/environment/storage", route => {
        if (route.request().method() === "POST") {
          assert.equal(route.request().postDataJSON().previous, directory);
          directory = route.request().postDataJSON().directory;
          state.status.job = { id: "storage-default", kind: "storage", running: false };
          return route.fulfill({ json: state.status.job });
        }
        return route.fulfill({ json: { directory, free_gib: 82, disk_limit_gib: 24, has_environment: false, suggested_directory: directory === "/preview/cage-state" ? initialDirectory : undefined } });
      });
      await page.route("**/api/environment/guest-systems", route => route.fulfill({ json: { fresh: true, available: true, system: hostSystem, host_match_only: platform === "darwin", linux_systems: ["ubuntu-22.04"] } }));
      await page.route("**/api/start", route => {
        starts++;
        const submitted = route.request().postDataJSON();
        assert.equal(submitted.guest_system, system);
        assert.ok(!submitted.clone_key, "fresh Debian installation must not request a host match");
        state.status.job = { id: "install-" + starts, running: true, kind: "guest-install", setup_progress: { system, phase: "image", operation: "download", label: "正在下载系统镜像", received: 25 * 1048576, total: 100 * 1048576, bytes_per_second: 1048576 }, log: "镜像下载已开始" };
        return route.fulfill({ json: state.status.job });
      });
      await page.route("**/api/environment/initialization", route => {
        const action = route.request().method() === "POST" ? route.request().postDataJSON()?.action : "";
        if (action === "complete" && rejectComplete) return route.fulfill({ status: 400, contentType: "text/plain; charset=utf-8", body: "环境网络检查尚未通过，请重新检查" });
        if (action === "install") state.initialization.started = true;
        if (action === "complete") state.initialization.required = false;
        return route.fulfill({ json: state.initialization });
      });
    },
  });
  const { page, state, errors, browser } = fixture;
  try {
    await page.getByRole("button", {name:"更改环境设置"}).click();
    assert.equal(await page.getByRole("complementary", { name: "项目与终端" }).count(), 0);
    const guest = page.locator(".guest-system-picker");
    const storage = page.getByRole("region", { name: "环境存储目录" });
    await storage.getByText("82 GiB", {exact:true}).waitFor();
    assert.equal(await storage.getByLabel("存储目录", { exact: true }).inputValue(), initialDirectory);
    await storage.getByText("系统镜像和虚拟磁盘保存在这里。建议沿用默认目录，或选择本地磁盘上的专用空文件夹。").waitFor();
    assert.equal(await storage.getByText("当前环境目录", { exact: true }).count(), 0);
    assert.equal(await storage.getByText("新存储位置", { exact: true }).count(), 0);
    await page.locator(".initialization-content").evaluate(async element => {
      await Promise.all(element.getAnimations({ subtree: true })
        .filter(animation => animation.animationName === "initialization-enter")
        .map(animation => animation.finished));
    });
    assert.match(await guest.innerText(), /Debian 13/);
    assert.equal(await guest.getByRole("combobox", { name: "客户机系统" }).count(), 0);
    if (evidence) await page.screenshot({ path: `${evidence}/${platform}-setup.png`, fullPage: true });
    await page.getByText("了解系统镜像下载方式").click();
    await page.getByText(/系统镜像通过主机网络下载.*系统代理或 TUN/).waitFor();
    if (evidence) await page.screenshot({ path: `${evidence}/${platform}-system.png`, fullPage: true });
    await page.getByRole("button", { name: "保存并进入工作台" }).click();
    await page.getByRole("heading", { name: "准备启动 CCBox" }).waitFor();
    if (evidence) await page.screenshot({ path: `${evidence}/${platform}-home.png`, fullPage: true, animations: "disabled" });
    assert.equal(await page.getByLabel("订阅链接", { exact: true }).count(), 0);
    await page.getByRole("button", { name: "首次启动 CCBox 环境" }).click();
    await page.getByRole("heading", { name: "选择你的线路" }).waitFor();
    await page.getByRole("button", { name: "上一步", exact: true }).click();
    await page.getByRole("button", { name: "更改环境设置" }).click();
    await guest.getByText("Debian 13", { exact: true }).waitFor();
    await page.getByRole("button", { name: "保存并进入工作台" }).click();
    await page.getByRole("heading", { name: "准备启动 CCBox" }).waitFor();
    assert.equal(await page.getByLabel("订阅链接", { exact: true }).count(), 0);
    await page.getByRole("button", { name: "首次启动 CCBox 环境" }).click();
    await page.getByRole("button", { name: "创建并启动环境", exact: true }).click();
    const progress = page.getByRole("region", { name: "环境安装进度" });
    await progress.getByText("25 MiB / 100 MiB", { exact: true }).waitFor();
    assert.equal(await progress.getByRole("progressbar").getAttribute("aria-valuenow"), "25");
    assert.equal(await page.getByRole("complementary", { name: "项目与终端" }).count(), 0);
    await page.reload();
    await progress.getByText("25 MiB / 100 MiB", { exact: true }).waitFor();
    assert.equal(starts, 1, "refresh must not restart the accepted installation");
    state.status.job = { ...state.status.job, running: false, error: "下载中断，已保存部分文件" };
    await progress.getByRole("alert").waitFor();
    if (evidence) await page.screenshot({ path: `${evidence}/${platform}-failed.png`, fullPage: true });
    await progress.getByRole("button", { name: "继续安装", exact: true }).click();
    await progress.getByRole("progressbar").waitFor();
    assert.equal(starts, 2);
    await page.setViewportSize({ width: 600, height: 650 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
    if (evidence) await page.screenshot({ path: `${evidence}/${platform}-progress-compact.png`, fullPage: true });
    state.status.job = { id: "install-2", kind: "start", running: false, message: "环境已启动，联网检查未通过", error: "联网检查未通过：浏览器检测通道返回 HTTP 503，外网保持关闭" };
    Object.assign(state.status, { ready: true, vm_running: true, safety: { gate: { mode: "closed" } } });
    await page.getByRole("heading", { name: "环境已启动，等待联网检查", exact: true }).waitFor();
    assert.equal(await page.getByRole("button", { name: "继续安装", exact: true }).count(), 0);
    let networkChecks = 0;
    await page.route("**/api/safety/check", route => {
      networkChecks++;
      state.status.job = { id: "retry-network", kind: "safety", running: true, message: "正在检查联网条件" };
      return route.fulfill({ json: state.status.job });
    });
    await page.getByRole("button", { name: "运行网络与隔离检查", exact: true }).click();
    await page.getByText("正在检查联网条件", { exact: true }).waitFor();
    assert.equal(networkChecks, 1);
    assert.equal(starts, 2, "network recovery must not restart installation");
    state.status.job = { id: "install-2", kind: "start", running: false };
    Object.assign(state.status, { ready: true, vm_running: true, safety: { gate: { mode: "open", until: new Date(Date.now() + 3600000).toISOString() } } });
    await page.getByRole("button", { name: "进入工作台", exact: true }).click();
    await page.getByRole("alert").filter({ hasText: "网络检查" }).waitFor();
    assert.equal(await page.getByRole("complementary", { name: "项目与终端" }).count(), 0, "server completion rejection must keep initialization visible");
    rejectComplete = false;
    await page.getByRole("button", { name: "进入工作台", exact: true }).click();
    await page.getByRole("complementary", { name: "项目与终端" }).waitFor();
    await page.evaluate(() => window.cageNativeAction("settings"));
    await page.getByRole("region", { name: "设置", exact: true }).waitFor();
    await page.reload();
    await page.getByRole("complementary", { name: "项目与终端" }).waitFor();
    await page.evaluate(() => window.cageNativeAction("quit"));
    const quitDialog = page.getByRole("dialog", { name: "退出 CCBox", exact: true });
    await quitDialog.getByRole("button", { name: "取消", exact: true }).click();
    assert.equal(await page.getByRole("heading", { name: "快速设置 CCBox" }).count(), 0);
    assert.deepEqual(errors, []);
    console.log(`PASS ${platform}: fixed Debian 13, back navigation, progress, refresh, retry and completion gate`);
  } finally { await browser.close(); }
}

{
  let location = { directory: "/preview/default-state", has_environment: false }, writes = 0, fail = true;
  const f = await createWorkbench({ initialization: { required: true, tracked: true }, beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/environment/guest-systems", route => route.fulfill({ json: { fresh: true, available: true, system: "macos", linux_systems: ["ubuntu-22.04"] } }));
    await page.route("**/api/environment/storage", route => {
      if (route.request().method() === "GET") return route.fulfill({ json: location });
      const body = route.request().postDataJSON();
      writes++;
      assert.equal(body.previous, "/preview/default-state");
      assert.equal(body.migrate, false);
      if (fail) return route.fulfill({ status: 400, contentType: "text/plain; charset=utf-8", body: "请选择专用空文件夹" });
      location = { ...location, directory: body.directory };
      state.status.job = { id: "save-storage", kind: "storage", running: false };
      return route.fulfill({ json: state.status.job });
    });
  } });
  try {
    await f.page.getByRole("button", {name:"更改环境设置"}).click();
    const input = f.page.getByLabel("存储目录", { exact: true });
    await f.page.waitForFunction(() => document.getElementById("initialization-directory")?.value === "/preview/default-state");
    assert.equal(await input.inputValue(), "/preview/default-state");
    await input.fill("/preview/chosen-state");
    assert.equal(writes, 0, "editing must not save before Next");
    await f.page.getByRole("button", { name: "保存并进入工作台" }).click();
    await f.page.getByRole("alert").filter({ hasText: "请选择专用空文件夹" }).waitFor();
    assert.equal(await input.inputValue(), "/preview/chosen-state");
    assert.equal(await f.page.getByRole("heading", { name: "选择你的线路" }).count(), 0);
    fail = false;
    await f.page.getByRole("button", { name: "保存并进入工作台" }).click();
    await f.page.getByRole("button", { name: "首次启动 CCBox 环境" }).click();
    await f.page.getByRole("heading", { name: "选择你的线路" }).waitFor();
    assert.equal(location.directory, "/preview/chosen-state");
    assert.equal(writes, 2);
    await f.page.getByRole("button", { name: "上一步", exact: true }).click();
    await f.page.getByRole("button", { name: "更改环境设置" }).click();
    await input.waitFor();
    assert.equal(await input.inputValue(), "/preview/chosen-state");
    assert.deepEqual(f.errors, []);
    console.log("PASS storage: one default-filled directory, save on Next, rejected path preserved, retry and back navigation");
  } finally { await f.browser.close(); }
}

for (const mode of ["manual", "subscription", "yaml"]) {
  let imported = false, applied = false;
  const prematureActions = [];
  const inputName = mode === "subscription" ? "proxy.example.invalid" : "本机测试代理";
  const f = await createWorkbench({ initialization: { required: true, tracked: true }, beforeNavigate: async (page, state) => {
    page.on("request", req => {
      const path = new URL(req.url()).pathname;
      if (req.method() === "POST" && /^\/api\/(start|proxy(?:\/.*)?|environment\/initialization)$/.test(path))
        prematureActions.push(path);
    });
    state.status.local_vm_storage = true;
    await page.route("**/api/environment/storage", route => route.fulfill({ json: { directory: "/preview/cage-state", has_environment: false } }));
    await page.route("**/api/environment/guest-systems", route => route.fulfill({ json: { fresh: true, available: true, system: "macos" } }));
    await page.route("**/api/proxy", route => route.fulfill({ json: { active: applied, selected: applied ? "node" : "", sources: imported ? [{ id: "source", name: inputName, nodes: [{ id: "node", name: "本机测试代理", type: "socks5" }] }] : [], port: 17896, core_available: true } }));
    for (const action of ["import", "route"]) await page.route(`**/api/proxy/${action}`, route => {
      if (action === "import") {
        const submitted = route.request().postDataJSON();
        assert.equal(submitted.name, inputName);
        assert.equal(submitted.host_download, mode === "subscription");
        imported = true;
      } else {
        assert.deepEqual(route.request().postDataJSON().node_ids, ["node"]);
        applied = true;
      }
      state.status.job = { id: action, kind: "proxy", running: false, message: "已完成" };
      return route.fulfill({ json: state.status.job });
    });
  } });
  try {
    await f.page.getByRole("button", {name:"更改环境设置"}).click();
    const { page } = f;
    await page.getByRole("button", { name: "保存并进入工作台" }).click();
    await page.getByRole("heading", { name: "准备启动 CCBox" }).waitFor();
    assert.equal(await page.getByLabel("订阅链接", { exact: true }).count(), 0);
    assert.deepEqual(prematureActions, []);
    await page.getByRole("button", { name: "首次启动 CCBox 环境" }).click();
    const importer = page.getByRole("region", { name: "导入节点", exact: true });
    const config = page.getByRole("region", { name: "配置代理", exact: true });
    await importer.waitFor();
    await config.waitFor();
    assert.deepEqual(prematureActions, []);
    assert.equal(await page.getByRole("tablist", { name: "代理管理" }).count(), 0);
    assert.equal(await page.getByRole("heading", { name: "可用节点", exact: true }).count(), 0);
    assert.equal(await page.getByRole("button", { name: "日志与诊断", exact: true }).count(), 0);
    const start = page.getByRole("button", { name: "创建并启动环境", exact: true });
    assert.equal(await start.count(), 0);
    if (mode === "manual") {
      await importer.getByRole("button", { name: "手动节点", exact: true }).click();
      await importer.getByLabel("节点名称", { exact: true }).fill("本机测试代理");
      await importer.getByLabel("服务器", { exact: true }).fill("127.0.0.1");
    } else if (mode === "subscription") {
      await importer.getByLabel("订阅链接", { exact: true }).fill("https://proxy.example.invalid/config");
      if (evidence) await page.screenshot({ path: `${evidence}/windows-proxy-import.png`, fullPage: true });
    } else {
      await page.setViewportSize({ width: 600, height: 740 });
      await importer.getByRole("button", { name: "本地 YAML", exact: true }).click();
      await importer.locator('input[type="file"]').setInputFiles({
        name: "本机测试代理.yaml", mimeType: "text/yaml",
        buffer: Buffer.from("proxies: [{name: local, type: socks5, server: 127.0.0.1, port: 1080}]"),
      });
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
    }
    await page.getByRole("button", { name: "导入并验证", exact: true }).click();
    await importer.getByRole("button", { name: "继续导入", exact: true }).waitFor();
    assert.ok(await start.isDisabled(), "import alone must not enable guest installation");
    assert.match(await config.getByRole("combobox", { name: "最终出口", exact: true }).innerText(), /本机测试代理/);
    if (evidence && mode === "yaml") await page.screenshot({ path: `${evidence}/windows-proxy-config-narrow.png`, fullPage: true });
    await config.getByRole("button", { name: "应用代理", exact: true }).click();
    await page.getByText("已完成", { exact: true }).waitFor();
    await page.waitForFunction(() => [...document.querySelectorAll('button')].some(button => button.textContent === '创建并启动环境' && !button.disabled));
    assert.deepEqual(f.errors, []);
    console.log(`PASS first proxy (${mode}): two on-page steps, selection and direct apply unlock installation`);
  } finally { await f.browser.close(); }
}
