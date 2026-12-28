import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { createWorkbench } from "./workbench-fixture.mjs";

const products = [
  { id: "ccbox-7d", days: 7, price_fen: 3900, revision: 1, enabled: true },
  { id: "ccbox-30d", days: 30, price_fen: 9900, revision: 1, enabled: true },
];
const categories = [{ id: "licenses", name: "软件授权", enabled: true, revision: 1 }];
for (const p of products) Object.assign(p, { kind: "license", category: "licenses" });
const orders = [];
let signedIn = true;
let trial = false;
let mock = true;
let releaseCatalog, releaseOrders;
const catalogReady = new Promise(resolve => { releaseCatalog = resolve; });
const ordersReady = new Promise(resolve => { releaseOrders = resolve; });
const { page, browser, context, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/desktop-license", route => route.fulfill({
      json: trial ? { state: "trial", remaining: 3661 } : signedIn ? { state: "active", account: "buyer", account_expires: Date.now() / 1000 + 7 * 86400 } : { state: "inactive" },
    }));
    await page.route("**/api/account/online", route => route.fulfill({ json: { enabled: true, linked: false } }));
    await page.route("**/api/account/store", async route => {
      const r = route.request();
      if (r.method() === "GET") await catalogReady;
      else if (r.postDataJSON().action === "list") await ordersReady;
      if (r.method() === "GET") return route.fulfill({ json: { categories, products: products.filter(p => p.enabled), mock_payments: mock } });
      const { action, target, username, revision } = r.postDataJSON();
      assert.equal(username, "buyer");
      if (action === "create") {
        const product = products.find(p => p.id === target);
        if (revision !== product.revision) return route.fulfill({ status: 409, body: "商品已更新" });
        orders.unshift({ id: "example", product: { ...product }, status: "pending", created: Date.now() / 1000, expires:Date.now()/1000+1800 });
      } else if (action === "cancel") orders.find(o => o.id === target).status = "cancelled";
      else assert.equal(action, "list");
      return route.fulfill({ json: { orders, mock_payments:mock,account_expires: Date.now() / 1000 + 86400 } });
    });
  },
});

