import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

const clients = [
  {provider:"codex", installed:true, session:{id:"sessionA",profileId:"a"}},
  {provider:"antigravity", installed:true},
  {provider:"grok", installed:true},
];
const index = {revision:1, profiles:[
  {id:"a",provider:"codex",label:"Team"},
  {id:"b",provider:"codex",label:"Personal"},
], defaultByProvider:{codex:"b"}};
const writes = [];
let claudeReads = 0;
let usageRequests = 0;
const { browser, page, errors, state } = await createWorkbench({
  sidebarPlatforms: ["claude","codex","antigravity","grok"],
  viewport:{width:1024,height:640},
  beforeNavigate:async (page,state) => {
    state.account.guest_system = "debian-13";
    Object.assign(state.status,{guest_system:"debian-13",vm_running:true,ready:true,safety:readySafety()});
    await page.route("**/api/claude-desktop",route => route.fulfill({json:{installed:true,running:false}}));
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
      if (path.endsWith("/grok/open")) {
        assert.equal(body.profileId,"g1");
        assert.equal(body.confirmSwitch,undefined);
        clients[2].session = {id:"sessionG",profileId:body.profileId};
      } else if (path.endsWith("/open")) {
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
  const sidebar = page.locator(".workspace-sidebar");
  const platforms = sidebar.locator(".platform-toggle");
  await platforms.nth(3).waitFor();
  assert.deepEqual(await platforms.allTextContents(), ["Antigravity","Claude","Codex","Grok"]);
  assert.equal(await page.locator(".cc-app-link, .workspace-sidebar .sidebar-project, .workspace-sidebar .project-heading, .workspace-sidebar .terminal-group, .workspace-sidebar [data-terminal-location]").count(),0);
  assert.equal(await sidebar.locator(".client-launch").count(),0);
  const icons = sidebar.locator(".platform-toggle img");
  assert.equal(await icons.count(),4);
  await icons.evaluateAll(nodes => Promise.all(nodes.map(node => node.decode())));
  assert.ok(await icons.evaluateAll(nodes => nodes.every(node => node.naturalWidth && (node.src.startsWith("data:") || new URL(node.src).origin === location.origin))));
  for (const name of ["Claude","Codex","Antigravity","Grok"]) {
    await click("展开 "+name,sidebar);
    assert.deepEqual(await sidebar.locator(".client-name").allTextContents(), name==="Claude" ? ["网页版","客户端","Claude Code"] : ["网页版","客户端"]);
    await click("收起 "+name,sidebar);
  }
  for (const [name,url] of [["Claude","https://claude.ai/"],["Codex","https://chatgpt.com/codex"],["Antigravity","https://antigravity.google.com/remote"],["Grok","https://grok.com/"]]) {
    await click("展开 "+name,sidebar);
    await click("打开 "+name+" 网页版",sidebar);
    await sidebar.locator('.web-launch[aria-current="page"]').waitFor();
    await click("工作台",sidebar);
    await click("打开 "+name+" 网页版",sidebar);
    await sidebar.locator('.web-launch[aria-current="page"]').waitFor();
    const opened = state.requests.filter(req=>req.path==="/browser/new" && req.body.url===url);
    assert.equal(opened.length,1);
    assert.equal(opened[0].body.platform, name.toLowerCase());
    assert.equal(opened[0].body.incognito, false);
    assert.equal(opened[0].body.browserProfile,name==="Codex"?"a":undefined);
    await page.locator(".browser-user").filter({hasText:name==="Codex"?"Team":name}).waitFor();
    assert.equal(await page.locator(".browser-tabs [role=tab]").count(), 1);
    await click("工作台",sidebar);
    await click("收起 "+name,sidebar);
  }
  await click("展开 Grok",sidebar);
  await click("打开 Grok 客户端",sidebar);
  await page.getByRole("button",{name:"Grok Build",pressed:true}).waitFor();
  await click("工作台",sidebar);
  await click("展开 Claude",sidebar);
  const verifyLayout = async () => {
    const bounds = await sidebar.evaluate(root => {
      const rect = selector => root.querySelector(selector).getBoundingClientRect();
      return { browser: rect(".sidebar-navigation").bottom, clients: rect(".sidebar-clients").top,
        footer: rect(".sidebar-bottom").top, last: rect('[data-platform="grok"]').bottom,
        overflow: root.scrollWidth - root.clientWidth };
    });
    assert.ok(bounds.clients >= bounds.browser && bounds.footer >= bounds.last && bounds.overflow <= 1,JSON.stringify(bounds));
  };
  await verifyLayout();
  await page.setViewportSize({width:820,height:640});
  await verifyLayout();
  if (process.env.CAGE_TEST_CAPTURE) await page.screenshot({path:process.env.CAGE_TEST_CAPTURE+"/sidebar-clients.png"});
  if (process.env.CAGE_TEST_CAPTURE) {
    await page.emulateMedia({colorScheme:"dark"});
    await page.evaluate(() => Promise.all(document.getAnimations().filter(a=>a.playState==="running" && a.effect.getTiming().iterations===1).map(a=>a.finished.catch(()=>{}))));
    await page.screenshot({animations:"disabled",path:process.env.CAGE_TEST_CAPTURE+"/sidebar-dark.png"});
    await page.emulateMedia({colorScheme:"light"});
  }
  await click("展开 Codex",sidebar);
  assert.match(await sidebar.locator('[data-client="codex"] .client-launch').getAttribute("title"),/Team/);
  await click("打开 Codex 客户端",sidebar);
  await page.getByRole("main",{name:"Codex · Team"}).waitFor();
  await click("停止 Codex", sidebar);
  await click("取消",page.getByRole("dialog"));
  await click("展开 Codex 账号", sidebar);
  await click("切换至 Personal", sidebar);
  await click("取消",page.getByRole("dialog"));
  await click("展开 Claude", sidebar);
  await click("展开 Claude Desktop",sidebar);
  assert.equal(await sidebar.locator('[data-client="desktop"] .client-choices button').count(),4);
  await click("收起 Claude Desktop",sidebar);
  assert.equal(writes.length,0);
  await click("展开 Antigravity",sidebar);
  assert.match(await sidebar.locator('[data-client="antigravity"] .client-launch').getAttribute("title"),/账号管理/);
  await click("打开 Antigravity 客户端",sidebar);
  await page.getByRole("button",{name:"添加账号",exact:true}).waitFor();
  await click("工作台",sidebar);
  await click("账号管理",sidebar);
  const before = claudeReads;
  const refreshed = page.waitForResponse(r => r.url().includes("/api/claude-accounts") && r.request().method()==="GET");
  await click("刷新",page.locator(".provider-filters"));
  await refreshed;
  assert.ok(claudeReads>before);
  assert.equal(usageRequests,0);
  await click("Codex");
  const b = page.getByRole("article",{name:"Personal"});
  await b.getByRole("button",{name:"打开网页版",pressed:false}).waitFor();
  await click("打开网页版",b);
  const badge = page.locator(".browser-user");
  await badge.filter({hasText:"Personal"}).waitFor();
  assert.equal(await page.locator(".browser-tabs [role=tab]").count(),1);
  const webRequests = () => state.requests.filter(req=>req.path==="/browser/new" && req.body.platform==="codex").map(req=>req.body.browserProfile);
  assert.deepEqual(webRequests(),["a","b"]);
  await click("账号管理",sidebar);
  const team=page.getByRole("article",{name:"Team"});
  await click("打开网页版",team);
  await badge.filter({hasText:"Team"}).waitFor();
  await click("账号管理",sidebar);
  await click("切换至此资料",b);
  await click("取消",page.getByRole("dialog"));
  assert.equal(writes.length,0);
  await team.getByText("当前网页用户").waitFor();
  await click("设为默认");
  await click("归档",b);
  await click("归档",page.getByRole("dialog"));
  assert.equal(await b.getByRole("button",{name:"永久清除"}).isDisabled(),true);
  assert.equal(await b.getByRole("button",{name:"打开网页版"}).count(),0);
  await click("恢复资料",b);
  await click("Antigravity");
  await click("添加账号");
  await page.getByLabel("资料别名").fill("Another");
  await click("保存");
  await page.getByRole("article",{name:"Another"}).waitFor();
  await click("检查更新");
  await click("更新应用");
  await click("取消",page.getByRole("dialog"));
  assert.equal(writes.at(-1).body.action,"check");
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
  if (!await sidebar.locator('[data-platform="codex"] .web-launch').count()) await click("展开 Codex",sidebar);
  await click("打开 Codex 网页版",sidebar);
  await badge.filter({hasText:"Personal"}).waitFor();
  assert.deepEqual(webRequests(),["a","b"]);
  assert.equal(await page.locator(".browser-tabs [role=tab]").count(),1);
  clients[2].installed = true;
  index.profiles.push({id:"g1",provider:"grok",label:"Builder"});
  await click("工作台",sidebar);
  await click("账号管理",sidebar);
  await page.getByRole("article",{name:"Builder"}).waitFor();
  await click("展开 Grok",sidebar);
  await click("打开 Grok 客户端",sidebar);
  await page.getByRole("main",{name:"Grok Build · Builder"}).waitFor();
  assert.equal(writes.filter(req=>req.path.endsWith("/grok/open")).length,1);
  await click("停止 Grok Build", sidebar);
  await click("取消",page.getByRole("dialog"));
  assert.deepEqual(errors,[]);
  console.log("Client launchers, profiles, maintenance review, session switching and hide passed");
} finally { await browser.close(); }
