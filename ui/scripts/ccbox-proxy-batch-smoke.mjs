import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { page, browser, errors } = await createWorkbench();
try {
  page.setDefaultTimeout(6000);
  const nodes = [1,2,3,4,5].map(n => ({id:"n"+n,name:"Node-"+n,type:"trojan"}));
  const proxy = { sources:[{id:"s",name:"Test",nodes}], revision:"r1",
    selected:"n1",route:["n1"],active:true,running:true,core_available:true,port:17896 };
  const calls = [];
  let held;
  await page.route("**/api/proxy", r=>r.fulfill({json:proxy}));
  await page.route("**/api/proxy/delay", async r=>{
    const body = r.request().postDataJSON();
    calls.push(body);
    const index = calls.length;
    if (index===4) {
      held = Promise.withResolvers();
      await held.promise;
    }
    const rows = index===1 ? [
      {node_id:"n1",delay:82,target:"https://example.org/"},
      {node_id:"n2",failure:"timeout"},
    ] : body.node_ids.map(id=>({node_id:id,delay:index===4?999:parseInt(id.slice(1))*10}));
    await r.fulfill({json:{revision:"r1",results:rows}});
  });
  await page.getByRole("button",{name:/^设置/}).click();
  await page.getByRole("button",{name:"网络与代理",exact:true}).click();
  const measure = page.getByRole("button",{name:"全部测速",exact:true});
  const values = page.locator(".proxy-delay");
  await measure.click();
  await page.getByText("测速超时",{exact:true}).waitFor();
  await measure.waitFor();
  assert.deepEqual(calls.map(c=>c.node_ids),[nodes.map(n=>n.id),["n3","n4","n5"]]);
  assert.equal(calls.every(c=>c.revision==="r1"),true);
  assert.match(await values.first().getAttribute("title"),/example\.org/);
  await measure.click({modifiers:["Shift"]});
  await page.getByText("20 ms",{exact:true}).waitFor();
  assert.deepEqual(calls[2].node_ids,["n2"]);
  await measure.click({modifiers:["Alt"]});
  assert.deepEqual(await values.allTextContents(),["20 ms","30 ms","40 ms","50 ms","82 ms"]);
  assert.equal(await page.getByRole("button",{name:"选择节点 Node-1"}).getAttribute("aria-pressed"),"true");
  await measure.click();
  await page.getByRole("button",{name:"停止测速"}).click();
  await measure.waitFor();
  held.resolve();
  await page.waitForTimeout(150);
  assert.equal(calls.length,4);
  assert.equal(await page.getByText("999 ms",{exact:true}).count(),0);
  assert.deepEqual(errors,[]);
  console.log("Batch partial response, retry, sort, route, cancellation and stale response passed.");
} finally { await browser.close(); }
