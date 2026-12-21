import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { assessment } from "../src/control-center.mjs";

const calls=[];
let trial={state:"trial_offline"};
const workspaceActions=[];
const clientContext={mode:"local",desktop_gateway:true,connection_id:"local",client_platform:"windows",server_platform:"windows",connection:{state:"connected"}};
const {page,browser,state,errors}=await createWorkbench({
  waitForReady:false,initialization:{required:true,full:true},clientContext,
  beforeNavigate:async (page,state)=>{
    state.status.local_vm_storage=true;
    state.account={exists:false,unlocked:false,online_enabled:true,quick_start:true,macos_account_host:true};
    await page.route("**/api/client/trusted-login",r=>{
      workspaceActions.push(r.request().postDataJSON().action);
      Object.assign(state.account,{exists:true,unlocked:true,username:"本机用户",trusted_local:true,quick_start:false});
      return r.fulfill({json:{ok:true}});
    });
    await page.route("**/api/account/online",r=>r.fulfill({json:{linked:false}}));
    await page.route("**/api/account/online-reset",r=>{
      assert.equal(r.request().postDataJSON().reset_code,"TEST-ONLY");
      return r.fulfill({json:state.account});
    });
    await page.route("**/api/account/link",r=>{
      const {kind,username,contact}=r.request().postDataJSON();
      if(kind==="register"){
        assert.equal(contact,"test@example.org");
        assert.ok(!username);
        return r.fulfill({status:409,contentType:"text/plain; charset=utf-8",body:"用户名已被注册"});
      }
      assert.equal(contact,undefined);
      assert.equal(kind,"login");
      state.account.online_username=username;
      trial={state:"active",account:username,expires:Math.floor(Date.now()/1000)+864000};
      return r.fulfill({json:state.account});
    });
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
  const tool = page.getByRole("checkbox",{name:/Claude Code/});
  assert.equal(await tool.isChecked(),false);
  await tool.check();
  await tool.uncheck();
  assert.deepEqual(workspaceActions,["create"]);
  assert.equal(state.requests.some(r=>["/account/create","/account/login","/account/link"].includes(r.path)),false);
  await page.getByText("待首次设置", {exact:true}).waitFor();
  const unavailable=page.getByRole("button",{name:"试用资格暂时无法确认 · 重试"});
  await unavailable.waitFor();
  trial={state:"eligible",trial_minutes:95};
  await unavailable.click();
  await page.locator(".cc-trial-time").filter({hasText:"1 小时 35 分钟"}).waitFor();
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
  assert.equal(state.requests.find(r=>r.path==="/environment/initialization" && r.body?.action==="install").body.defer_cli,true);
  assert.equal(calls[0].guest_system,"debian-13");
  const now=new Date().toISOString();
  const checks=assessment({}).rows.map(({id})=>({id,state:"passed",critical:true,evidence:"fixture",checked_at:now}));
  trial={state:"trial",remaining:21600};
  Object.assign(state.status,{ready:true,vm_running:true,job:{id:"launch",running:false,kind:"start"},safety:{
    gate:{mode:"open",until:new Date(Date.now()+300000).toISOString(),run_id:"run",report:{id:"good"}},
    report:{id:"good",created_at:now,run_id:"run",check_id:"one",checks},
  }});
  await page.locator(".cc-trial-time").filter({hasText:"试用剩余"}).waitFor();
  assert.equal(state.initialization.required,false);
  trial={state:"trial",remaining:2};
  await page.evaluate(()=>document.dispatchEvent(new Event("visibilitychange")));
  await page.locator(".cc-trial-time").filter({hasText:"请保存工作"}).waitFor();
  trial={state:"trial_expired"};
  await page.locator(".cc-trial-time").filter({hasText:"试用已结束"}).click();
  await page.locator("#desktop-license-code").waitFor();
  await page.getByRole("button",{name:"登录或注册 CCBox 账户"}).click();
  await page.getByRole("button",{name:"没有账户？注册"}).click();
  await page.getByLabel("确认账户密码",{exact:true}).waitFor();
  const contact=page.getByLabel("手机号或邮箱",{exact:true});
  assert.equal(await contact.evaluate(el=>el.required),true);
  assert.equal(await page.getByText("无需验证码",{exact:false}).isVisible(),true);
  assert.equal(await page.getByLabel("用户名",{exact:true}).count(),0);
  assert.equal(await page.locator(".account-online-settings form input").count(),3);
  await page.getByLabel("设置账户密码",{exact:true}).fill("test-password");
  await page.getByLabel("确认账户密码",{exact:true}).fill("test-password");
  await page.getByRole("button",{name:"注册并登录"}).click();
  assert.equal(await contact.evaluate(el=>el.validity.valueMissing),true);
  await contact.fill(" test@example.org ");
  await page.getByRole("button",{name:"注册并登录"}).click();
  await page.getByText("用户名已被注册").waitFor();
  await page.getByRole("button",{name:"已有账户？登录"}).click();
  await page.getByRole("button",{name:"忘记密码？"}).click();
  await page.getByLabel("用户名",{exact:true}).fill("Alice");
  await page.getByLabel("重置码",{exact:true}).fill("TEST-ONLY");
  await page.getByLabel("新密码",{exact:true}).fill("new-password");
  await page.getByLabel("确认账户密码",{exact:true}).fill("new-password");
  await page.getByRole("button",{name:"重置密码",exact:true}).click();
  await page.getByLabel("账户密码",{exact:true}).fill("new-password");
  await page.getByRole("button",{name:"登录",exact:true}).click();
  await page.getByText("此设备已激活",{exact:true}).waitFor();
  assert.equal(state.account.trusted_local,true);
  assert.equal(calls.length,1);
  assert.deepEqual(errors,[]);
  console.log("PASS home without activation, explicit start, inline installation, trial after readiness, expiry warning and activation");
} catch (error) {console.log(errors,(await page.locator("body").innerText()).slice(0,500));throw error;}
finally {await browser.close();}

// An ineligible account still reaches the workbench and can return to settings.
const denied = await createWorkbench({
  waitForReady:false, initialization:{required:true,full:true},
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
  const cli=p.getByRole("checkbox",{name:/安装 Claude Code/});
  await cli.check();
  await p.getByRole("button",{name:"首次启动 CCBox 环境"}).click();
  await p.locator("#desktop-license-code").waitFor();
  await p.getByRole("button",{name:"返回工作台"}).click();
  await p.getByRole("heading",{name:"准备启动 CCBox"}).waitFor();
  assert.equal(await cli.isChecked(),true);
  await cli.uncheck();
  await p.getByRole("button",{name:"首次启动 CCBox 环境"}).click();
  await p.locator("#desktop-license-code").waitFor();
  assert.deepEqual(denied.state.requests.filter(r=>r.path==="/environment/initialization" && r.body?.action==="install").map(r=>r.body.defer_cli),[false,true]);
  assert.equal(denied.state.initialization.required,true);
  console.log("PASS activation requested only on denied start, with a return to home");
} finally { await denied.browser.close(); }

const lite=await createWorkbench({
  waitForReady:false,initialization:{required:true,lite:true},clientContext,
  beforeNavigate:async (page,state)=>{
    state.status.local_vm_storage=true;
    await page.route("**/api/start",r=>{
      state.status.job={id:"lite",running:true,kind:"start",message:"正在安装组件"};
      return r.fulfill({json:state.status.job});
    });
    await page.route("**/api/environment/storage",r=>r.fulfill({json:{directory:"/tmp/test-lite",has_environment:false}}));
    await page.route("**/api/environment/guest-systems",r=>r.fulfill({json:{fresh:true,available:true,system:"debian-13",linux_systems:["debian-13"]}}));
    await page.route("**/api/environment/virtualization", r=>r.fulfill({json:{ready:true}}));
  }
});
try{
 const p=lite.page;
 p.setDefaultTimeout(8500);
 await p.getByRole("heading",{name:"快速设置 CCBox"}).waitFor();
 assert.equal(await p.getByRole("heading",{name:"准备启动 CCBox"}).count(),0);
 await p.getByRole("button",{name:"下一步，选择线路"}).click();
 await p.getByRole("heading",{name:"选择你的线路"}).waitFor();
 assert.equal(await p.getByRole("heading",{name:"准备启动 CCBox"}).count(),0);
 assert.equal(lite.state.initialization.required,true);
 await p.getByRole("button",{name:"创建并启动环境"}).click();
 await p.getByRole("heading",{name:"正在准备你的环境"}).waitFor();
 assert.equal(await p.getByRole("button",{name:"进入工作台"}).count(),0);
 assert.equal(lite.state.initialization.required,true);
 const now=new Date().toISOString();
 const checks=assessment({}).rows.map(({id})=>({id,state:"passed",critical:true,evidence:"fixture",checked_at:now}));
 Object.assign(lite.state.status,{ready:true,vm_running:true,job:{id:"lite",running:false,kind:"start"},safety:{
   gate:{mode:"open",until:new Date(Date.now()+300000).toISOString(),run_id:"run",report:{id:"good"}},
   report:{id:"good",created_at:now,run_id:"run",check_id:"one",checks},
 }});
 await p.getByRole("button",{name:"进入工作台",exact:true}).click();
 await p.getByRole("region",{name:"工作台首页"}).waitFor();
 assert.equal(lite.state.initialization.required,false);
 assert.deepEqual(lite.errors,[]);
 console.log("PASS lite opens setup, selects components and requests a route before workbench");
}finally{await lite.browser.close();}
