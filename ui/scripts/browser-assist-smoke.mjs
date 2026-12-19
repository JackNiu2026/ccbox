// Isolated workbench, no real guest, account, or filesystem.
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { assessment } from "../src/control-center.mjs";

const calls = [];
let pending;
const { browser, page, state, errors } = await createWorkbench({
  waitForReady:false,
  beforeNavigate:async (page,state) => {
    await page.addInitScript(() => localStorage.setItem("ccbox-browser-assist","true"));
    const now = new Date().toISOString();
    const checks = assessment({}).rows.map(({id}) => ({id,state:"passed",critical:true,evidence:"fixture",checked_at:now}));
    Object.assign(state.status,{vm_running:true,ready:true,safety:{
      gate:{mode:"open",until:new Date(Date.now()+300000).toISOString(),run_id:"run",report:{id:"good"}},
      report:{id:"good",created_at:now,run_id:"run",check_id:"one",checks},
    }});
    state.active = "example";
    state.tabs.push({id:"example",document:"document",kind:"web",title:"Example",url:"https://example.org/"});
    state.terminals.push({id:"term-1",kind:"claude",title:"Claude Code",workspace:state.settings.workspace,browser_assist:true});
    await page.route("**/api/browser/assist",async route => {
      const input = route.request().postDataJSON();
      calls.push(input);
      let json = {ok:true};
      if (input.step === "grant") json = {key:"ephemeral"};
      if (input.step === "poll") json = pending || {idle:true};
      if (["allow","deny"].includes(input.step)) pending = null;
      await route.fulfill({json});
    });
  },
});
try {
  page.setDefaultTimeout(9000);
  const button = name => page.getByRole("button",{name,exact:true});
  await page.locator(".cc-shield").waitFor();
  await page.getByRole("button",{name:/继续上次工作|进入浏览器/}).first().click();
  await button("授权当前页").waitFor();
  assert.equal(calls.length,0);
  pending = {task:{op:"click",request:"r1",ref:"1-ab"},label:"Publish",confirm:true};
  await button("授权当前页").click();
  await button("允许一次").waitFor();
  assert.equal(calls[0].terminal,"term-1");
  assert.equal(calls[0].target.document,"document");
  assert.equal(calls.some(c=>c.step==="allow"),false);
  await button("拒绝").click();
  await page.exposeFunction("hasCall",(step,id)=>calls.some(c=>c.step===step && c.request===id));
  await page.waitForFunction(()=>window.hasCall("deny","r1"));
  pending = {task:{op:"snapshot",request:"r2"},confirm:false};
  await page.waitForFunction(()=>window.hasCall("allow","r2"));
  pending = {task:{op:"upload",request:"r3",file:"demo.txt"},confirm:true,size:12};
  await button("允许一次").click();
  await page.waitForFunction(()=>window.hasCall("allow","r3"));
  await page.locator(".browser-assist").getByText("暂停",{exact:true}).click();
  await page.waitForFunction(()=>window.hasCall("stop"));
  await button("重新授权").click();
  await button("结束并接管").waitFor();
  state.status.safety.gate.mode = "closed";
  await page.locator(".browser-assist").waitFor({state:"detached"});
  await page.exposeFunction("stops",()=>calls.filter(c=>c.step==="stop").length);
  await page.waitForFunction(async()=>await window.stops()===2);
  assert.deepEqual(errors,[]);
  console.log("PASS opt-in, binding, approval, rejection, passive actions, pause, re-grant and network revocation");
} catch (error) {
  console.log(errors, (await page.locator("body").innerText()).slice(0,650));
  throw error;
} finally { await browser.close(); }
