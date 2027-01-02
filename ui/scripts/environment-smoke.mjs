import assert from "node:assert/strict";
import fs from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { checkHomeScrolling, createWorkbench } from "./workbench-fixture.mjs";

const output = new URL(
  process.env.CAGE_ENVIRONMENT_REPORT || "../../docs/test-reports/2026-10-31-environment/",
  import.meta.url,
);
await fs.mkdir(output, { recursive: true });
const { browser, page, state, errors } = await createWorkbench();
const shot = (name) =>
  page.screenshot({
    path: fileURLToPath(new URL(name + ".png", output)),
    animations: "disabled",
  });
try {
  await page.getByRole("button", { name: "共享文件", exact: true }).click();
  assert.equal(
    await page.getByRole("button", { name: "管理项目", exact: true }).isEnabled(),
    true,
  );
  assert.equal(await page.getByRole("button", { name: "添加项目", exact: true }).count(), 0);
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  assert.equal(
    await page.getByRole("button", { name: /^打开浏览器/ }).isDisabled(),
    true,
  );
  assert.equal(await page.locator(".cc-assessment .cc-shield").count(), 0);
  assert.equal(await page.locator(".recent-projects").count(), 0);
  await checkHomeScrolling(page);
  await shot("stopped");
  await page
    .getByRole("button", { name: "启动 CCBox 环境", exact: true })
    .click();
  // The shared fixture now supplies a complete report on start. Exercise the gap explicitly.
  await page.waitForResponse(response => new URL(response.url()).pathname === "/api/status" && state.status.vm_running);
  delete state.status.safety.report;
  await page.getByRole("heading", { name: "等待检测确认" }).waitFor();
  const checks = page.getByRole("region", { name: "环境检测", exact: true });
  assert.equal(await page.locator(".cc-content").getByRole("button", {name:/^(新建终端|浏览文件|打开项目|查看操作详情)$/}).count(), 0);
  state.status.job = {kind:"start", running:true, power:{steps:[{id:"services",state:"running"}]},log:"starting"};
  const gate = state.status.safety.gate;
  state.status.safety.gate = {...gate, mode:"closed"};
  await checks.getByText(/待检测 · 0 \/ 11/).waitFor();
  assert.equal(await checks.locator(".spin").count(), 0);
  assert.equal(await page.locator(".cc-content .details-link").count(), 0);
  state.status.safety.gate = {...gate, mode:"checking", until:new Date(Date.now()+60000).toISOString()};
  await checks.getByText(/检测中 · 0 \/ 11/).waitFor();
  assert.equal(await checks.locator(".spin").count(), 2);
  state.status.safety.gate = gate;
  state.status.job = {id:"start",kind:"start",running:false};
  await page.getByRole("heading", { name: "等待检测确认" }).waitFor();
  const list = checks.getByRole("list", { name: "环境检测清单" });
  assert.equal(await list.getByRole("listitem").count(), 11);
  assert.equal(await checks.getByRole("button").count(), 1);
  assert.equal(await checks.getByRole("link").count(), 0);
  await checkHomeScrolling(page);
  assert.equal(await checks.locator(".cc-shield").count(), 0, "no report yet");
  const source = await fs.readFile(new URL("../../internal/cage/safety.go", import.meta.url), "utf8");
  const ids = source.match(/var requiredSafetyChecks = [^{]+\{([^}]+)\}/)[1].match(/[a-z0-9_]+/g);
  state.status.safety.report = { id: "fixture", run_id: state.status.safety.gate.run_id, created_at: new Date().toISOString(),
    checks: ids.map(id => ({ id, title: id, critical: true, state: "passed" })) };
  await checks.locator(".cc-shield").waitFor();
  await page.getByRole("heading", { name: "CCBox 环境已就绪" }).waitFor();
  assert.equal(await list.locator('[data-result="passed"]').count(), 11);
  await checks.getByRole("button", { name: "检查详情" }).click();
  await page.getByRole("dialog", { name: "网络与隔离检查" }).waitFor();
  await page.keyboard.press("Escape");
  assert.equal(state.saves.length, 0);
  const links = await page
    .getByRole("navigation", { name: "主导航" })
    .getByRole("button")
    .allTextContents();
  assert.match(links[0], /工作台/);
  assert.match(links[1], /线路/);
  assert.ok(!links.some(link => link.includes('环境检测')));
  assert.ok(links.some(link => link.includes("浏览器")));
  assert.equal(await page.getByRole("button", { name: "停止环境", exact: true }).getAttribute("aria-pressed"), "true");
  await shot("running");
  // Desktop navigation must keep the same live sidebar, including its scroll position.
  const sidebar = page.locator(".workbench-shell > .workspace-sidebar");
  const layout = () => sidebar.evaluate(node => [
    ...[node, ...node.querySelectorAll(".sidebar-top, .sidebar-navigation button, .sidebar-scroll, .sidebar-bottom")]
      .map(item => {
        const { x, y, width, height } = item.getBoundingClientRect();
        return [x, y, width, height, getComputedStyle(item).fontSize];
      }),
    node.querySelector(".sidebar-scroll").scrollTop,
  ]);
  const baseline = await layout();
  const original = await sidebar.elementHandle();
  for (const [name, title] of [
    ["线路", "线路管理"], ["账号管理", "Claude 账号管理"],
    ["连接工具", "连接工具"],
    ["设置", "设置"], ["线路", "线路管理"], ["工作台", "CCBox 环境已就绪"],
  ]) {
    await sidebar.getByRole("button", { name, exact: typeof name === "string" }).click();
    if (name === "设置") {
      await page.getByRole("navigation", {name:"设置分组"}).waitFor();
      assert.equal(await sidebar.isVisible(), false);
      await page.getByRole("button", {name:"返回工作台", exact:true}).first().click();
      await sidebar.waitFor();
    } else {
      await page.getByRole("heading", { name: title, exact: true, level: 1 }).waitFor();
    }
    assert.ok(await original.evaluate(node => node.isConnected), title);
    assert.deepEqual(await layout(), baseline, title);
    if (name === "线路") {
      const lines = page.getByRole("region", { name: "线路管理", exact: true });
      const subscriptions = lines.getByRole("region", { name: "IP订阅", exact: true });
      const nodes = lines.getByRole("region", { name: "节点", exact: true });
      await nodes.getByRole("heading", { name: "节点", exact: true }).waitFor();
      await lines.getByRole("button", { name: /订阅来源/ }).click();
      await subscriptions.getByRole("button", { name: "添加来源" }).waitFor();
      assert.equal(await lines.getByRole("tablist").count(), 0);
      assert.equal(await lines.getByText(/^(连接|诊断)$/).count(), 0);
      assert.equal(await nodes.count(), 0, "Only the chosen management view should be visible");
      await subscriptions.getByRole("button", { name: "添加来源" }).click();
      await subscriptions.getByLabel("订阅链接", { exact: true }).waitFor();
      await subscriptions.getByRole("button", { name: "取消", exact: true }).click();
      await subscriptions.getByLabel("订阅链接", { exact: true }).waitFor({ state: "hidden" });
    }
    assert.equal(await sidebar.locator('[aria-current="page"]').count(), 1, title);
  }
  await page.getByRole("button", { name: /^打开浏览器/ }).click();
  await page.getByLabel("网页地址或搜索").waitFor();
  await page.waitForFunction(
    () =>
      document.querySelector('[aria-label="网页地址或搜索"]')?.value ===
      "https://www.google.com/",
  );
  assert.equal(state.tabs[0].url, "https://www.google.com/");
  await page.getByRole("button", { name: "浏览器菜单", exact: true }).click();
  await page.getByRole("menuitem", { name: "设置", exact: true }).click();
  await page.getByLabel("新标签页地址", { exact: true }).fill("https://example.com/start");
  assert.equal(
    await page.getByRole("button", { name: "保存并重启", exact: true }).count(),
    0,
  );
  const starts = state.requests.filter((r) => r.path === "/start").length;
  await shot("settings");
  await page.getByRole("button", { name: "保存地址", exact: true }).click();
  await page.getByText("已保存", { exact: true }).waitFor();
  await page.getByRole("button", { name: "关闭 设置", exact: true }).click();
  assert.equal(state.settings.browser_home_url, "https://example.com/start");
  assert.equal(
    state.requests.filter((r) => r.path === "/start").length,
    starts,
  );
  await page.reload();
  await page.getByRole("heading", { name: "CCBox 环境已就绪" }).waitFor();
  await page.getByRole("button", { name: /^打开浏览器/ }).click();
  await page.getByRole("button", { name: "新建网页", exact: true }).click();
  await page.waitForFunction(
    () =>
      document.querySelector('[aria-label="网页地址或搜索"]')?.value ===
      "https://example.com/start",
  );
  state.status.safety.gate.until = new Date(Date.now() - 1000).toISOString();
  await page.getByText("外网已关闭", { exact: true }).waitFor();
  await page.getByRole("button", { name: "工作台", exact: true }).click();
  await checks.waitFor();
  assert.equal(await checks.locator(".cc-shield").count(), 0);
  assert.equal(await list.locator('[data-result="passed"]').count(), 0);
  assert.match(await checks.innerText(), /恢复联网后复检 11 项/);
  assert.doesNotMatch(await checks.innerText(), /0\s*\/\s*11/);
  assert.ok(await page.getByRole("button", { name: "停止环境", exact: true }).isVisible());
  state.status.safety.report.checks.find(item => item.id === "proxy_transport").state = "failed";
  state.status.safety.error = "代理连接失败";
  await checks.getByRole("button", { name: "更换线路" }).waitFor();
  await checks.getByRole("button", { name: "重新检测" }).waitFor();
  state.status.safety.report.checks.find(item => item.id === "proxy_transport").state = "passed";
  delete state.status.safety.error;
  await checks.getByRole("alert").waitFor({ state: "hidden" });
  await shot("offline");
  state.status.ready = false;
  state.status.vm_running = false;
  await page.getByRole("heading", { name: "先启动 CCBox 环境" }).waitFor();
  assert.equal(await checks.locator(".cc-shield").count(), 0);
  await page.setViewportSize({ width: 820, height: 558 });
  await checkHomeScrolling(page);
  await shot("minimum");
  state.status.project_error = "共享文件夹连接中断。".repeat(24);
  const alert = page.getByRole("alert").filter({ hasText: "部分共享文件夹尚未连接" });
  await alert.waitFor();
  await checkHomeScrolling(page);
  delete state.status.project_error;
  await alert.waitFor({ state: "hidden" });
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
    false,
  );
  await page.getByRole("button", { name: "收起侧栏" }).click();
  await page.setViewportSize({ width: 375, height: 812 });
  await checkHomeScrolling(page);
  await shot("compact");
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
    false,
  );
  assert.deepEqual(errors, []);
  const result = {
    passed: true,
    checks: [
      "先启动环境，无需选择项目",
      "侧栏保持固定，线路页可切换节点和订阅视图",
      "有效放行时显示绿色带对钩盾牌，过期及停止时撤销",
      "默认 Google、自定义网站保存并刷新读回、下次打开生效",
      "默认网站保存无需重启",
      "820×558 和 375px 布局",
    ],
    scope: "Playwright + mock API; VM behavior is verified separately.",
  };
  await fs.writeFile(
    new URL("smoke-result.json", output),
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result));
} finally {
  await browser.close();
}
