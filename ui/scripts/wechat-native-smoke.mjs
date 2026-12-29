import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// Browser fixture only. No live QR, real credentials, gateway requests or grants.
const now = () => Math.floor(Date.now() / 1000);
const plan = { id: "ccbox-7d", days: 7, category: "licenses", kind: "license", price_fen: 3900, revision: 1 };
const actions = [];
let order, scanned = false, expired = false, denied = false, paused = false;
const { browser, page, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "inactive", account: "wx-buyer" } }));
    await page.route("**/api/account/store", r => {
      const data = { wechat_payments: !paused, server_time: now(), alipay_payments: denied || paused, alipay_embed: denied || paused };
      if (r.request().method() === "GET") return r.fulfill({ json: { ...data, products: [plan], categories: [{ id: "licenses", name: "授权" }] } });
      const req = r.request().postDataJSON();
      actions.push(req);
      if (denied && req.action === "pay") return r.fulfill({ status: 422, body: "untrusted provider detail" });
      if (req.action === "create") order = { id: "native-order", product: plan, status: "pending", created: now(), expires: now()+1800 };
      if (order && req.action === "pay") order.native_started = true;
      if (expired && order) order.status = "expired";
      if (req.action === "pay") data.wechat_qr = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIW2P4////fwAJ+wP+2BIm2wAAAABJRU5ErkJggg==";
      if (req.action === "list" && scanned) {
        order.status = "paid";
        order.payment = { channel: "wechat", id: "wx-fixture" };
        data.account_expires = now()+7*86400;
      }
      return r.fulfill({ json: { ...data, categories: null, products: null, orders: order ? [order] : [] } });
    });
  },
});
try {
  page.setDefaultTimeout(8500);
  const button = name => page.getByRole("button", { name, exact: true });
  await button("产品订购").click();
  await button("兑换激活码").waitFor();
  await button("立即开通").click();
  await button("生成微信付款码").waitFor();
  assert.equal(await page.getByText(/模拟支付/).count(), 0);
  assert.equal(actions.filter(a => a.action === "pay").length, 0);
  await button("生成微信付款码").click();
  await page.getByAltText("微信付款二维码").waitFor();
  await page.waitForFunction(() => document.querySelector(".shop-wechat img")?.naturalWidth > 0);
  assert.equal(await page.getByText("授权已生效").count(), 0);
  expired = true;
  await button("刷新支付状态").click();
  await page.getByRole("article").getByText("已过期", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-wechat img").count(), 0);
  expired = false;
  await button("服务商城").click();
  await button("立即开通").click();
  await button("生成微信付款码").click();
  await page.getByAltText("微信付款二维码").waitFor();
  order.status = "checking";
  await button("刷新支付状态").click();
  await page.getByText("正在核对支付结果，请勿重复付款。", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-wechat img").count(), 0);
  await button("返回订单").click();
  await button("服务商城").click();
  await button("查看订单").waitFor();
  assert.equal(await button("立即开通").count(), 0);
  await button("查看订单").click();
  await page.getByRole("article").getByText("支付核对中", {exact:true}).waitFor();
  scanned = true;
  await page.getByRole("article").getByText("已支付", { exact: true }).waitFor();
  assert.equal(await page.locator(".shop-wechat img").count(), 0);
  assert.deepEqual(actions.filter(a => a.channel).map(a => [a.action, a.channel]), [["create","wechat"],["pay","wechat"],["create","wechat"],["pay","wechat"]]);
  assert.equal(actions.some(a => "amount_fen" in a), false);
  denied = true;
  scanned = false;
  order = undefined;
  await button("刷新").click();
  await page.getByText("暂无订单", { exact: true }).waitFor();
  await button("服务商城").click();
  await button("立即开通").click();
  await button("微信支付").click();
  await button("生成微信付款码").click();
  await page.getByText(/微信支付未授权本次收款/).waitFor();
  assert.equal(await page.getByText(/untrusted provider detail/).count(), 0);
  assert.equal(await page.locator(".shop-wechat img, .shop-wechat iframe").count(), 0);
  await button("支付宝").click();
  await button("生成支付宝付款码").waitFor();
  assert.equal(actions.filter(a => a.action === "pay").length, 3);
  denied = false;
  paused = true;
  order.native_started = true;
  order.pay_channel = "wechat";
  await button("刷新").click();
  await button("继续支付").click();
  await page.getByText(/微信支付已暂停/).waitFor();
  assert.equal(await page.getByText(/模拟支付/).count(), 0);
  assert.equal(await page.locator(".shop-wechat img, .shop-wechat iframe").count(), 0);
  assert.equal(await button("生成支付宝付款码").count(), 0);
  scanned = true;
  await page.getByText("授权已生效", { exact: true }).waitFor();
  await page.getByText(/微信付款成功/).waitFor();
  assert.equal(actions.filter(a => a.action === "pay").length, 3);
  assert.deepEqual(errors, []);
  console.log("PASS native QR checkout, activation code coexistence and automatic refresh");
} finally { await browser.close(); }
