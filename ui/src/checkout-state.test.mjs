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

test("retry an expired frame only after checking the same pending order", async () => {
  const req = { username:"a", action:"pay", target:"old", checkout:"embed", channel:"alipay" };
  for (const status of ["pending","paid","checking","cancelled"]) {
    const sent = [];
    await checkoutRequest(async body => {
      sent.push(body);
      return { orders:[{id:"old",status,pay_channel:"alipay",expires:1000}],server_time:1 };
    }, req, new AbortController().signal, true);
    const list = {action:"list",username:"a"};
    assert.deepEqual(sent,status==="pending" ? [list,req] : [list]);
  }
});

test("rate limits take precedence over jitter and retry backoff is bounded", () => {
  for(let i=0;i<100;i++) {
    assert.ok(orderDelay(1,60) >= 60000);
    assert.ok(orderDelay(8) < 32000);
    assert.ok(orderDelay(1) < orderDelay(2));
  }
});
