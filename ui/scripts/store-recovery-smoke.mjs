import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// All account and order data comes from the fixture. No gateway or host requests.
const now = () => Math.floor(Date.now() / 1000);
const plan = { id: "ccbox-7d", kind: "license", days: 7, price_fen: 3900, revision: 1 };
let registrationCount = 0, loginCount = 0, order, release, limitedAt, nextPoll;
const actions = [];
const { page, browser, state, errors } = await createWorkbench({
  waitForReady: false,
  beforeNavigate: async (page, state) => {
    Object.assign(state.account, { exists: false, unlocked: false, online_enabled: true, username: "" });
    state.status.local_vm_storage = true;
    await page.route("**/api/account/create", r => {
      registrationCount++;
      Object.assign(state.account, { exists: true, unlocked: true, username: "buyer" });
      return r.fulfill({ json: { ...state.account, online_session_unsaved: true } });
    });
    await page.route("**/api/account/link", r => {
      assert.equal(r.request().postDataJSON().kind, "login");
      loginCount++;
      state.account.online_username = "buyer";
      return r.fulfill({ json: state.account });
    });
    await page.route("**/api/desktop-license", r => r.fulfill({ json: { state: "inactive", account: state.account.online_username } }));
    await page.route("**/api/account/store", async r => {
      const data = { wechat_payments: true, account_expires: 0, server_time: now() };
      if (r.request().method() === "GET") return r.fulfill({ json: { ...data, products: [plan] } });
      const req = r.request().postDataJSON();
      actions.push(req.action);
      if (req.action === "create") {
        order = { id:"confirmed-order", status:"pending", product:plan, created:now(), expires:now()+1800 };
        return r.fulfill({ status:503, headers:{"X-Cage-Recovery":"order_accepted"}, body:"accepted" });
      }
      if (req.action === "pay") {
        assert.equal(req.target, order.id);
        const previous = { ...order, product: { ...plan, price_fen: 1 }, native_started:true, pay_channel:"wechat" };
        await new Promise(resolve => { release = resolve; });
        return r.fulfill({ json: { ...data, orders:[previous], wechat_qr:"old" } });
      }
      if (req.username === "second") {
        if (!limitedAt) {
          limitedAt = Date.now();
          return r.fulfill({ status:429, headers:{"Retry-After":"3"}, body:"busy" });
        }
        nextPoll = Date.now();
      }
      return r.fulfill({ json: { ...data, orders: order ? [order] : [] } });
    });
  }
});
try {
  page.setDefaultTimeout(12000);
  const button = name => page.getByRole("button", {name, exact:true});
  await page.getByLabel("手机号或邮箱", {exact:true}).fill("buyer@example.invalid");
  await page.getByLabel("设置密码", {exact:true}).fill("fixture-only");
  await page.getByLabel("确认密码", {exact:true}).fill("fixture-only");
  await button("注册").click();
  const modal = page.getByRole("dialog").filter({hasText:"本机未能保存线上会话"});
  await modal.getByLabel("用户名", {exact:true}).fill("buyer@example.invalid");
  await modal.getByLabel("账户密码", {exact:true}).fill("fixture-only");
  await modal.getByRole("button", {name:"登录",exact:true}).click();
  await modal.waitFor({state:"hidden"});
  assert.equal(registrationCount, 1);
  assert.equal(loginCount, 1);
  await button("产品订购").click();
  await button("立即开通").click();
  await page.getByText("订单号 confirmed-order").waitFor();
  await page.getByText(/最近 50 笔订单/).waitFor();
  assert.deepEqual(actions, ["list","create","list"]);
  const payment = page.waitForRequest(r => r.url().endsWith("/account/store") && r.postDataJSON()?.action === "pay");
  await button("继续支付").click();
  await payment;
  order = undefined;
  state.account.online_username = "second";
  await page.getByText("暂无订单").waitFor();
  assert.ok(nextPoll - limitedAt >= 3000);
  release();
  await button("服务商城").click();
  await page.locator(".shop-summary").getByText("second", {exact:true}).waitFor();
  assert.equal(await page.locator(".shop-total b").textContent(), "¥39");
  assert.equal(await page.locator(".shop-checkout").count(), 0);
  await button("我的服务").click();
  await page.getByText(/最近 50 条授权记录/).waitFor();
  assert.equal(actions.filter(a => a === "create").length, 1);
  assert.deepEqual(errors, []);
  console.log("PASS session recovery, accepted order reconciliation, account switch, retry-after, history labels");
} catch(error) {
  console.error((await page.locator("body").innerText()).slice(-1000), actions);
  throw error;
} finally { await browser.close(); }
