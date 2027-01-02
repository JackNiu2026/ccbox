import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

const clients = [
  {provider:"codex",installed:false}, {provider:"grok",installed:false},
  {provider:"antigravity",installed:false},
];
const desktop = {installed:false};
const writes = [];
let fail = true;
const { page, browser, errors, state } = await createWorkbench({
  viewport:{width:1100,height:720},
  beforeNavigate:async (page,state) => {
    state.account.guest_system = "debian-13";
    Object.assign(state.status,{guest_system:"debian-13",vm_running:true,ready:true,safety:readySafety()});
    await page.route("**/api/claude-accounts*", route => route.fulfill({json:{accounts:[],detection_status:"offline"}}));
    await page.route(/\/api\/(ai-.*|claude-desktop.*)/, route => {
      const req = route.request();
      const {pathname,searchParams} = new URL(req.url());
      if (req.method() === "GET") {
        const json = searchParams.has("jobId") ? state.status.job :
          pathname.endsWith("ai-clients") ? {supported:true,clients} :
          pathname.endsWith("ai-profiles") ? {revision:1,profiles:[{id:"old",provider:"antigravity",label:"Hidden archived profile",archived:true}]} : desktop;
        return route.fulfill({json});
      }
      const {action,planId} = req.postDataJSON();
      writes.push(action || pathname);
      const job = {id:"platform-"+writes.length,kind:"ai-client-maintenance",running:false};
      if (action==="check") clients[0].plan = {id:"checked",version:"1.2",summary:"test"};
      else if (action==="install") {
        assert.equal(planId,"checked");
        if (fail) job.error = "模拟安装失败";
        else {
          clients[0].installed = true;
          delete clients[0].plan;
        }
      } else {
        assert.equal(pathname,"/api/claude-desktop/install");
        job.kind = "claude-desktop-install";
        job.running = true;
      }
      state.status.job = job;
      return route.fulfill({json:job});
    });
  },
});
try {
  page.setDefaultTimeout(8000);
  const nav = page.locator(".sidebar-navigation");
  const groups = page.locator(".sidebar-clients .platform");
  const shortcuts = () => groups.locator(".platform-toggle").allTextContents();
  const button = (root,name) => root.getByRole("button",{name,exact:true});
  const row = name => page.getByRole("article",{name,exact:true});
  const open = () => button(nav,"平台管理").click();
  const confirm = name => button(page.getByRole("dialog"),name).click();
  const codex = row("Codex");
  await button(nav,"线路").waitFor();
  assert.deepEqual(await shortcuts(),["Claude"]);
  assert.equal(await nav.locator("button").evaluateAll(nodes=>nodes.find(n=>n.textContent==="线路").nextElementSibling.textContent),"平台管理");
  await button(page,"展开 Claude").click();
  assert.deepEqual(await groups.locator(".client-name").allTextContents(),["网页版","客户端","Claude Code"]);
  await button(page,"收起 Claude").click();
  const accounts = () => button(nav,"账号管理").click();
  const filters = page.locator(".provider-filters");
  const accountPage = page.getByRole("main",{name:"账号管理",exact:true});
  const checkPlatforms = async expected => {
    await filters.waitFor();
    assert.deepEqual(await filters.locator("button[aria-pressed]").allTextContents(),["全部",...expected]);
    assert.equal(await accountPage.locator(".claude-profiles").count(),expected.includes("Claude") ? 1 : 0);
    assert.equal(await accountPage.getByText("Hidden archived profile").count(),0);
    assert.equal(await accountPage.getByText("未安装").count(),0);
  };
  await accounts();
  await accountPage.getByText("尚未安装平台，请先在平台管理中下载客户端。",{exact:true}).waitFor();
  if (process.env.CAGE_TEST_CAPTURE) await page.screenshot({path:process.env.CAGE_TEST_CAPTURE+"/accounts-empty.png"});
  assert.equal(await accountPage.locator(".provider-client,.claude-profiles,.provider-filters").count(),0);
  await button(accountPage,"前往平台管理").click();
  await button(row("Grok Build"),"下载").waitFor();
  await button(row("Claude"),"下载").waitFor();
  assert.equal(await page.locator(".platform-manager article img").count(),4);
  assert.equal(await button(page.locator(".platform-manager"),"下载").count(),4);
  if (process.env.CAGE_TEST_CAPTURE) await page.screenshot({path:process.env.CAGE_TEST_CAPTURE+"/platform-management.png"});
  await button(row("Claude"),"从侧栏移除").click();
  assert.equal(await groups.count(),0);
  await page.reload();
  await button(nav,"平台管理").waitFor();
  assert.equal(await groups.count(),0);
  await open();
  await button(row("Claude"),"添加到侧栏").click();
  assert.deepEqual(await shortcuts(),["Claude"]);
  assert.deepEqual(writes,[]);
  clients[1].installed=true;
  clients[2].external=true;
  await button(page.locator(".platform-manager"),"刷新").click();
  await button(row("Grok Build"),"添加到侧栏").waitFor();
  assert.equal(await row("Antigravity").getByRole("button").count(),0);
  assert.deepEqual(await shortcuts(),["Claude"]);
  await button(codex,"下载").click();
  await button(codex,"下载并安装").click();
  await confirm("取消");
  assert.deepEqual(writes,["check"]);
  assert.deepEqual(await shortcuts(),["Claude"]);
  await button(codex,"下载并安装").click();
  await confirm("安装");
  await page.getByText(/模拟安装失败/).first().waitFor();
  assert.deepEqual(await shortcuts(),["Claude"]);
  fail=false;
  await button(codex,"下载并安装").click();
  await confirm("安装");
  await button(page,"展开 Codex").waitFor();
  await accounts();
  await checkPlatforms(["Codex","Grok Build"]);
  clients[1].pending=true;
  await button(filters,"刷新").click();
  await button(filters,"Grok Build").waitFor({state:"detached"});
  await checkPlatforms(["Codex"]);
  const privacy=page.getByRole("checkbox",{name:"隐藏邮箱"});
  await privacy.check();
  assert.equal(await privacy.isChecked(),true);
  await privacy.uncheck();
  if (process.env.CAGE_TEST_CAPTURE) {
    await page.mouse.move(800,400);
    await page.getByText("模拟安装失败",{exact:true}).waitFor({state:"hidden"});
    await page.screenshot({path:process.env.CAGE_TEST_CAPTURE+"/accounts-codex.png"});
  }
  assert.equal(await accountPage.getByText(/Claude/).count(),0);
  await open();
  await button(row("Grok Build"),"检查安装包").waitFor();
  clients[1].pending=false;
  await button(row("Claude"),"下载").click();
  await confirm("取消");
  assert.deepEqual(await shortcuts(),["Claude","Codex"]);
  await button(row("Claude"),"下载").click();
  await confirm("下载并安装");
  await page.waitForFunction(() => Object.keys(sessionStorage).some(k => k.endsWith(":job") && sessionStorage[k].includes("claude")));
  await button(nav,"工作台").click();
  await page.reload();
  await page.waitForFunction(() => Object.keys(sessionStorage).some(k => k.endsWith(":job") && sessionStorage[k].includes("claude")));
  await button(nav,"平台管理").waitFor();
  assert.deepEqual(await shortcuts(),["Claude","Codex"]);
  desktop.installed=true;
  state.status.job.running=false;
  await page.waitForFunction(() => !Object.keys(sessionStorage).some(k => k.endsWith(":job")));
  await button(page,"展开 Claude").click();
  await button(page,"打开 Claude Code").waitFor();
  await open();
  await button(row("Grok Build"),"添加到侧栏").click();
  assert.equal(await groups.count(),3);
  await button(row("Grok Build"),"从侧栏移除").click();
  if (process.env.CAGE_TEST_CAPTURE) await page.screenshot({path:process.env.CAGE_TEST_CAPTURE+"/platform-selected.png"});
  await page.setViewportSize({width:820,height:520});
  assert.equal(await page.locator(".management-content").evaluate(el => el.scrollWidth > el.clientWidth + 1),false);
  assert.deepEqual(writes,["check","install","install","/api/claude-desktop/install"]);
  await page.reload();
  await button(page,"展开 Codex").waitFor();
  assert.equal(await groups.count(),2);
  await accounts();
  await button(filters,"Claude").waitFor();
  await checkPlatforms(["Claude","Codex","Grok Build"]);
  await button(filters,"Codex").click();
  clients[0].installed=false;
  await button(filters,"刷新").click();
  await button(filters,"Codex").waitFor({state:"detached"});
  assert.equal(await button(filters,"全部").getAttribute("aria-pressed"),"true");
  await checkPlatforms(["Claude","Grok Build"]);
  await open();
  await button(page,"展开 Codex").waitFor({state:"detached"});
  state.status.vm_running=false;
  state.status.ready=false;
  await page.reload();
  await open();
  await page.getByText("请先启动 CCBox 环境",{exact:true}).waitFor();
  assert.equal(await page.locator(".platform-manager .primary").count(),0);
  assert.deepEqual(await shortcuts(),["Claude"]);
  state.status.environment_identity_directory="/new-environment";
  await page.reload();
  await button(nav,"平台管理").waitFor();
  assert.deepEqual(await shortcuts(),["Claude"]);
  await accounts();
  await button(accountPage,"前往平台管理").waitFor();
  assert.equal(await accountPage.locator(".provider-client,.claude-profiles,.provider-filters").count(),0);
  assert.deepEqual(errors,[]);
  console.log("Platform opt-in, install verification, cancellation, failure, persistence and isolation passed");
} finally { await browser.close(); }
