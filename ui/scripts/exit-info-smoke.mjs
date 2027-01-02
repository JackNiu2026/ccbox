import assert from "node:assert/strict";
import { checkHomeScrolling, createWorkbench } from "./workbench-fixture.mjs";

const proxy = {
  sources: [
    {
      id: "s",
      name: "示例订阅",
      nodes: [
        { id: "a", name: "洛杉矶 01", type: "socks5" },
        { id: "b", name: "东京 02", type: "http" },
        { id: "c", name: "新加坡 03", type: "ssh" },
      ],
    },
  ],
  selected: "a",
  route: ["a"],
  active: true,
  revision: "v1",
  network_open: true,
  running: true,
  core_available: true,
  port: 17896,
};
const now = new Date().toISOString();
const ip = "203.0.113.42";
const loc = { country: "美国", region: "加利福尼亚州", city: "洛杉矶", timezone: "America/Los_Angeles" };
let records = [
  {
    id: "old",
    name: "东京工作区",
    ip: "192.0.2.20",
    route: ["c", "b"],
    country: "日本",
    city: "东京",
    timezone: "Asia/Tokyo",
    verified_at: now,
  },
  {
    id: "other",
    name: "备用出口",
    ip: "198.51.100.8",
    route: ["missing"],
    country: "新加坡",
    verified_at: now,
  },
];
let lookups = 0,
  failNext = false,
  changes = 0;
const { page, browser, state, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    const checks =
      "guest_settings filesystem_boundary egress_policy management_boundary ipv6_policy udp_policy proxy_transport dns_transport browser_settings fail_closed exit_consistency"
        .split(" ")
        .map((id) => ({ id, critical: true, state: "passed" }));
    Object.assign(state.status, {
      ready: true,
      vm_running: true,
      exit_management: true,
      location: { ip, ...loc },
      safety: {
        exit_ip: ip,
        verified_at: now,
        report: { id: "ok", run_id: "run", checks, created_at: now },
        gate: {
          mode: "open",
          policy_verified: true,
          run_id: "run",
          configuration: "config",
          until: new Date(Date.now() + 360000).toISOString(),
        },
      },
    });
    state.settings.timezone = loc.timezone;
    state.status.local_vm_storage = true;
    await page.route("**/api/proxy", (r) => r.fulfill({ json: proxy }));
    await page.route("**/api/proxy/delay", (r) => r.fulfill({ json: { delay: 128 } }));
    await page.route("**/api/proxy/route", (r) => {
      changes++;
      return r.fulfill({ status: 400 });
    });
    await page.route("**/api/proxy/quality", (r) => {
      lookups++;
      const current = state.status.safety.exit_ip;
      assert.deepEqual(r.request().postDataJSON(), { ip: current, run_id: "run", revision: "v1" });
      if (failNext) {
        failNext = false;
        return r.fulfill({ status: 502, body: "暂时无法获取 IPPure 数据，请稍后重试" });
      }
      return r.fulfill({
        json: {
          ip: current,
          ...(current === ip ? loc : { country: "日本", city: "东京" }),
          checked_at: now,
          fraudScore: current === ip ? 12 : 5,
          asn: current === ip ? 64500 : 64501,
          asOrganization: "Example Network",
          isResidential: current === ip,
          isBroadcast: current !== ip,
        },
      });
    });
    await page.route("**/api/proxy/exits", (r) => {
      if (r.request().method() === "POST") {
        const data = r.request().postDataJSON();
        if (data.action === "save")
          records.unshift({ id: "new", name: data.name, ip: data.ip, route: ["a"], verified_at: now, ...loc });
        if (data.action === "rename") records.find((x) => x.id === data.id).name = data.name;
        if (data.action === "remove") records = records.filter((x) => x.id !== data.id);
        if (data.action === "refresh") records.find((x) => x.id === data.id).route = proxy.route;
      }
      return r.fulfill({ json: records });
    });
  },
});
const btn = (name) => page.getByRole("button", { name, exact: true });
const shot = (name) =>
  process.env.CCBOX_EXIT_REPORT &&
  page.screenshot({ path: process.env.CCBOX_EXIT_REPORT + "/" + name + ".png", animations: "disabled" });
const fits = async () =>
  assert.equal(
    await page
      .locator(".cc-lines .settings-content, .cc-scroll")
      .first()
      .evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
    true,
  );
