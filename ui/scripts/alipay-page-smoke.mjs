import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// Browser fixture only. No live QR, real credentials, gateway requests or grants.
const now = () => Math.floor(Date.now() / 1000);
const plan = { id: "ccbox-7d", days: 7, category: "licenses", kind: "license", price_fen: 3900, revision: 1 };
const actions = [];
let order, scanned = false;
const { browser, page, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "inactive", account: "ali-buyer" } }));
    await page.route("**/api/account/store", r => {
      const data = { alipay_payments: true, wechat_payments: true, server_time: now() };
      if (r.request().method() === "GET") return r.fulfill({ json: { ...data, products: [plan], categories: [{ id: "licenses", name: "授权" }] } });
      const req = r.request().postDataJSON();
      actions.push(req);
      if (req.action === "create") order = { id: "native-order", product: plan, status: "pending", created: now(), expires: now()+1800 };
      if (order && req.action === "pay") { order.native_started = true; order.pay_channel = req.channel; };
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
  await button("前往支付宝付款").click();
  await button("重新打开支付宝").waitFor();
  assert.equal(await button("微信支付").count(), 0);
  assert.equal(await page.getByText("授权已生效").count(), 0);
  await button("返回订单").click();
  await button("继续支付").click();
  await button("重新打开支付宝").waitFor();
  scanned = true;
  await page.getByText("支付宝付款成功，授权已更新。").waitFor();
  assert.deepEqual(actions.filter(a => a.channel).map(a => [a.action, a.channel]), [["create","alipay"],["pay","alipay"]]);
  assert.equal(actions.some(a => "amount_fen" in a), false);
  assert.deepEqual(errors, []);
  console.log("PASS page checkout, provider binding, account refresh");
} finally { await browser.close(); }
