import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { createWorkbench } from "./workbench-fixture.mjs";

const products = [
  { id: "ccbox-7d", days: 7, price_fen: 3900, revision: 1, enabled: true },
  { id: "ccbox-30d", days: 30, price_fen: 9900, revision: 1, enabled: true },
];
const orders = [];
let signedIn = true;
const { page, browser, context, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/desktop-license", route => route.fulfill({
      json: signedIn ? { state: "active", account: "buyer" } : { state: "inactive" },
    }));
    await page.route("**/api/account/online", route => route.fulfill({ json: { enabled: true, linked: false } }));
    await page.route("**/api/account/store", route => {
      const r = route.request();
      if (r.method() === "GET") return route.fulfill({ json: { products: products.filter(p => p.enabled) } });
      const { action, target, username, revision } = r.postDataJSON();
      assert.equal(username, "buyer");
      if (action === "create") {
        const product = products.find(p => p.id === target);
        if (revision !== product.revision) return route.fulfill({ status: 409, body: "商品已更新" });
        orders.unshift({ id: "example", product: { ...product }, status: "pending", created: Date.now() / 1000 });
      } else if (action === "cancel") orders.find(o => o.id === target).status = "cancelled";
      else assert.equal(action, "list");
      return route.fulfill({ json: { orders, account_expires: Date.now() / 1000 + 86400 } });
    });
  },
});

try {
  page.setDefaultTimeout(6000);
  const button = name => page.getByRole("button", { name, exact: true });
  await button("服务中心").click();
  await page.getByText("¥99", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥39");
  await page.locator(".shop-plans button").last().click();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥99");
  if (process.env.SHOP_SCREENSHOT) await page.screenshot({ path: process.env.SHOP_SCREENSHOT });

  const admin = await context.newPage();
  admin.setDefaultTimeout(6000);
  await admin.route("http://admin.test/**", route => {
    const r = route.request();
    const path = new URL(r.url()).pathname;
    if (path === "/api/session") return route.fulfill({ json: { authenticated: true, user: "operator" } });
    if (path === "/api/products") {
      if (r.method() === "GET") return route.fulfill({ json: { products } });
      const data = r.postDataJSON();
      const p = products.find(p => p.id === data.id);
      Object.assign(p, data, { revision: p.revision + 1 });
      return route.fulfill({ json: p });
    }
    const file = path === "/" ? "index.html" : path.slice(8);
    if (!["index.html","admin.js","admin.css","inter.woff2","icon.svg"].includes(file)) return route.abort();
    return route.fulfill({ path: fileURLToPath(new URL("../../cmd/ccbox-license/web/" + file, import.meta.url)) });
  });
  await admin.goto("http://admin.test/#/products");
  await admin.getByRole("button", { name: "编辑" }).last().click();
  await admin.locator("#product-price").fill("98.50");
  await admin.getByRole("button", { name: "保存商品" }).click();
  await admin.getByText("¥98.50", { exact: true }).waitFor();
  assert.equal(products[1].price_fen, 9850);
  await button("提交订单").click();
  await page.getByText("商品或账户已变更，请重新确认订单。").waitFor();
  await page.locator(".shop-total b", { hasText: "¥98.50" }).waitFor();
  assert.equal(orders.length, 0);
  await button("提交订单").click();
  await button("支付暂未开放").waitFor();
  assert.equal(await button("支付暂未开放").isDisabled(), true);
  await button("授权商城").click();
  await button("查看待支付订单").click();
  await button("取消订单").click();
  await page.getByRole("dialog").getByRole("button", { name: "取消订单", exact: true }).click();
  await page.getByText("已取消", { exact: true }).waitFor();
  await button("授权商城").click();
  await page.setViewportSize({ width: 800, height: 650 });
  signedIn = false;
  await button("刷新").click();
  await button("登录或注册 CCBox 账户").waitFor();
  assert.equal(await page.locator(".management-content").evaluate(el => el.scrollWidth > el.clientWidth), false);
  assert.equal(await button("提交订单").count(), 0);
  await button("登录或注册 CCBox 账户").click();
  await page.locator(".account-online-settings input").first().waitFor();
  await button("授权商城").click();
  for (const p of products) p.enabled = false;
  await button("刷新").click();
  await page.getByText("暂无在售商品").waitFor();
  assert.equal(await page.locator(".shop-plans").count(), 0);
  await button("兑换激活码").click();
  await button("购买或续费").click();
  await page.getByText("暂无在售商品").waitFor();
  assert.deepEqual(errors, []);
  console.log("Service center and admin pricing passed");
} finally {
  await browser.close();
}
