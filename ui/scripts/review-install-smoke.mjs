import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const clientContext={mode:"local",desktop_gateway:true,connection_id:"local",client_platform:"windows",server_platform:"windows",connection:{state:"connected"}};
for(const scenario of ["early completion","lost receipt","stale status","missing disk","read failure","storage disabled","folder retry","shared poll","stale completion","media failed","node unavailable"]) {
 let submissions=0, checks=0;
 const {page:p,browser,state}=await createWorkbench({
   clientContext,waitForReady:false,initialization:{required:true,lite:true},
   beforeNavigate:async(page,state)=>{
     state.status.local_vm_storage=true;
     await page.route("**/api/proxy",r=>r.fulfill({json:{active:false,sources:[],core_available:true}}));
     function finish(){
       state.status.job={id:"finished",kind:"setup",running:false};
       state.status.home_installation="pending";
       state.initialization.required=scenario==="stale status";
       state.initialization.storage_missing=scenario==="missing disk";
     }
     if(["early completion","stale status","missing disk"].includes(scenario)){
       await page.route("**/api/status",r=>{finish();return r.fallback()});
     }
     if(scenario==="storage disabled") await page.addInitScript(()=>{
       const original=Storage.prototype.getItem;
       Storage.prototype.getItem=function(key){if(key.includes("cage-active"))throw new Error("blocked");return original.call(this,key)};
       Storage.prototype.setItem=()=>{throw new Error("quota")};
     });
     await page.route("**/api/environment/initialization",r=>{
       if(r.request().method()==="GET"&&state.status.home_installation)checks++;
       if(scenario==="read failure")return r.fulfill({status:503,body:"fixture unavailable"});
       if(r.request().method()!=="POST"||r.request().postDataJSON()?.action!=="prepare-media")return r.fallback();
       submissions++;
       if(scenario==="lost receipt"){finish();return r.abort("failed")}
       state.status.job={id:"new",running:true,kind:"setup"};
       return r.fulfill({json:state.status.job});
     });
     await page.route("**/api/environment/storage",r=>r.fulfill({json:{directory:"D:/BoxData",free_gib:100}}));
     await page.route("**/api/environment/virtualization",r=>r.fulfill({json:{ready:true}}));
     if(scenario==="node unavailable"){
       state.initialization.required=false;
       state.status.home_installation="pending";
       await page.route("**/api/proxy",r=>r.fulfill({json:{core_available:false,active:false,sources:[{id:"s",name:"fixture",nodes:[{name:"A",id:"n",type:"http"}]}]}}));
     }
   }
 });
 try {
   p.setDefaultTimeout(6000);
   if(["early completion","lost receipt"].includes(scenario)){
     if(scenario==="lost receipt")await p.getByRole("button",{name:"开始安装"}).click();
     await p.getByLabel("订阅链接",{exact:true}).waitFor();
     assert.ok(checks>0);
     assert.equal(submissions,scenario==="lost receipt"?1:0);
   }else if(["stale status","missing disk"].includes(scenario)){
     await p.getByRole("heading",{name:"欢迎使用 CCBox"}).waitFor();
     await p.waitForTimeout(800);
     assert.ok(checks>0);
     assert.equal(await p.locator(".cc-first-route").count(),0);
   }else if(scenario==="read failure"){
     await p.getByText("继续准备 CCBox").waitFor();
     assert.equal(await p.getByRole("navigation",{name:"主导航"}).count(),1);
   }else if(scenario==="node unavailable"){
     await p.locator(".cc-first-route").getByText(/代理核心不可用/).waitFor();
   }else{
     await p.getByRole("heading",{name:"欢迎使用 CCBox"}).waitFor();
     const button=p.getByRole("button",{name:"开始安装"});
     await p.waitForFunction(()=>!document.querySelector(".initialization-actions button.primary")?.disabled);
     if(scenario==="folder retry"){
       await p.evaluate(()=>{let n=0;window.chooseTestFolder=()=>{if(!n++)throw new Error("unavailable");return "E:/fixture"}});
       await p.getByRole("button",{name:"选择文件夹"}).click();
       await p.getByRole("alert").getByRole("button").last().click();
       assert.equal(await p.locator("#initialization-directory").inputValue(),"E:/fixture");
     }
     if(scenario==="shared poll"){
       const count=()=>state.requests.filter(r=>r.path==="/status").length;
       const start=count(); await p.waitForTimeout(3300);
       assert.ok(count()-start<=2,"duplicate status polling");
     }
     if(["stale completion","media failed"].includes(scenario)){
       await button.click();await p.getByText("正在准备你的环境",{exact:true}).first().waitFor();
       if(scenario==="stale completion"){
         state.status.job={id:"old",kind:"setup",running:false};
         await p.waitForTimeout(3400);
         assert.ok(await p.getByRole("region",{name:"工作台首页"}).count());
         assert.equal(await p.getByText("正在准备你的环境",{exact:true}).count(),1);
       }else{
         state.status.job={id:"new",kind:"setup",running:false,error:"failed"};
         await p.getByText("继续完成环境安装").waitFor();
         assert.equal(await p.getByText(/自动进入网络配置/).count(),0);
       }
     }
   }
   console.log("PASS",scenario);
 }catch(e){console.error("FAIL",scenario,e.message);process.exitCode=1}finally{await browser.close()}
}
