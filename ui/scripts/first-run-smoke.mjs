import assert from "node:assert/strict";
import { checkHomeScrolling, chooseInline, createWorkbench } from "./workbench-fixture.mjs";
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
  assert.equal(await page.locator(".sidebar-clients").count(),0);
  const tool = page.getByRole("checkbox",{name:/Claude Code/});
  assert.equal(await tool.isChecked(),false);
  await tool.check();
  await tool.uncheck();
  assert.deepEqual(workspaceActions,["create"]);
  assert.equal(state.requests.some(r=>["/account/create","/account/login","/account/link"].includes(r.path)),false);
  await page.getByText("首次环境安装", {exact:true}).waitFor();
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
  await page.locator(".cc-first-install").getByRole("button",{ name:"停止安装"}).waitFor();
  const preparing = page.locator(".cc-first-install").getByRole("progressbar", { name: "正在安装环境" });
  await preparing.waitFor();
  assert.equal(await preparing.getAttribute("aria-valuenow"), null);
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
  await page.getByRole("dialog",{name:"兑换激活码"}).locator("#desktop-license-code").waitFor();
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
    await page.route("**/api/environment/initialization",r=>{
      const body=r.request().method()==="POST"?r.request().postDataJSON():null;
      if(body?.action!=="prepare-media") return r.fallback();
      assert.equal(body.guest_system,"debian-13");
      state.status.job={id:"lite",running:true,kind:"setup",setup_progress:{phase:"image",system:"debian-13",operation:"verify",label:"正在校验内置 Debian 13 镜像",received:1048576,total:4194304}};
      return r.fulfill({json:state.status.job});
    });
    await page.route("**/api/environment/storage",r=>r.fulfill({json:{directory:"D:\\CCBox\\BoxData",free_gib:82,disk_limit_gib:24,has_environment:false}}));
    await page.route("**/api/environment/guest-systems",r=>r.fulfill({json:{fresh:true,available:true,system:"debian-13",linux_systems:["debian-13"]}}));
    await page.route("**/api/environment/virtualization", r=>r.fulfill({json:{ready:true}}));
  }
});
try{
 const p=lite.page;
 p.setDefaultTimeout(8500);
 await p.getByRole("heading",{name:"欢迎使用 CCBox"}).waitFor();
 const capture=async name=>{if(process.env.CCBOX_WIZARD_SHOTS) await p.screenshot({path:process.env.CCBOX_WIZARD_SHOTS+"/"+name+".png",animations:"disabled"})};
 await p.getByRole("button",{name:"开始安装"}).waitFor();
 await p.waitForFunction(()=>!document.querySelector(".initialization-actions button.primary")?.disabled);
 const steps=p.getByRole("list",{name:"安装阶段"});
 const checkStep=async label=>assert.ok((await steps.locator('[aria-current="step"]').innerText()).includes(label));
 await checkStep("准备系统");
 await p.getByRole("navigation",{name:"主导航"}).waitFor();
 await p.getByText("已内置系统镜像",{exact:true}).waitFor();
 assert.equal(await p.locator(".initialization-wizard,.cc-power,.sidebar-clients,.sidebar-project,.connection-tools-link").count(),0);
 await capture("lite-start");
 await p.setViewportSize({width:820,height:650});
 assert.equal(await steps.evaluate(el=>getComputedStyle(el).flexDirection),"row");
 assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
 await p.setViewportSize({width:1280,height:850});
 await p.getByRole("button",{name:"开始安装"}).click();
 await p.getByRole("heading",{name:"正在准备你的环境"}).waitFor();
 await p.getByText("正在校验内置 Debian 13 镜像").waitFor();
 await checkStep("准备系统");
 await capture("lite-progress");
 assert.equal(await p.getByRole("button",{name:/^(进入工作台|完成设置)$/}).count(),0);
 assert.equal(await p.getByRole("region",{name:"工作台首页"}).count(),1);
 lite.state.status.job={...lite.state.status.job,running:false,error:"网络中断，已保留进度"};
 await p.getByRole("button",{name:"继续安装"}).click();
 await p.getByRole("heading",{name:"正在准备你的环境"}).waitFor();
 lite.state.status.job={id:"lite",running:false,kind:"setup"};
 lite.state.status.home_installation="pending";
 let configured=false, expired=false, starts=0, imports=0, applies=0;
 const sources=[];
 await p.route("**/api/proxy",r=>expired?r.fulfill({json:{active:true,selected:"old",route:["old"],
   sources:[{id:"sub",name:"已过期的测试来源",remote:true,usage:"expire=100",nodes:[{id:"old",name:"旧节点",type:"http"}]}]}}):
   configured?r.fallback():r.fulfill({json:{active:false,sources,port:17896,core_available:true}}));
 await p.route("**/api/proxy/import",r=>{
   const input=r.request().postDataJSON();
   assert.equal(input.host_download,true);
   assert.equal(input.url,"https://example.invalid/fixture");
   imports++;
   if(imports===2) sources.push({id:"sub",name:"测试订阅",nodes:[{id:"other",name:"其他节点"},{id:"fixture-node",name:"测试节点"}]});
   lite.state.status.job={id:"import-"+imports,kind:"proxy",running:false,error:imports===1?"订阅暂不可用":""};
   return r.fulfill({json:lite.state.status.job});
 });
 await p.route("**/api/proxy/route",r=>{
   assert.deepEqual(r.request().postDataJSON(),{node_ids:["fixture-node"],port:17896});
   applies++;
   configured=applies===2;
   lite.state.status.job={id:"route-"+applies,kind:"proxy",running:false,error:configured?"":"节点暂不可用"};
   return r.fulfill({json:lite.state.status.job});
 });
 await p.route("**/api/start",r=>{
   starts++;
   lite.state.status.exit_management=true;
   lite.state.status.location={ip:"203.0.113.8",country:"美国",city:"洛杉矶"};
   lite.state.status.safety={exit_ip:"203.0.113.8"};
   lite.state.status.job={id:"install-"+starts,kind:"start",running:true,power:{steps:[{id:"exit",state:"done"},{id:"setup",state:"running"}]},
     setup_progress:{phase:"tools",label:"正在下载 Claude Code",received:71303168,total:104857600,bytes_per_second:2097152}};
   return r.fulfill({json:lite.state.status.job});
 });
 lite.state.initialization.required=false;
 assert.equal(lite.state.requests.some(r=>r.path==="/start" || r.body?.action==="complete"),false);
 await p.getByLabel("订阅链接",{exact:true}).waitFor();
 assert.equal(await p.getByRole("button",{name:/^(进入工作台|完成设置)$/}).count(),0);
 await checkStep("网络线路");
 await p.getByRole("region",{name:"工作台首页"}).waitFor();
 const card=p.locator(".cc-install-card");
 const apps=p.locator(".sidebar-clients");
 const link=card.getByLabel("订阅链接",{exact:true});
 await link.waitFor();
 await card.getByText(/Clash、FlClash/).waitFor();
 assert.equal(await p.locator(".cc-overview").count(),0);
 assert.equal(await p.locator(".cc-assessment").count(),0);
 assert.equal(await apps.count(),0);
 await capture("home-first");
 await p.setViewportSize({width:790,height:640});
 assert.ok(await card.evaluate(el=>el.scrollWidth<=el.clientWidth));
 await p.setViewportSize({width:1280,height:850});
 assert.equal(await p.locator(".cc-power").count(),0);
 await link.waitFor();
 assert.equal(await p.locator(".cc-lines").count(),0);
 assert.equal(starts,0);
 configured=true;
 expired=true;
 await p.reload();
 await card.getByText(/订阅.*到期/).first().waitFor({timeout:5000});
 assert.match(await card.locator('[aria-current="step"]').innerText(), /网络线路/);
 assert.ok(await card.getByRole("button",{name:"开始安装"}).isEnabled());
 await card.getByRole("button",{name:"检查线路"}).click();
 await card.getByRole("combobox",{name:"选择节点"}).waitFor();
 assert.equal(await p.locator(".cc-lines").count(),0);
 assert.equal(starts,0);
 expired=false; configured=false;
 await p.reload();
 await link.fill("https://example.invalid/fixture");
 const submit=card.getByRole("button",{name:"导入订阅",exact:true});
 await submit.click();
 await card.getByText("订阅暂不可用").waitFor();
 assert.equal(await link.inputValue(),"https://example.invalid/fixture");
 await submit.click();
 const next=card.getByRole("button",{name:"下一步",exact:true});
 await next.waitFor();
 assert.ok(await next.isDisabled());
 await chooseInline(card.getByRole("combobox",{name:"选择节点"}),"fixture-node");
 await capture("home-nodes");
 assert.equal(applies,0);
 await next.click();
 await card.getByText("节点暂不可用").waitFor();
 assert.equal(starts,0);
 await next.click();
 await card.getByText("正在下载 Claude Code").waitFor();
 assert.equal(applies,2);
 assert.equal(starts,1);
 assert.equal(await apps.count(),0);
 await p.getByRole("button",{name:"停止安装",exact:true}).waitFor();
 await card.getByRole("heading",{name:"正在安装环境"}).waitFor();
 assert.equal(await p.locator(".cc-assessment").count(),0);
 await p.locator(".cc-install-banner").getByText("203.0.113.8",{exact:true}).waitFor({timeout:5000});
 assert.equal(await card.locator('li[aria-current="step"]').innerText().then(s=>s.includes("软件安装")),true);
 assert.equal(await card.getByRole("progressbar",{name:"安装总进度"}).count(),0);
 await capture("home-progress");
 await p.addInitScript(()=>{
   window.showedWizard=false;
   new MutationObserver(()=>{ if(document.querySelector(".initialization-wizard")) window.showedWizard=true; })
     .observe(document,{childList:true,subtree:true});
 });
 await p.reload();
 await card.getByText("正在下载 Claude Code").waitFor();
 assert.equal(await p.evaluate(()=>window.showedWizard),false);
 assert.equal(await p.locator(".cc-storage").count(),0);
 await card.getByRole("button",{name:"操作详情"}).click();
 await p.getByRole("dialog").waitFor();
 await p.keyboard.press("Escape");
 lite.state.status.job={...lite.state.status.job,running:false,error:"测试软件包下载中断"};
 lite.state.status.home_installation="resume";
 lite.state.status.vm_running=true;
 await card.getByRole("alert").waitFor();
 await card.getByRole("button",{name:"重试安装"}).click();
 await card.getByText("正在下载 Claude Code").waitFor();
 lite.state.status.vm_running=false;
 lite.state.status.job={id:"stopped",kind:"stop",running:false};
 await card.getByRole("button",{name:"继续安装"}).waitFor();
 await p.reload();
 await card.getByRole("button",{name:"继续安装"}).click();
 await card.getByText("正在下载 Claude Code").waitFor();
 assert.equal(starts,3);
 delete lite.state.status.home_installation;
 lite.state.status.job.power.steps=[{id:"network",state:"running"}];
 lite.state.status.job.setup_progress={phase:"services",label:"正在启动浏览器和编辑器"};
 await card.locator('[aria-current="step"]').getByText("环境检测",{exact:false}).or(card.locator('[aria-current="step"]').filter({hasText:"环境检测"})).first().waitFor({timeout:5000});
 await p.locator(".cc-assessment").waitFor({timeout:5000});
 await capture("checking");
 assert.equal(await card.getByRole("progressbar").count(),0);
 assert.equal(await apps.count(),0);
 assert.equal(await p.locator(".initialization-wizard").count(),0);
 await p.setViewportSize({width:940,height:610});
 await checkHomeScrolling(p);
 await p.setViewportSize({width:820,height:520});
 await checkHomeScrolling(p);
 await p.setViewportSize({width:1280,height:850});
 Object.assign(lite.state.status,{ready:true,vm_running:true,job:{id:"install-3",kind:"start",running:false}});
 await p.locator(".connection-tools-link").waitFor();
 assert.deepEqual(await apps.locator(".platform-toggle").allTextContents(),["Claude"]);
 assert.equal(await card.count(),0);
 Object.assign(lite.state.status,{ready:false,vm_running:false,job:{id:"stop",kind:"stop",running:false}});
 await p.reload();
 await p.getByRole("button",{name:"平台管理",exact:true}).waitFor();
 assert.deepEqual(await apps.locator(".platform-toggle").allTextContents(),["Claude"]);
 assert.equal(await card.count(),0);
 assert.deepEqual(lite.errors,[]);
 console.log("PASS bundled setup stays in workbench and advances to network automatically, with no premature guest boot");
}finally{await lite.browser.close();}