try {
  page.setDefaultTimeout(6000);
  const button = name => page.getByRole("button", { name, exact: true });
  await button("设置").click();
  await page.getByRole("navigation", { name: "设置分组" }).waitFor();
  assert.equal(await button("授权").count(), 0);
  await button("返回工作台").first().click();
  await button("产品订购").click();
  await page.locator(".shop-hero").waitFor();
  const summary = page.locator(".shop-license");
  await summary.getByText("剩余 7 天").waitFor();
  await button("兑换激活码").click();
  const dialog = page.getByRole("dialog", { name: "兑换激活码" });
  await dialog.locator("#desktop-license-code").waitFor();
  await page.keyboard.press("Escape");
  await dialog.waitFor({ state: "hidden" });
  assert.equal(await page.locator(".settings-page").count(), 0);
  releaseCatalog();
  await page.getByText("¥99", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-summary button.primary").count(), 0);
  releaseOrders();
  await button("立即续费").waitFor();
  await summary.getByText("剩余 1 天").waitFor();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥39");
  await page.locator(".shop-plans button").last().click();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥99");
  const capture = async (screen, name) => {
    if (process.env.SHOP_SCREENSHOT) await screen.screenshot({ animations: "disabled", path: process.env.SHOP_SCREENSHOT.replace(".png", "-" + name + ".png") });
  };
  await page.mouse.move(0, 0);
  await capture(page, "home");

  const admin = await context.newPage();
  admin.setDefaultTimeout(6000);
  await admin.route("http://admin.test/**", route => {
    const r = route.request();
    const path = new URL(r.url()).pathname;
    if (path === "/api/session") return route.fulfill({ json: { authenticated: true, user: "operator", role:"owner" } });
    if (path === "/api/categories") {
      const item = { ...r.postDataJSON(), revision: 1, id: "tools" };
      categories.push(item);
      return route.fulfill({ json: item });
    }
    if (path === "/api/supplier") {
      const replies = {
        items: [{ name: "供货分类", children: [{ name: "云端工具", code: "TOOL" }] }],
        detail: { name: "云端工具", code: "TOOL", price_selection: { sku: { "时长": "月付" } } },
        quote: { stock: 10, cost_fen: 1200 },
      };
      return route.fulfill({ json: replies[r.postDataJSON().action] });
    }
    if (path === "/api/products") {
      if (r.method() === "GET") return route.fulfill({ json: { products, categories, configured: true } });
      const data = r.postDataJSON();
      if (!data.id) {
        const item = { ...data, id: "item" + products.length, revision: 1 };
        products.push(item);
        return route.fulfill({ json: item });
      }
      const p = products.find(p => p.id === data.id);
      Object.assign(p, data, { revision: p.revision + 1 });
      return route.fulfill({ json: p });
    }
    const file = path === "/" ? "index.html" : path.slice(8);
    if (!["index.html","admin.js","business.js", "workspace.js", "security.js","admin.css","inter.woff2","icon.svg"].includes(file)) return route.abort();
    return route.fulfill({ path: fileURLToPath(new URL("../../cmd/ccbox-license/web/" + file, import.meta.url)) });
  });
  await admin.goto("http://admin.test/#/products");
  await admin.getByRole("button", { name: "编辑" }).last().click();
  await admin.locator("#product-price").fill("98.50");
  await admin.getByRole("button", { name: "保存商品" }).click();
  await admin.getByText("¥98.50", { exact: true }).waitFor();
  assert.equal(products[1].price_fen, 9850);
  await button("立即续费").click();
  await page.getByText("商品或账户已变更，请重新确认订单。").waitFor();
  await page.locator(".shop-total b", { hasText: "¥98.50" }).waitFor();
  assert.equal(orders.length, 0);
  await button("立即续费").click();
  await button("确认模拟支付").waitFor();
  await button("服务商城").click();
  await button("继续支付").click();
  await button("返回订单").click();
  await button("取消订单").click();
  await page.getByRole("dialog").getByRole("button", { name: "取消订单", exact: true }).click();
  await page.locator(".shop-order").getByText("已取消", { exact: true }).waitFor();
  await button("服务商城").click();
  const manage = name => admin.getByRole("button", { name, exact: true });
  await admin.getByRole("link", { name: "商品分类", exact: true }).click();
  await manage("新增分类").click();
  await admin.locator("#shop-name").fill("数字服务");
  await admin.locator("#product-sale").selectOption("on");
  await manage("保存分类").click();
  await admin.getByText("数字服务", { exact: true }).waitFor();
  await admin.getByRole("link", { name: "商品列表", exact: true }).click();
  await manage("新增自营商品").click();
  await admin.locator("#shop-name").fill("环境配置指导");
  await admin.locator("#shop-category").selectOption("tools");
  await admin.locator("#product-price").fill("59");
  await admin.locator("#product-sale").selectOption("on");
  await manage("保存商品").click();
  await admin.getByText("环境配置指导").waitFor();
  await admin.getByRole("link", { name: "供应商商品", exact: true }).click();
  await manage("读取供货目录").click();
  await manage("选择规格").click();
  await manage("核对库存与报价").click();
  await admin.getByText(/采购价 ¥12/).waitFor();
  await admin.locator("#shop-category").selectOption("tools");
  await admin.locator("#product-price").fill("19");
  await admin.locator("#product-sale").selectOption("on");
  await manage("保存商品").click();
  await admin.getByText("云端工具", { exact: true }).waitFor();
  assert.equal(products[3].binding.spec.sku["时长"], "月付");
  await admin.locator(".toast").first().waitFor({state: "hidden"});
  await admin.getByRole("button", { name: "编辑" }).nth(1).click();
  await admin.locator("#product-price").fill("99");
  await manage("保存商品").click();
  await admin.getByText("¥99.00", { exact: true }).waitFor();
  await admin.locator(".toast").first().waitFor({state: "hidden"});
  await capture(admin, "admin");
  await button("刷新").click();
  await button("数字服务").click();
  assert.equal(await page.locator(".shop-plans button").count(), 2);
  await page.getByPlaceholder("搜索商品").fill("云端");
  assert.equal(await page.locator(".shop-plans button").count(), 1);
  assert.equal(await page.locator(".shop-total b").textContent(), "¥19");
  await page.getByPlaceholder("搜索商品").fill("");
  await button("全部").click();
  await capture(page, "catalog");
  await page.setViewportSize({ width: 800, height: 650 });
  await capture(page, "compact");
  await button("软件授权").click();
  mock=false;
  await button("刷新").click();
  await page.locator(".shop-summary").getByText(/在线支付暂未开放/).waitFor();
  assert.equal(await page.getByRole("button", { name: /激活码/ }).count(), 1);
  assert.equal(await button("立即续费").count(),0);
  await button("帮助与售后").click();
  await page.getByText(/外部购买请联系原渠道/).waitFor();
  assert.equal(await page.getByRole("button", { name: /激活码/ }).count(), 1);
  await button("兑换激活码").click();
  await dialog.locator("#desktop-license-code").waitFor();
  await capture(page, "redeem");
  await dialog.getByRole("button", { name: "关闭面板" }).click();
  assert.equal(await button("帮助与售后").getAttribute("aria-pressed"), "true");
  assert.equal(await page.locator(".shop-help").getByText(/模拟/).count(), 0);
  await button("服务商城").click();
  mock=true;
  signedIn = false;
  await button("刷新").click();
  await button("登录或注册 CCBox 账户").waitFor();
  assert.equal(await page.locator(".management-content").evaluate(el => el.scrollWidth > el.clientWidth), false);
  assert.equal(await button("提交订单").count(), 0);
  await button("登录或注册 CCBox 账户").click();
  await page.locator(".account-online-settings input").first().waitFor();
  await button("服务商城").click();
  for (const p of products) p.enabled = false;
  await button("刷新").click();
  await page.getByText("暂无在售商品").waitFor();
  assert.equal(await page.locator(".shop-plans").count(), 0);
  await button("兑换激活码").click();
  await dialog.locator("#desktop-license-code").waitFor();
  await page.keyboard.press("Escape");
  trial = true;
  await button("刷新").click();
  await summary.getByText(/试用剩余 01:0[01]:/).waitFor();
  const initial = await summary.innerText();
  await page.waitForFunction(text => document.querySelector(".shop-license").innerText !== text, initial);
  await page.getByText("暂无在售商品").waitFor();
  assert.deepEqual(errors, []);
  console.log("Product ordering and admin pricing passed");
} finally {
  await browser.close();
}
