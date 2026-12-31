import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench();
try {
  let starts = 0;
  await page.route("**/api/start", (route) => {
    starts++;
    state.status.job = { id: "setup-" + starts, kind: "start", running: true, power: { steps: [{ id: "tools", state: "running" }] }, message: "正在准备基础环境",
      setup_progress: { phase: "tools", label: "下载开发工具", received: 25 * 1048576, total: 100 * 1048576 } };
    return route.fulfill({ json: state.status.job });
  });
  await page.getByRole("button", { name: "启动 CCBox 环境", exact: true }).click();
  const panel = page.getByRole("region", { name: "首次环境安装" });
  const bar = panel.getByRole("progressbar");
  await panel.getByText("25 MiB / 100 MiB").waitFor();
  assert.equal(await bar.getAttribute("aria-valuenow"), "25");
  assert.match(await panel.locator('[aria-current="step"]').innerText(), /软件安装/);
  await panel.getByRole("button", { name: "操作详情" }).click();
  await page.getByRole("dialog").waitFor();
  await page.keyboard.press("Escape");
  if (process.env.CAGE_SETUP_SCREENSHOT) await page.screenshot({ path: process.env.CAGE_SETUP_SCREENSHOT, animations: "disabled" });
  state.status.job.setup_progress = { phase: "tools", label: "下载 code-server", received: 8 * 1048576 };
  await panel.getByText("已接收 8 MiB").waitFor();
  assert.equal(await bar.getAttribute("aria-valuenow"), null);
  state.status.job.setup_progress = { phase: "packages", label: "正在安装 Linux 基础软件包" };
  state.status.job.install_activity = { elapsed: 92, quiet: 3 };
  await panel.getByText("已用时 01:32").waitFor();
  const spinner = panel.locator(".cc-install-icon .spin");
  await spinner.waitFor();
  assert.equal(await spinner.evaluate(el => el.getAnimations().some(a => a.playState === "running")), true);
  await panel.getByText("3 秒前收到安装反馈").waitFor();
  await panel.locator(".setup-meter-active").waitFor();
  assert.equal(await bar.getAttribute("aria-valuenow"), null);
  if (process.env.CAGE_SETUP_SCREENSHOT) await page.screenshot({ path: process.env.CAGE_SETUP_SCREENSHOT.replace(".png", "-packages.png") });
  state.status.job.install_activity = { elapsed: 149, quiet: 60 };
  await panel.getByText("已有 01:00 未收到新反馈，可查看操作详情").waitFor();
  assert.equal(await spinner.count(), 1, "still waiting for a running job");
  assert.equal(await panel.locator(".setup-meter-active").count(), 0);
  state.status.job.install_activity = { elapsed: 150, quiet: 0 };
  state.status.job.setup_progress = { phase: "services", label: "正在配置浏览器与终端" };
  await panel.getByRole("heading", { name: "正在配置浏览器与终端" }).waitFor();
  await panel.locator(".setup-meter-active").waitFor();
  await panel.getByText("刚刚收到安装反馈").waitFor();
  assert.equal(await bar.getAttribute("aria-valuenow"), null);
  assert.equal(await panel.locator(".setup-transfer-bytes").count(), 0);
  const offline = route => route.fulfill({ status: 503, body: "暂时无法获取安装状态" });
  await page.route("**/api/status", offline);
  await panel.getByText("连接已中断，等待重新连接以确认安装状态").waitFor();
  assert.equal(await spinner.count(), 0);
  assert.equal(await panel.locator(".setup-meter-active").count(), 0);
  await page.unroute("**/api/status", offline);
  await panel.locator(".setup-meter-active").waitFor();
  await panel.getByRole("button", { name: "停止安装" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "取消" }).click();
  assert.equal(state.requests.filter(r => r.path === "/stop").length, 0);
  await page.setViewportSize({ width: 600, height: 600 });
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
  state.status.job = { ...state.status.job, running: false, error: "下载重试次数已用尽，未完成文件已保存" };
  await panel.getByRole("alert").waitFor();
  assert.equal(await spinner.count(), 0);
  assert.equal(await bar.count(), 0);
  assert.match(await panel.getByRole("alert").innerText(), /下载重试次数已用尽，未完成文件已保存/);
  assert.equal(starts, 1);
  await panel.getByRole("button", { name: "重试安装" }).click();
  await panel.getByText("25 MiB / 100 MiB").waitFor();
  assert.equal(starts, 2);
  state.status.job = { ...state.status.job, running: false, error: "下载再次中断，未完成文件已保存" };
  await panel.getByRole("alert").waitFor();
  await panel.getByRole("button", { name: "重试安装" }).click();
  await panel.getByText("25 MiB / 100 MiB").waitFor();
  assert.equal(starts, 3);
  await panel.getByRole("button", { name: "停止安装" }).click();
  const stopped = page.waitForRequest("**/api/stop");
  await page.getByRole("dialog").getByRole("button", { name: "停止安装" }).click();
  await stopped;
  assert.deepEqual(errors, []);
  console.log("PASS: measured bytes and percent, unknown size, phase only, details, compact layout, cancel and retry.");
} finally { await browser.close(); }