try {
  page.setDefaultTimeout(7000);
  const overview = page.locator(".cc-overview");
  const quality = overview.locator(".ip-home");
  const launchers = page.getByRole("group", { name: "客户端" });
  await quality.getByText("12").waitFor();
  assert.equal(await page.getByRole("dialog").count(), 0);
  await overview.getByText("美国 · 洛杉矶").waitFor();
  await overview.getByText("洛杉矶 01").waitFor();
  await overview.getByText("128 ms").first().waitFor();
  await overview.getByText(ip, { exact: true }).waitFor();
  assert.deepEqual(await launchers.locator(".platform-toggle").allTextContents(), ["Claude"]);
  assert.equal(lookups, 1);
  await shot("home-auto-query");
  await overview.getByRole("button", { name: /出口 IP 203/ }).click();
  await btn("保存 IP").click();
  assert.equal(lookups, 1);
  const name = page.getByLabel("出口名称", { exact: true });
  await name.fill("主力线路");
  await btn("保存").click();
  await btn("IP 已保存").waitFor();
  assert.equal(records.length, 3);
  await btn("重新查询").click();
  await btn("重新查询").waitFor();
  assert.equal(await page.getByRole("dialog").count(), 0);
  assert.equal(lookups, 2);
  await page.getByText("AS64500").waitFor();
  await fits();
  await shot("lines");
  await page.getByRole("article").getByText(ip, { exact: true }).waitFor();
  const top = page.getByRole("region", { name: "出口 IP 详情" });
  await top.getByText("原生 · 住宅", { exact: true }).waitFor();
  assert.equal(await top.getByRole("button", { name: "复制 IP" }).count(), 1);
  assert.doesNotMatch(await top.innerText(), /IPPure/);
  await top.getByText(ip, { exact: true }).waitFor();
  await btn("重命名 主力线路").click();
  await name.fill("开发线路");
  await btn("保存").click();
  await btn("重命名 开发线路").waitFor();
  assert.equal(records[0].id, "new");
  const search = page.getByLabel("搜索已保存 IP");
  await search.fill("东京");
  assert.equal(await page.getByRole("article").count(), 1);
  await search.fill("");
  await btn("移除 备用出口").click();
  await page.getByRole("dialog").getByRole("button", { name: "移除", exact: true }).click();
  await page.getByText("备用出口", { exact: true }).waitFor({ state: "hidden" });
  await page.setViewportSize({ width: 820, height: 740 });
  await fits();
  await shot("compact");
  await page
    .getByRole("article")
    .filter({ hasText: "东京工作区" })
    .getByRole("button", { name: "载入线路" })
    .click();
  await btn("确认切换线路").waitFor();
  assert.equal(changes, 0);
  await btn("撤销修改").click();
  await btn("工作台").click();
  await quality.getByText("12").waitFor();
  assert.deepEqual(await quality.locator(".ip-traits > span").allTextContents(), ["原生", "住宅"]);
  assert.doesNotMatch(await quality.innerText(), /IPPure/);
  assert.deepEqual(await launchers.locator(".platform-toggle").allTextContents(), ["Claude"]);
  await fits();
  await shot("home-compact");
  const previousJob = state.status.job;
  state.status.job = { id: "started", kind: "start", running: false, log: "started" };
  await page.waitForResponse(response => new URL(response.url()).pathname === "/api/status");
  assert.equal(await page.locator(".cc-content .details-link").count(), 0);
  await page.setViewportSize({ width: 820, height: 520 });
  await checkHomeScrolling(page);
  state.status.job = previousJob;
  await page.setViewportSize({ width: 1280, height: 850 });
  await page.getByText("128 ms").first().waitFor();
  await shot("home");
  await page.emulateMedia({ colorScheme: "dark" });
  await shot("home-dark");
  await page.emulateMedia({ colorScheme: "light" });
  state.status.safety.exit_ip = "203.0.113.43";
  await quality.getByText("12").waitFor({ state: "hidden" });
  await quality.getByText("机房").waitFor();
  assert.equal(lookups, 3);
  await overview.getByText("日本 · 东京", { exact: true }).waitFor();
  assert.ok(!(await overview.innerText()).includes("美国 · 洛杉矶"));
  await btn("查看出口 IP 详情").click();
  await page.getByText("地址已变化", { exact: true }).waitFor();
  await top.getByText("AS64501").waitFor();
  await top.getByText("广播 · 机房", { exact: true }).waitFor();
  await btn("工作台").click();
  await quality.getByText("机房").waitFor();
  assert.deepEqual(await quality.locator(".ip-traits > span").allTextContents(), ["广播", "机房"]);
  await overview.getByText("203.0.113.43", { exact: true }).waitFor();
  await overview.getByText("128 ms").first().waitFor();
  await shot("home-datacenter");
  await btn("查看出口 IP 详情").click();
  state.status.safety.exit_ip = "192.0.2.20";
  await btn("更新记录线路").click();
  await page.getByRole("dialog").getByRole("button", { name: "更新记录线路" }).click();
  await btn("IP 已保存").waitFor();
  assert.deepEqual(records.find((x) => x.id === "old").route, ["a"]);
  assert.equal(changes, 0);
  await btn("工作台").click();
  await overview.getByText("192.0.2.20", { exact: true }).waitFor();
  await quality.getByText("5", { exact: true }).waitFor();
  assert.equal(lookups, 4);
  await btn("查看出口 IP 详情").click();
  const automatic = page.getByRole("checkbox", { name: /自动查询 IP 质量/ });
  assert.equal(await automatic.count(), 0);
  assert.equal(await page.getByText("查询服务会看到当前线路的出口 IP。").count(), 0);
  // Respect a previous opt-out even without the old checkbox.
  await page.evaluate(() => localStorage.setItem("ccbox:auto-ip-quality","false"));
  await page.reload();
  await quality.getByText("待查询").waitFor();
  assert.equal(lookups, 4);
  await btn("查看出口 IP 详情").click();
  failNext = true;
  await btn("查询 IP 质量").click();
  await top.getByText("暂不可用").waitFor();
  assert.equal(await page.getByRole("dialog").count(), 0);
  await btn("查询 IP 质量").click();
  await top.getByText("广播 · 机房", { exact: true }).waitFor();
  assert.equal(await page.getByRole("dialog").count(), 0);
  assert.equal(lookups, 6);
  await btn("工作台").click();
  delete state.status.safety.exit_ip;
  await quality.getByText("等待出口验证").waitFor();
  assert.doesNotMatch(await overview.innerText(), /192\.0\.2\.20|203\.0\.113\.42/, "never fall back to stale location IP");
  assert.equal(lookups, 6);
  assert.deepEqual(errors, []);
  console.log("PASS: verified IP, automatic lookup, no confirmation, manual refresh, full addresses, origin and type, exit records, route draft and changed IP");
} finally {
  await browser.close();
}
