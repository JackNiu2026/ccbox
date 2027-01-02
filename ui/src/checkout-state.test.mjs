import test from "node:test";
import assert from "node:assert/strict";
import { checkoutRequest, orderDelay } from "./checkout-state.mjs";

test("changing store identity during a delayed request discards old QR and amount", async () => {
  for (const reason of ["account", "redemption", "closed"]) {
    const controller = new AbortController();
    const request = checkoutRequest(async () => {
      controller.abort();
      return { orders: [{id:"old", price_fen:1}], alipay_frame:"old" };
    }, { username:"old", action:"pay", target:"old" }, controller.signal);
    await assert.rejects(request, {name:"AbortError"}, reason);
  }
});

test("open Alipay in the browser only after checking the same pending order", async () => {
  const req = { username:"a", action:"pay", target:"old", checkout:"browser", channel:"alipay" };
  for (const status of ["pending","paid","checking","cancelled"]) {
    const sent = [];
    await checkoutRequest(async body => {
      sent.push(body);
      return { alipay_payments:true, orders:[{id:"old",status,pay_channel:"alipay",expires:1000}],server_time:1 };
    }, req, new AbortController().signal, true);
    const list = {action:"list",username:"a"};
    assert.deepEqual(sent,status==="pending" ? [list,req] : [list]);
  }
});

test("browser handoff stops when the provider, expiry or availability changes", async () => {
  const request = { username:"buyer", action:"pay", target:"current", checkout:"browser", channel:"alipay" };
  const order = { id:"current", status:"pending", pay_channel:"alipay", expires:500 };
  const state = { orders:[order], server_time:100, alipay_payments:true };
  for (const change of [{server_time:436}, {server_time:0}, {orders:[{...order, pay_channel:"wechat"}]},
    {orders:[]}, {alipay_payments:false}, {paused:true}, {mock_payments:true}]) {
    const current = { ...state, ...change };
    const result = await checkoutRequest(async body => {
      assert.deepEqual(body, { action:"list", username:"buyer" });
      return current;
    }, request, new AbortController().signal, true);
    assert.equal(result, current);
  }
});

test("rate limits take precedence over jitter and retry backoff is bounded", () => {
  for(let i=0;i<100;i++) {
    assert.ok(orderDelay(1,60) >= 60000);
    assert.ok(orderDelay(8) < 32000);
    assert.ok(orderDelay(1) < orderDelay(2));
  }
});