{
  const {browser,page,state,errors} = await createWorkbench();
  try {
    state.status.job = {id:"mac-install",kind:"guest-install",running:true,message:"正在安装所选客户机系统…",setup_progress:{system:"macos",operation:"download",phase:"image",label:"正在下载 macOS 系统镜像",received:8*1024**3,total:20*1024**3,bytes_per_second:26*1024**2}};
    const panel = page.getByRole("region",{name:"环境安装进度"});
    const bar = panel.getByRole("progressbar");
    await panel.getByText("8 GiB / 20 GiB",{exact:true}).waitFor();
    await panel.getByText("· 26 MiB/s",{exact:true}).waitFor();
    assert.equal(await bar.getAttribute("aria-valuenow"),"40");
    if (process.env.CAGE_SETUP_NATIVE_SCREENSHOT) await page.screenshot({path:process.env.CAGE_SETUP_NATIVE_SCREENSHOT,animations:"disabled"});
    await page.reload();
    await panel.getByText("8 GiB / 20 GiB",{exact:true}).waitFor();
    assert.equal(await bar.getAttribute("aria-valuenow"),"40");
    state.status.job.setup_progress = {...state.status.job.setup_progress,operation:"verify",label:"正在校验 macOS 系统镜像",received:0};
    await panel.getByRole("heading",{name:"正在校验 macOS 系统镜像"}).waitFor();
    assert.equal(await bar.getAttribute("aria-valuenow"),"0");
    assert.equal(await panel.getByText(/MiB\/s/).count(),0);
    state.status.job.setup_progress = {system:"macos",phase:"packages",label:"正在安装 macOS 系统"};
    await panel.getByRole("heading",{name:"正在安装 macOS 系统"}).waitFor();
    assert.equal(await panel.locator('[aria-current="step"]').textContent(),"系统安装");
    assert.equal(await bar.getAttribute("aria-valuenow"),null);
    await page.setViewportSize({width:375,height:812});
    await page.getByRole("button",{name:"收起侧栏",exact:true}).click();
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
    if (process.env.CAGE_SETUP_MOBILE_SCREENSHOT) await page.screenshot({path:process.env.CAGE_SETUP_MOBILE_SCREENSHOT,animations:"disabled"});
    state.status.job = {...state.status.job,running:false,error:"安装中断，原文件和磁盘已保留"};
    await panel.getByRole("alert").waitFor();
    let submitted;
    await page.route("**/api/start",route=>{
      submitted = route.request().postDataJSON();
      state.status.job = {...state.status.job,running:true,error:""};
      return route.fulfill({json:state.status.job});
    });
    const response = page.waitForResponse("**/api/start");
    await panel.getByRole("button",{name:"继续安装"}).click();
    await response;
    assert.equal(submitted.guest_system,"macos");
    assert.deepEqual(errors,[]);
    console.log("PASS: native image bytes, percent, measured rate, refresh, separate verification, install stage, 375px layout and native retry.");
  } finally {await browser.close();}
}

