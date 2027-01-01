import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

const clients = [
  {provider:"codex", installed:true, session:{id:"sessionA",profileId:"a"}},
  {provider:"antigravity", installed:false},
];
const index = {revision:1, profiles:[
  {id:"a",provider:"codex",label:"Team"},
  {id:"b",provider:"codex",label:"Personal"},
], defaultByProvider:{codex:"b"}};
const writes = [];
let claudeReads = 0;
let usageRequests = 0;
const { browser, page, errors } = await createWorkbench({
  viewport:{width:1024,height:640},
  beforeNavigate:async (page,state) => {
    state.account.guest_system = "debian-13";
    Object.assign(state.status,{guest_system:"debian-13",vm_running:true,ready:true,safety:readySafety()});
    await page.route("**/api/claude-accounts*", route => {
      if (route.request().method()==="GET") claudeReads++; else usageRequests++;
      return route.fulfill({json:{accounts:[],detection_status:claudeReads>1?"ready":"offline"}});
    });
    await page.route("**/api/ai-**", route => {
      const req = route.request();
      const path = new URL(req.url()).pathname;
      if (req.method() === "GET") {
        if (new URL(req.url()).searchParams.has("jobId")) return route.fulfill({json:state.status.job});
        if (path.endsWith("/ai-clients")) return route.fulfill({json:{supported:true,clients}});
        if (path.endsWith("/ai-profiles")) return route.fulfill({json:index});
        return route.fulfill({status:409,body:"display offline"});
      }
      const body = req.postDataJSON();
      writes.push({path,body});
      if (path.includes("ai-profiles")) {
        if (body.action === "prepare-purge") return route.fulfill({json:{ticket:"mock-ticket"}});
        assert.equal(body.revision,index.revision++);
        if (body.action === "archive") index.profiles[1].archived = true;
        else if (body.action === "restore") index.profiles[1].archived = false;
        else if (body.action === "set-default") index.defaultByProvider.codex = "a";
        else index.profiles.push({id:"c",provider:body.provider,label:body.label});
        return route.fulfill({json:index});
      }
      if (body.action === "check-remove") clients[1].plan = {id:"p2",version:"1.0",summary:"test",removeOnly:true};
      if (body.action === "check") clients[1].plan = {id:"p",version:"1.0",summary:"12 MiB"};
      if (path.endsWith("/open")) {
        assert.equal(body.expectedSessionId,"sessionA");
        assert.equal(body.confirmSwitch,true);
        clients[0].session = {id:"sessionB",profileId:body.profileId};
      }
      state.status.job = {id:"mock-"+writes.length, running:false,kind:"ai-client-open"};
      return route.fulfill({json:state.status.job});
    });
  },
});
try {
  page.setDefaultTimeout(10000);
  const click = (name, scope=page) => scope.getByRole("button",{name, exact:true}).click();
  await page.locator(".cc-app-link").nth(4).waitFor();
  assert.equal(await page.locator(".cc-app-link").count(),5);
  assert.match(await page.locator(".cc-app-link").nth(3).textContent(),/Team/);
  await click("账号管理");
  const before = claudeReads;
  const refreshed = page.waitForResponse(r => r.url().includes("/api/claude-accounts") && r.request().method()==="GET");
  await click("刷新",page.locator(".provider-filters"));
  await refreshed;
  assert.ok(claudeReads>before);
  assert.equal(usageRequests,0);
  await click("Codex");
  const b = page.getByRole("article",{name:"Personal"});
  await click("切换至此资料",b);
  await click("取消",page.getByRole("dialog"));
  assert.equal(writes.length,0);
  await click("设为默认");
  await click("归档",b);
  await click("归档",page.getByRole("dialog"));
  assert.equal(await b.getByRole("button",{name:"永久清除"}).isDisabled(),true);
  await click("恢复资料",b);
  await click("Antigravity");
  await click("添加账号");
  await page.getByLabel("资料别名").fill("Another");
  await click("保存");
  await page.getByRole("article",{name:"Another"}).waitFor();
  await click("检查安装包");
  await click("安装");
  await click("取消",page.getByRole("dialog"));
  assert.equal(writes.at(-1).body.action,"check");
  clients[1].installed = true;
  clients[1].plan = undefined;
  index.profiles.push({id:"privacy",provider:"antigravity",label:"private@example.test"});
  await page.evaluate(()=>window.dispatchEvent(new CustomEvent("ccbox-privacy",{detail:true})));
  await click("刷新",page.locator(".provider-filters"));
  await page.getByText("p***@***",{exact:true}).waitFor();
  assert.equal(await page.getByText("private@example.test").count(),0);
  await click("检查卸载范围");
  await click("卸载应用");
  await click("取消",page.getByRole("dialog"));
  assert.equal(writes.at(-1).body.action,"check-remove");
  await click("Codex");
  await click("切换至此资料",b);
  await click("停止并切换");
  await page.getByRole("main",{name:"Codex · Personal"}).waitFor();
  assert.equal(await page.getByRole("button",{name:"开始登录",exact:true}).isDisabled(),true,
    "a disconnected display cannot begin a login");
  await click("隐藏窗口");
  assert.equal(writes.at(-1).body.profileId,"b");
  assert.deepEqual(errors,[]);
  console.log("Client launchers, profiles, maintenance review, session switching and hide passed");
} finally { await browser.close(); }
