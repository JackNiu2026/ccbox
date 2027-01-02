import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// Browser fixture only. No live QR, real credentials, gateway requests or grants.
const now = () => Math.floor(Date.now() / 1000);
const plan = { id: "ccbox-7d", days: 7, category: "licenses", kind: "license", price_fen: 3900, revision: 1 };
const actions = [];
let oldPlan = false, syncAttempts = 0, order, scanned = false, legacy = false, alipayOnly = false;
let expired = false, ticket = "a".repeat(64);
const nativeActions = [];
let nativeFailure = false, denied = false;
const png = process.env.CCBOX_FIXTURE_PNG || "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIW2P4////fwAJ+wP+2BIm2wAAAABJRU5ErkJggg==";
const { browser, page, errors } = await createWorkbench({
  nativeRequest: body => {
    if (body.action !== "alipayCheckout") return null;
    assert.equal(body.ticket, ticket);
    assert.equal(body.connection_id, "local");
    nativeActions.push(body.operation);
    return !(nativeFailure && body.operation === "open");
  },
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/account/alipay-frame/**", r => {
      assert.equal(new URL(r.request().url()).searchParams.get("connection"), "local");
      assert.equal(new URL(r.request().url()).pathname, "/api/account/alipay-frame/" + ticket);
      if (expired) return r.fulfill({ status: 410, body: "" });
      return r.fulfill({ contentType: "text/html", body:
        '<style>body{margin:0}iframe{display:block;width:100vw;height:100vh;border:0}</style><iframe title="Alipay" sandbox="allow-scripts allow-forms allow-same-origin" src="https://openapi.alipay.com/gateway.do?mock"></iframe>' });
    });
    await page.route("https://openapi.alipay.com/**", r => r.fulfill({
      contentType: "text/html", body: '<body style="margin:0;display:grid;place-items:center;height:100vh"><img alt="mock QR" width="208" height="208" src="data:image/png;base64,' + png + '">'
    }));
    await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "inactive", account: "ali-buyer" } }));
    await page.route("**/api/account/store", r => {
      const data = { account_expires: alipayOnly ? now()+86400 : 0, alipay_payments: true, alipay_embed: !legacy, wechat_payments: !alipayOnly, server_time: now() };
      if (r.request().method() === "GET") return r.fulfill({ json: { ...data, products: [oldPlan ? {...plan, name:"新版",days:30,price_fen:12300} : plan], categories: [{ id: "licenses", name: "授权" }] } });
      const req = r.request().postDataJSON();
      // The catalog snapshot can be newer than a compact order response.
      if (alipayOnly && !legacy) delete data.alipay_embed;
      actions.push(req);
      if (req.action === "create") order = { id: "native-order", product: plan, status: "pending", created: now(), expires: now()+1800 };
      if (order && req.action === "pay") {
        if (denied && req.channel === "alipay") return r.fulfill({status:422,body:"internal gateway information"});
        if (req.channel === "wechat") data.wechat_qr = png;
        order.native_started = true;
        order.pay_channel = req.channel;
        if (req.checkout === "embed") data.alipay_frame = ticket;
      }
      if (req.action === "list" && scanned) {
        order.status = "paid";
        data.sync_pending = ++syncAttempts === 1;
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
  oldPlan = true;
  order = {id:"existing",product:{...plan,name:"原套餐"},status:"pending",created:now(),expires:now()+1800};
  await button("刷新").click();
  await button("继续支付").waitFor();
  const summary = page.locator(".shop-summary");
  await summary.getByText("原套餐", {exact:true}).waitFor();
  await summary.getByText("7 天", {exact:true}).waitFor();
  assert.equal(await summary.locator(".shop-total b").textContent(),"¥39");
  await summary.getByText(/套餐已更新/).waitFor();
  oldPlan = false;
  order = undefined;
  await button("刷新").click();
  await button("立即开通").click();
  await page.locator(".shop-grid .shop-checkout").waitFor();
  assert.equal(await page.locator("dialog[open]").count(), 0);
  assert.equal(await button("服务商城").getAttribute("aria-pressed"), "true");
  await button("微信支付").waitFor();
  assert.equal(actions.filter(a => a.action === "pay").length, 0);
  await button("支付宝").click();
  const popup = page.getByRole("dialog", { name: "支付宝" });
  await popup.waitFor();
  assert.equal(await popup.evaluate(node => node.matches(":modal")), true);
  assert.equal(await popup.getByText(/重新显示/).count(), 0);
  const qr = popup.locator("iframe.shop-alipay-frame");
  const image = page.frameLocator(".shop-alipay-frame").frameLocator('iframe[title="Alipay"]').getByAltText("mock QR");
  await image.waitFor();
  await image.evaluate(img => img.decode());
  assert.equal(actions.filter(a => a.action === "pay")[0].checkout, "embed");
  assert.equal(actions.some(a => a.checkout === "browser"), false);
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  assert.equal(page.context().pages().length, 1);
  if (process.env.SHOP_SCREENSHOT) {
    await page.setViewportSize({width: 1280, height: 1080});
    await page.locator(".shop-inline").scrollIntoViewIfNeeded();
    await page.screenshot({animations:"disabled", path:process.env.SHOP_SCREENSHOT.replace(".png","-inline.png")});
  }
  for (const [width, height] of [[1035, 800], [760, 800], [880, 558]]) {
    await page.setViewportSize({width, height});
    const link = await button("在浏览器中打开").boundingBox();
    const box = await qr.boundingBox();
    assert.ok(box.y > 0 && box.y + box.height <= link.y && link.y + link.height < height);
    const panel = page.locator(".shop-checkout");
    const back = await button("返回订单").boundingBox();
    const refresh = await button("刷新支付状态").boundingBox();
    assert.ok(back.width > 160 && back.height <= 54 && back.y >= refresh.y + refresh.height);
    assert.ok(await panel.evaluate(p => p.scrollWidth <= p.clientWidth));
    if (process.env.SHOP_SCREENSHOT) await panel.screenshot({path: process.env.SHOP_SCREENSHOT.replace(".png", "-alipay-" + width + ".png")});
  }
  await page.setViewportSize({width: 1035, height: 800});
  // The existing QR stays visible while checkout blocks dismissal during sync.
  const synced = page.waitForResponse(r => r.url().endsWith("/account/store") && r.request().postDataJSON()?.action === "list");
  await button("刷新支付状态").click();
  assert.ok((await synced).ok());
  await popup.locator(".shop-pay-close:enabled").waitFor();
  await qr.waitFor();
  assert.equal(await button("微信支付").count(), 0);
  assert.equal(await page.getByText("授权已生效").count(), 0);
  await page.keyboard.press("Escape");
  await popup.waitFor({state:"detached"});
  await button("继续支付").click();
  await image.waitFor();
  assert.equal(actions.some(a => a.checkout === "browser"), false);
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  assert.equal(actions.filter(a => a.action === "pay").length, 1, "reuse the current ticket on reentry");
  expired = true;
  await qr.evaluate(el => { el.src = el.src; });
  await image.waitFor({state:"hidden"});
  expired = false;
  const external = page.waitForResponse(r => r.url().endsWith("/account/store") && r.request().postDataJSON()?.checkout === "browser");
  await button("在浏览器中打开").click();
  await external;
  assert.deepEqual(actions.slice(-2).map(a => a.action), ["list", "pay"]);
  assert.equal(actions.at(-1).target, "native-order");
  scanned = true;
  await button("在浏览器中打开").click();
  await button("同步授权").waitFor();
  assert.equal(await qr.count(), 0);
  assert.equal(await button("重新显示支付宝收银台").count(), 0);
  await page.getByText("支付宝付款成功，授权已更新。").waitFor();
  assert.deepEqual(actions.filter(a => a.channel).map(a => [a.action, a.channel]), [["create","alipay"],["pay","alipay"],["pay","alipay"]]);
  assert.equal(actions.some(a => "amount_fen" in a), false);
  assert.deepEqual(errors, []);
  assert.equal(await qr.count(), 0);
  assert.equal(syncAttempts, 2);
  legacy = true;
  scanned = false;
  await button("查看订单").click();
  await button("服务商城").click();
  await button("立即续费").click();
  await button("支付宝").click();
  await button("在浏览器中打开支付宝").waitFor();
  assert.equal(await qr.count(), 0);
  assert.equal(actions.filter(a => a.checkout === "browser").length, 1);
  assert.deepEqual(errors, []);
  legacy = false;
  alipayOnly = true;
  await page.evaluate(() => { window.ccboxAlipayInline = true; });
  order = undefined;
  await button("返回订单").click();
  await button("服务商城").click();
  await button("刷新").click();
  await button("立即续费").click();
  const inline = page.locator(".shop-alipay-native");
  await inline.waitFor();
  await page.waitForFunction(() => document.querySelector(".shop-alipay-native")?.dataset.ready === "true");
  assert.equal(await qr.count(), 0);
  assert.equal(await popup.count(), 1);
  assert.equal(page.context().pages().length, 1);
  assert.equal(nativeActions.filter(a => a === "open").length, 1);
  await page.waitForTimeout(350);
  assert.ok(nativeActions.includes("place"));
  await page.evaluate(() => document.querySelector(".shop-alipay-native").style.visibility = "hidden");
  await page.waitForTimeout(400);
  assert.equal(nativeActions.at(-1), "hide");
  await inline.evaluate(el => el.style.visibility = "");
  assert.equal(actions.filter(a => a.checkout === "embed").length, 2);
  assert.equal(actions.filter(a => a.checkout === "browser").length, 1);
  order.status = "checking";
  await button("刷新支付状态").click();
  await page.getByText("正在核对支付结果，请勿重复付款。").waitFor();
  assert.equal(nativeActions.at(-1), "close");
  assert.equal(await qr.count(), 0);
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  // A blocked gateway must not leave a blank square or automatically open a browser.
  nativeFailure = true;
  order.status = "pending";
  await page.getByTitle("支付宝付款二维码").waitFor();
  await page.frameLocator("iframe.shop-alipay-frame").frameLocator("iframe").getByAltText("mock QR").waitFor();
  assert.equal(actions.filter(a => a.checkout === "embed").length, 2, "reuse the same ticket on inline fallback");
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  assert.equal(page.context().pages().length, 1);
  await button("在浏览器中打开").waitFor();
  assert.equal(await inline.isVisible(), false);
  assert.equal(actions.filter(a => a.checkout === "browser").length, 1);
  // Only a verified first refusal may expose a different provider on this order.
  await button("返回订单").click();
  order = undefined;
  denied = true;
  alipayOnly = false;
  await button("服务商城").click();
  await button("刷新").click();
  await button("立即开通").click();
  await button("支付宝").click();
  await page.getByText(/支付宝未授权扫码收款/).waitFor();
  assert.equal(await page.getByText(/internal gateway information/).count(), 0);
  assert.equal(await button("在浏览器中打开支付宝").count(), 0);
  assert.equal(await button("支付宝").isDisabled(), true);
  const creates = actions.filter(a => a.action === "create").length;
  await button("微信支付").click();
  await page.getByAltText("微信付款二维码").waitFor();
  assert.equal(actions.filter(a => a.action === "create").length, creates);
  assert.deepEqual(actions.filter(a => a.action === "pay").slice(-2).map(a => [a.channel, a.target]),
    [["alipay","native-order"], ["wechat","native-order"]]);
  assert.deepEqual(errors, []);
  console.log("PASS embedded page pay, responsive layout, auto display, manual fallback, account refresh, old server and pending verification");
} finally { await browser.close(); }