{
  const { browser, page } = await createWorkbench({
    waitForReady: false,
    initialization: { required: true, tracked: true, started: true, prepared: true },
    beforeNavigate: async (page, state) => {
      await page.addInitScript(() => {
        if (!localStorage.getItem("ccbox-interface-language")) localStorage.setItem("ccbox-interface-language", "ar");
      });
      state.status.job = { id: "boot-error", kind: "start", running: false,
        error: "启动 Linux 基础环境失败：虚拟机后台在环境就绪前退出。请打开“操作详情”查看启动记录。若继续安装仍失败，可从安装页底部的“日志与诊断”导出诊断包。",
        setup_progress: { phase: "image", operation: "boot", label: "正在启动 Linux 基础环境" } };
      await page.route("**/api/desktop-license", route => route.fulfill({ json: { state: "active" } }));
    },
  });
  try {
    const language = page.locator(".cc-install-banner select");
    await language.waitFor();
    assert.deepEqual(await language.locator("option").allTextContents(), ["简体中文", "繁體中文", "English"]);
    await page.waitForFunction(() => localStorage.getItem("ccbox-interface-language") === "zh-CN");
    await page.getByRole("heading", { name: "Linux 基础环境启动失败" }).waitFor();
    await language.selectOption("en");
    await page.locator("html[lang=en]").waitFor();
    await page.getByRole("heading", { name: "Could not start the base Linux environment" }).waitFor();
    await page.getByText(/the virtual machine process exited before the environment was ready/).waitFor();
    await page.getByRole("button", { name: "Continue installation", exact: true }).waitFor();
    await page.reload();
    await page.locator("html[lang=en]").waitFor();
    await language.selectOption("zh-TW");
    await page.getByRole("button", { name: "繼續安裝", exact: true }).waitFor();
    await language.selectOption("zh-CN");
    await page.locator("html[lang=zh-CN]").waitFor();
    await page.getByRole("button", { name: "继续安装", exact: true }).waitFor();
    console.log("PASS: three interface languages, legacy locale migration, English persistence, and translated Linux boot recovery");
  } finally { await browser.close(); }
}

{
  const { browser, page, state, errors } = await createWorkbench({
    initialization: { required: true, tracked: true, started: true },
    clientContext: { mode: "local", connection_id: "local", client_platform: "windows", server_platform: "windows" },
    beforeNavigate: async (page, state) => {
      await page.route("**/api/desktop-license", route => route.fulfill({ json: { state: "active" } }));
      await page.route("**/api/environment/guest-systems", route => route.fulfill({ json: { pending: { system: "windows-11" } } }));
      state.status.job = { id: "windows-install", kind: "guest-install", running: false,
        setup_progress: { system: "windows-11", phase: "packages", operation: "oobe", label: "请在虚拟机连接窗口完成 Windows 首次设置" } };
    },
  });
  try {
    const panel = page.getByRole("region", { name: "环境安装进度" });
    await panel.getByText(/虚拟机连接（VMConnect）窗口/).waitFor();
    assert.equal(await panel.getByRole("progressbar").count(), 0);
    assert.equal(await panel.getByRole("button", { name: "停止安装" }).count(), 0);
    await page.reload();
    const resume = panel.getByRole("button", { name: "已进入桌面，继续安装" });
    await resume.waitFor();
    let submitted;
    await page.route("**/api/start", route => {
      submitted = route.request().postDataJSON();
      state.status.job = { ...state.status.job, running: true,
        setup_progress: { system: "windows-11", phase: "packages", operation: "credentials", label: "请在安装窗口输入客机管理员账户" } };
      return route.fulfill({ json: state.status.job });
    });
    await resume.click();
    await panel.getByText(/请保持该窗口开启/).waitFor();
    assert.equal(submitted.guest_system, "windows-11");
    assert.equal(await resume.count(), 0);
    for (const [operation, phase, label] of [["media", "image", "正在下载并校验客机开发组件"], ["tools", "tools", "正在安装客机应用和开发工具"], ["services", "services", "正在完成客机配置"]]) {
      state.status.job.setup_progress = { system: "windows-11", phase, operation, label };
      await panel.getByRole("heading", { name: label }).waitFor();
      await panel.getByText(/请保持 PowerShell 安装窗口开启/).waitFor();
    }
    await page.setViewportSize({ width: 600, height: 650 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
    if (process.env.CAGE_SETUP_WINDOWS_SCREENSHOT) await page.screenshot({ path: process.env.CAGE_SETUP_WINDOWS_SCREENSHOT, animations: "disabled" });
    state.status.job.setup_progress = { system: "macos", phase: "tools", label: "正在安装客机应用和开发工具" };
    await panel.getByText(/请保持 PowerShell 安装窗口开启/).waitFor({ state: "hidden" });
    assert.deepEqual(errors, []);
    console.log("PASS: Windows OOBE resume, refresh, guest credentials, component phases and platform-specific guidance.");
  } finally { await browser.close(); }
}
