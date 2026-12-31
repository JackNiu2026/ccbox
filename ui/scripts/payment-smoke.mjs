import { createServer } from "vite";
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const interactive = process.env.CCBOX_PAYMENT_INTERACTIVE === "1";
const desktop = process.env.CCBOX_TEST_DESKTOP;
assert.match(desktop, /^http:\/\/127\.0\.0\.1:\d+$/);
const vite = await createServer({ server: { host: "127.0.0.1", port: 0, hmr: false, watch: null } });
let browser;
try {
  await vite.listen();
  const url = vite.resolvedUrls.local[0];
  let expiry;
  const bridge = async (route) => {
    const req = route.request();
    const response = await fetch(desktop + new URL(req.url()).pathname, {
      method: req.method(),
      headers: {
        Cookie: process.env.CCBOX_TEST_COOKIE,
        "Content-Type": "application/json",
      },
      body: req.postData(),
      redirect: "error",
    });
    const body = await response.text();
    if (response.ok && req.method() === "POST" && req.url().endsWith("/account/store")) expiry = JSON.parse(body).account_expires;
    if (!response.ok) console.error(response.status, body);
    await route.fulfill({
      status: response.status,
      body,
      contentType: response.headers.get("content-type"),
    });
  };
  const fixture = await createWorkbench({
    url,
    waitForReady: false,
    launchOptions: { headless: !interactive },
    beforeNavigate: async (page, state) => {
      state.status.local_vm_storage = true;
      await page.route("**/api/account/store", bridge);
      await page.route("**/api/account/promotions", bridge);
      await page.route("**/api/desktop-license", bridge);
    },
  });
  browser = fixture.browser;
  const { page, errors } = fixture;
  page.setDefaultTimeout(8000);
  const button = (name) => page.getByRole("button", { name, exact: true });
  const shot = async (name) => {
    if (process.env.SHOP_SCREENSHOT)
      await page.screenshot({
        path: process.env.SHOP_SCREENSHOT.replace(".png", "-" + name + ".png"),
      });
  };
  await button("产品订购").click();
  await page.getByRole("heading", { name: "产品订购", exact: true }).waitFor();
  await page.getByText("推荐", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥99");
  await shot("plans");
  let firstExpiry;
  for (const [days, price] of [
    [7, "¥39"],
    [30, "¥99"],
  ]) {
    await page
      .locator(".shop-plans button")
      .filter({ hasText: days + " 天授权" })
      .click();
    await button(days === 7 ? "立即开通" : "立即续费").click();
    if (days === 7) {
      await button("返回订单").click();
      await button("继续支付").click();
    }
    const checkout = page.locator(".shop-checkout");
    await checkout.getByText(price, { exact: true }).waitFor();
    assert.equal(await checkout.getByRole("button", { name: /微信支付/ }).isDisabled(), true);
    assert.equal(await checkout.getByRole("button", { name: /支付宝/ }).isDisabled(), true);
    await shot("checkout");
    await button("确认模拟支付").click();
    if (days === 7) {
      await button("同步授权").waitFor();
      assert.equal(await button("确认模拟支付").count(), 0);
    }
    await page.getByText("授权已生效", { exact: true }).waitFor();
    if (days === 7) firstExpiry = expiry;
    else assert.equal(expiry, firstExpiry + 30 * 86400);
    await shot("success");
    await button("查看订单").click();
    assert.equal(await page.locator(".shop-order").getByText("已支付", { exact: true }).count(), days === 7 ? 1 : 2);
    await button("服务商城").click();
    await page.locator(".shop-license").getByText(/剩余 \d+ 天/).waitFor();
    console.log("Activated", days, "days");
  }
  await button("刷新").click();
  await page.locator(".shop-license").getByText(/剩余 \d+ 天/).waitFor();
  await button("我的订单").click();
  await button("已支付").click();
  assert.equal(await page.locator(".shop-order").count(), 2);
  await page.setViewportSize({ width: 800, height: 650 });
  assert.equal(await page.locator(".management-content").evaluate((el) => el.scrollWidth > el.clientWidth), false);
  await shot("orders");
  await page.locator(".shop-order").filter({ hasText: "30 天授权" }).getByRole("button", { name: "申请退款" }).click();
  await page.getByRole("dialog").getByText(/预计退款 ¥99/).waitFor();
  await page.getByRole("dialog").getByRole("button", { name: "确认申请" }).click();
  await page.locator(".shop-order").getByText("退款审核中", { exact: true }).waitFor();
  const origin = process.env.CCBOX_TEST_ADMIN;
  assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
  const admin = await fixture.context.newPage();
  admin.setDefaultTimeout(6000);
  const login = await admin.request.post(origin + "/admin/license/api/login", {
    headers: { Origin: origin },
    data: { username: "sandbox", password: process.env.CCBOX_TEST_PASSWORD },
  });
  assert.equal(login.status(), 200);
  await admin.goto(origin + "/admin/license/#/products?tab=orders");
  await admin.getByRole("row").filter({ hasText: "30 天授权" }).getByRole("button", { name: "批准退款" }).click();
  await admin.getByRole("button", { name: "确认退款", exact: true }).click();
  await admin.getByText("已退款", { exact: true }).last().waitFor();
  await button("刷新").click();
  await button("已退款").click();
  await page.locator(".shop-order").getByText("已退款", { exact: true }).waitFor();
  assert.equal(expiry, firstExpiry);
  console.log("Refunded the unused 30-day renewal");
  const issued = await admin.request.post(origin + "/admin/license/api/codes", {
    headers: { Origin: origin },
    data: { count: 1, duration_days: 7 },
  });
  assert.equal(issued.status(), 200);
  const { codes } = await issued.json();
  await button("兑换激活码").click();
  await page.locator("#desktop-license-code").fill(codes[0]);
  await button("使用激活码续期").click();
  await page.getByText("授权已更新。", { exact: true }).waitFor();
  await page.getByRole("dialog", { name: "兑换激活码" }).getByRole("button", { name: "关闭面板" }).click();
  await page.locator(".shop-license").getByText("授权剩余 14 天", { exact: true }).waitFor();
  assert.equal(await button("我的订单").getAttribute("aria-pressed"), "true");
  assert.equal(expiry, firstExpiry + 7 * 86400);
  await button("我的服务").click();
  await page.getByText("激活码兑换", { exact: true }).first().waitFor();
  await shot("services");
  console.log("Activation code stacked on paid account");
  const publish = async (path, data) => {
    const response = await admin.request.post(origin + "/admin/license/api/" + path, {
      headers: { Origin: origin },
      data,
    });
    assert.equal(response.status(), 200, await response.text());
    return response.json();
  };
  const { checkPromotions } = await import("./promotions-smoke.mjs");
  await checkPromotions({ admin, page, button, shot, origin });
  assert.equal(expiry, firstExpiry + 7 * 86400);
  const category = await publish("categories", { name: "数字服务", enabled: true });
  await publish("products", {
    name: "模拟数字服务",
    category: category.id,
    kind: "partner",
    price_fen: 1900,
    enabled: true,
    binding: { spec: { code: "DEMO-SERVICE" }, ceiling_fen: 1300 },
  });
  await publish("products", { name: "自营测试服务", category: category.id, kind: "own", price_fen: 6000, enabled: true });
  await button("服务商城").click();
  await button("刷新").click();
  await button("数字服务").click();
  for (const name of ["模拟数字服务", "自营测试服务"]) {
    await page.locator(".shop-plans button").filter({ hasText: name }).click();
    await button("立即购买").click();
    await button("确认模拟支付").click();
    await page.getByText("模拟交付完成", { exact: true }).waitFor();
    await page.getByText(/^测试凭证 DEMO-/).waitFor();
    assert.equal(expiry, firstExpiry + 7 * 86400);
    await button("服务商城").click();
  }
  console.log("Partner and own demo deliveries, license unchanged");
  await admin.getByRole("link", { name: "商品管理", exact: true }).click();
  await admin.getByRole("link", { name: "商城设置", exact: true }).click();
  await admin.locator("#shop-recommend").selectOption("ccbox-7d");
  await admin.locator("#shop-mode").selectOption("off");
  const saved = admin.waitForResponse((r) => r.url().endsWith("/api/storefront") && r.request().method() === "POST");
  await admin.getByRole("button", { name: "保存商城设置" }).click();
  assert.equal((await saved).status(), 200);
  await button("软件授权").click();
  await button("刷新").click();
  await page.locator(".shop-summary").getByText(/商城暂停下单/).waitFor();
  assert.equal(await page.getByRole("button", { name: /激活码/ }).count(), 1);
  assert.equal(await button("立即续费").count(), 0);
  await page.locator(".shop-plans button").filter({ hasText: "7 天授权" }).getByText("推荐").waitFor();
  await publish("storefront", { recommended: "ccbox-30d", paused: false });
  await button("刷新").click();
  await button("立即续费").waitFor();
  console.log("Admin recommendation, pause and resume passed");
  assert.deepEqual(errors, []);
  if (interactive) {
    await button("服务商城").click();
    console.log("Sandbox ready. Close the browser to end the session.");
    await page.waitForEvent("close", { timeout: 0 });
  }
} finally {
  await browser?.close();
  await vite.close();
}
