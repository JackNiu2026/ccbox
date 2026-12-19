import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { assessment } from "../src/control-center.mjs";

const calls=[];
let trial={state:"inactive",account:"Alice"};
const {page,browser,state,errors}=await createWorkbench({
  waitForReady:false,initialization:{required:true},
  beforeNavigate:async (page,state)=>{
    state.status.local_vm_storage=true;
    await page.route("**/api/desktop-license",r=>r.fulfill({json:trial}));
    await page.route("**/api/environment/guest-systems",r=>r.fulfill({json:{fresh:true,system:"debian-13"}}));
    await page.route("**/api/start",r=>{
      calls.push(r.request().postDataJSON());
      state.status.job={id:"launch",running:true,kind:"start",message:"正在准备虚拟机"};
      return r.fulfill({json:state.status.job});
    });
  },
});
try {
  page.setDefaultTimeout(8500);
  await page.getByRole("heading",{name:"准备启动 CCBox"}).waitFor();
  assert.equal(calls.length,0);
  assert.equal(await page.locator("#desktop-license-code").count(),0);
  const accepted = page.waitForResponse(r => new URL(r.url()).pathname === "/api/start" && r.request().method() === "POST");
  await page.getByRole("button",{name:"首次启动 CCBox 环境"}).click();
  // An applied route should be reused without a second confirmation.
  await page.locator(".cc-first-install").waitFor();
  assert.ok((await accepted).ok());
  await page.locator(".cc-power").filter({ hasText: "停止安装" }).waitFor();
  assert.equal(await page.getByRole("button", {name:"停止安装", exact:true}).count(),1);
  assert.equal(calls.length,1);
  assert.equal(calls[0].guest_system,"debian-13");
  const now=new Date().toISOString();
  const checks=assessment({}).rows.map(({id})=>({id,state:"passed",critical:true,evidence:"fixture",checked_at:now}));
  trial={state:"trial",remaining:21600,account:"Alice"};
  Object.assign(state.status,{ready:true,vm_running:true,job:{id:"launch",running:false,kind:"start"},safety:{
    gate:{mode:"open",until:new Date(Date.now()+300000).toISOString(),run_id:"run",report:{id:"good"}},
    report:{id:"good",created_at:now,run_id:"run",check_id:"one",checks},
  }});
  await page.locator(".cc-trial-time").filter({hasText:"试用剩余"}).waitFor();
  assert.equal(state.initialization.required,false);
  trial={state:"trial",remaining:2,account:"Alice"};
  await page.evaluate(()=>document.dispatchEvent(new Event("visibilitychange")));
  await page.locator(".cc-trial-time").filter({hasText:"请保存工作"}).waitFor();
  trial={state:"trial_expired",account:"Alice"};
  await page.locator(".cc-trial-time").filter({hasText:"试用已结束"}).click();
  await page.locator("#desktop-license-code").waitFor();
  assert.equal(calls.length,1);
  assert.deepEqual(errors,[]);
  console.log("PASS home without activation, explicit start, inline installation, trial after readiness, expiry warning and activation");
} catch (error) {console.log(errors,(await page.locator("body").innerText()).slice(0,500));throw error;}
finally {await browser.close();}

// An ineligible account still reaches the workbench and can return to settings.
const denied = await createWorkbench({
  waitForReady:false, initialization:{required:true},
  beforeNavigate:async (page,state)=>{
    state.status.local_vm_storage=true;
    await page.route("**/api/desktop-license", r=>r.fulfill({json:{state:"unavailable",account:"Alice"}}));
    await page.route("**/api/environment/guest-systems",r=>r.fulfill({json:{fresh:true,system:"debian-13"}}));
    await page.route("**/api/start",r=>r.fulfill({status:402,body:"请激活"}));
  }
});
try {
  const p=denied.page;
  p.setDefaultTimeout(8500);
  await p.getByRole("button",{name:"首次启动 CCBox 环境"}).click();
  await p.locator("#desktop-license-code").waitFor();
  await p.getByRole("button",{name:"返回工作台"}).click();
  await p.getByRole("heading",{name:"准备启动 CCBox"}).waitFor();
  assert.equal(denied.state.initialization.required,true);
  console.log("PASS activation requested only on denied start, with a return to home");
} finally { await denied.browser.close(); }
