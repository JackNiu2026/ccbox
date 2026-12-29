import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// Browser fixture only. No live QR, real credentials, gateway requests or grants.
const now = () => Math.floor(Date.now() / 1000);
const plan = { id: "ccbox-7d", days: 7, category: "licenses", kind: "license", price_fen: 3900, revision: 1 };
const actions = [];
let order, scanned = false, legacy = false, alipayOnly = false;
const ticket = "a".repeat(64);
const nativeActions = [];
const png = process.env.CCBOX_FIXTURE_PNG || "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIW2P4////fwAJ+wP+2BIm2wAAAABJRU5ErkJggg==";
const { browser, page, errors } = await createWorkbench({
  nativeRequest: body => {
    if (body.action !== "alipayCheckout") return null;
    assert.equal(body.ticket, ticket);
    assert.equal(body.connection_id, "local");
    nativeActions.push(body.operation);
    return true;
  },
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/account/alipay-frame/**", r => {
      assert.equal(new URL(r.request().url()).searchParams.get("connection"), "local");
      assert.equal(new URL(r.request().url()).pathname, "/api/account/alipay-frame/" + ticket);
      return r.fulfill({ contentType: "text/html", body:
        '<iframe title="Alipay" sandbox="allow-scripts allow-forms allow-same-origin" src="https://openapi.alipay.com/gateway.do?mock"></iframe>' });
    });
    await page.route("https://openapi.alipay.com/**", r => r.fulfill({
      contentType: "text/html", body: '<body style="margin:0;display:grid;place-items:center;height:100vh"><img alt="mock QR" width="208" height="208" src="data:image/png;base64,' + png + '">'
    }));
    await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "inactive", account: "ali-buyer" } }));
    await page.route("**/api/account/store", r => {
      const data = { alipay_payments: true, alipay_embed: !legacy, wechat_payments: !alipayOnly, server_time: now() };
      if (r.request().method() === "GET") return r.fulfill({ json: { ...data, products: [plan], categories: [{ id: "licenses", name: "授权" }] } });
      const req = r.request().postDataJSON();
      actions.push(req);
      if (req.action === "create") order = { id: "native-order", product: plan, status: "pending", created: now(), expires: now()+1800 };
      if (order && req.action === "pay") {
        order.native_started = true;
        order.pay_channel = req.channel;
        if (req.checkout === "embed") data.alipay_frame = ticket;
      }
      if (req.action === "list" && scanned) {
        order.status = "paid";
        order.payment = { channel: "alipay", id: "ali-fixture" };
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
  await button("微信支付").click();
  await button("生成微信付款码").waitFor();
  await button("支付宝").click();
  await button("生成支付宝付款码").click();
  const qr = page.locator("iframe.shop-alipay-frame");
  const image = page.frameLocator(".shop-alipay-frame").frameLocator('iframe[title="Alipay"]').getByAltText("mock QR");
  await image.waitFor();
  await image.evaluate(img => img.decode());
  assert.equal(actions.filter(a => a.action === "pay")[0].checkout, "embed");
  assert.equal(actions.some(a => a.checkout === "browser"), false);
  await button("在浏览器中打开支付宝").waitFor();
  assert.equal(page.context().pages().length, 1);
  for (const width of [1035, 760]) {
    await page.setViewportSize({width, height: 800});
    const panel = page.locator(".shop-checkout");
    const back = await button("返回订单").boundingBox();
    const refresh = await button("刷新支付状态").boundingBox();
    assert.ok(back.width > 160 && back.height <= 54 && back.y >= refresh.y + refresh.height);
    assert.ok(await panel.evaluate(p => p.scrollWidth <= p.clientWidth));
    if (process.env.SHOP_SCREENSHOT) await panel.screenshot({path: process.env.SHOP_SCREENSHOT.replace(".png", "-alipay-" + width + ".png")});
  }
  await page.setViewportSize({width: 1035, height: 800});
  await button("刷新支付状态").click();
  await qr.waitFor();
  assert.equal(await button("微信支付").count(), 0);
  assert.equal(await page.getByText("授权已生效").count(), 0);
  await button("返回订单").click();
  await button("继续支付").click();
  await image.waitFor();
  assert.equal(actions.some(a => a.checkout === "browser"), false);
  await Promise.all([
    page.waitForResponse(r => r.url().endsWith("/api/account/store") && r.request().postDataJSON()?.checkout === "browser"),
    button("在浏览器中打开支付宝").click(),
  ]);
  await image.waitFor();
  scanned = true;
  await page.getByText("支付宝付款成功，授权已更新。").waitFor();
  assert.deepEqual(actions.filter(a => a.channel).map(a => [a.action, a.channel]), [["create","alipay"],["pay","alipay"],["pay","alipay"]]);
  assert.equal(actions.some(a => "amount_fen" in a), false);
  assert.deepEqual(errors, []);
  assert.equal(await qr.count(), 0);
  legacy = true;
  scanned = false;
  await button("查看订单").click();
  await button("服务商城").click();
  await button("立即续费").click();
  await button("在浏览器中打开支付宝").waitFor();
  assert.equal(await qr.count(), 0);
  assert.equal(actions.filter(a => a.checkout === "browser").length, 1);
  assert.deepEqual(errors, []);
  legacy = false;
  alipayOnly = true;
  await page.evaluate(() => { window.ccboxAlipayWindow = true; });
  order = undefined;
  await button("返回订单").click();
  await button("服务商城").click();
  await button("刷新").click();
  await button("立即开通").click();
  const cashier = button("打开支付宝收银台");
  await cashier.waitFor();
  await page.waitForFunction(() => document.querySelector(".shop-wechat button.primary:not(:disabled)"));
  assert.equal(await qr.count(), 0);
  assert.deepEqual(nativeActions, ["open"]);
  await cashier.click();
  await page.waitForFunction(() => document.querySelector(".shop-wechat button.primary:not(:disabled)"));
  assert.deepEqual(nativeActions, ["open","open"]);
  assert.equal(actions.filter(a => a.checkout === "embed").length, 2);
  assert.equal(actions.filter(a => a.checkout === "browser").length, 1);
  order.status = "checking";
  await button("刷新支付状态").click();
  await page.getByText("正在核对支付结果，请勿重复付款。").waitFor();
  assert.deepEqual(nativeActions, ["open","open","close"]);
  assert.equal(await qr.count(), 0);
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  assert.deepEqual(errors, []);
  console.log("PASS embedded page pay, responsive layout, auto display, manual fallback, account refresh, old server and pending verification");
} finally { await browser.close(); }
