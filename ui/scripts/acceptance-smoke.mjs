// No real accounts, guest or system installer. Run against a built workbench.
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { assessment } from "../src/control-center.mjs";

const failures = [];
function expect(value, name) {
  console.log(value ? "PASS" : "FAIL", name);
  if (!value) failures.push(name);
}
const tray = [];
let release;
const hold = new Promise(resolve => { release = resolve; });
let waiting = false;
const session = await createWorkbench({
  waitForReady:false,
  nativeRequest:async body => {
    if (body.action === "trayStatus") tray.push(body.status);
    return null;
  },
  beforeNavigate:async (page, state) => {
    const now = new Date().toISOString();
    const checks = assessment({}).rows.map(({id}) => ({id, state:"passed",critical:true,evidence:"fixture",checked_at:now}));
    Object.assign(state.status,{vm_running:true,ready:true,safety:{
      gate:{mode:"open",until:new Date(Date.now()+300000).toISOString(),run_id:"run",report:{id:"good"}},
      report:{id:"good",created_at:now,run_id:"run",check_id:"one",checks},
    }});
    await page.route("**/api/browser/tabs", async route => {waiting = true; await hold; await route.fallback();});
  },
});
try {
  const {page,state,errors}=session;
  await page.locator(".cc-shield").waitFor();
  await page.exposeFunction("lastTray",()=>tray.at(-1));
  await page.waitForFunction(async()=>await window.lastTray()==="online");
  assert.ok(waiting);
  state.status.safety.gate.mode = "closed";
  const limit = Date.now() + 7500;
  while (tray.at(-1) !== "paused" && Date.now() < limit) await page.waitForTimeout(100);
  const paused = state.requests.filter(r=>r.path==="/status").length>1 && tray.at(-1)==="paused" && !await page.locator(".cc-shield").count();
  expect(paused, "pause reaches home and tray even when browser tabs hang");
  release();
  await page.getByRole("heading",{name:"外网已暂停",exact:true}).waitFor();
  state.status.job={id:"stop",running:true,kind:"stop",message:"正在停止"};
  await page.getByRole("heading",{name:"正在停止环境",exact:true}).waitFor();
  await page.waitForFunction(async()=>await window.lastTray()!=="paused");
  expect(tray.at(-1)==="stopping", "stop is not announced as start");
  assert.deepEqual(errors,[]);
} finally {release(); await session.browser.close();}

const requests = [];
const {page,browser,errors}=await createWorkbench({
  sidebarPlatforms:["claude"],
  clientContext:{mode:"local",connection_id:"local",client_platform:"linux",server_platform:"linux",connection:{state:"disconnected"}},
  nativeRequest:async r=>{
    if(r.action!=="appUpdate") return null;
    requests.push(r.operation);
    if(r.operation==="status") return {phase:"manual",currentVersion:"1.2.8"};
    return {phase:"manual",latestVersion:"1.2.9",verifiedLinux:true};
  },
  beforeNavigate:async page=>{
    await page.route("**/api/claude-accounts*",r=>r.fulfill({json:{
      accounts:[{id:"a",email:"example@example.test",label:"first",enabled:true,status:"ready"}],
      detected:{identity:"b",email:"detected@example.test",organization:"detected@example.test's Organization"},
    }}));
  },
});
try {
  await page.getByRole("button",{name:"明天提醒"}).click();
  await page.getByRole("button", { name: "账号管理",exact:true}).click();
  const section=page.locator(".claude-profiles");
  await section.locator(".claude-detected").waitFor();
  const privacy=section.getByRole("checkbox",{name:"隐藏邮箱"});
  const group=section.locator(".claude-handoff-group input");
  await group.fill("draft@example.test");
  await section.getByRole("button",{name:"修改 first 的备注"}).click();
  await section.getByRole("textbox",{name:"账号备注"}).fill("draft@example.test");
  await privacy.check();
  expect(await group.isEditable(), "a missing saved group stays editable in privacy mode");
  expect(!(await section.locator("input").evaluateAll(inputs=>inputs.some(input=>input.value.includes("@example.test")))),
    "hiding email conceals any unsaved addresses in form fields");
  expect(!/[\w.]+@example\.test/.test(await section.innerHTML()), "detected organization and titles respect email privacy");
  const search=section.getByRole("searchbox");
  await search.fill("no-match");
  expect((await section.locator(".claude-list-heading h4").innerText()).includes("0") &&
    await section.getByText("没有匹配的账号").count()===1, "no results label and filtered count");
  const clear=section.getByRole("button",{name:"清除搜索"});
  expect(await clear.count()===1, "clear search is available");
  if(await clear.count()){
    await clear.click();
    assert.equal(await search.inputValue(),"");
    assert.equal(await section.locator("article").count(),2);
  }
  await page.evaluate(()=>window.dispatchEvent(new CustomEvent("ccbox-tray",{detail:"update"})));
  const about=page.getByRole("region",{name:"关于 CCBox"});
  const install=about.getByRole("button",{name:"验签并打开系统安装器"});
  await install.waitFor();
  await about.getByRole("checkbox",{name:"自动检查新版本"}).uncheck();
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  expect(requests.filter(op=>op==="status").length===1 && await install.count()===1,
    "Linux retains version and verified installer after disabling automatic checks");
  assert.ok(!requests.includes("install"));
  assert.deepEqual(errors,[]);
} finally {await browser.close();}
assert.deepEqual(failures,[]);
