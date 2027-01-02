import test from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, rm, symlink, writeFile, readFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { PlatformBrowsers } from "./browser-platform.mjs";

test("user inventory only permits confirms of closed profiles and invalidates stale entries",async t=>{
  const {browser,runs}=await fixture(t);
  const a="a".repeat(24),b="b".repeat(24);
  await browser.open("codex",a);
  await browser.open("codex",b);
  await writeFile(join(runs[1].data,"retained"),"ok");
  const active = await browser.inventory();
  assert.equal(active.length,2);
  assert.ok(active.every(item=>item.running && !item.ticket));
  await assert.rejects(browser.forget("codex",a,""));
  await runs[0].close();
  const old=(await browser.inventory()).find(u=>u.browserProfile===a);
  assert.ok(old.ticket);
  await browser.open("codex",a);
  await runs[2].close();
  await assert.rejects(browser.forget("codex",a,old.ticket));
  const closed=(await browser.inventory()).find(u=>u.browserProfile===a);
  await assert.rejects(browser.forget("codex","../",closed.ticket));
  await browser.forget("codex",a,closed.ticket);
  await assert.rejects(browser.forget("codex",a,closed.ticket));
  assert.deepEqual((await browser.inventory()).map(u=>u.browserProfile),[b]);
  assert.equal(await readFile(join(runs[1].data,"retained"),"utf8"),"ok");
});

async function fixture(t) {
  const directory = await mkdtemp(join(tmpdir(),"platform-browser-"));
  t.after(() => rm(directory,{recursive:true,force:true}));
  const runs = [], events = [];
  const browser = new PlatformBrowsers({directory, downloadPath:directory, event:e=>events.push(e), launch:data=>{
    let end;
    const id = "page-" + runs.length, calls = [];
    const pipe = {data, calls, id, closed:new Promise(resolve=>{end=resolve;}),
      async close(){end();await this.closed;},
      async send(method, params, session) {
        calls.push({method,params,session});
        if (method==="Target.setDiscoverTargets") this.onEvent({method:"Target.targetCreated",params:{targetInfo:{type:"page",targetId:id,url:"about:blank"}}});
        if (method==="Target.getTargets") return {targetInfos:[{type:"page",targetId:id,url:"about:blank"}]};
        if (method==="Target.createTarget") return {targetId:id+"-next"};
        if (method==="Target.attachToTarget") return {sessionId:"same-session"};
        if (method==="Browser.getWindowForTarget") return {windowId:1,bounds:{}};
        return {};
      }};
    runs.push(pipe);
    return pipe;
  }});
  t.after(()=>browser.shutdown());
  return {directory,runs,events,browser};
}

test("four distinct persistent data directories, same user reuses one Chromium process",async t=>{
  const {browser,runs,events}=await fixture(t);
  for (const platform of ["claude","codex","antigravity","grok"]) {
    const id=await browser.open(platform);
    assert.equal(events.at(-1).params.targetInfo.platform,platform);
    assert.equal(runs.at(-1).id,id);
  }
  assert.equal(new Set(runs.map(p=>p.data)).size,4);
  assert.equal(await browser.open("codex"),"page-1-next");
  assert.equal(runs.length,4);
  await writeFile(join(runs[0].data,"marker"),"retained");
  await runs[0].close();
  assert.equal(events.at(-1).method,"Target.targetDestroyed");
  await browser.open("claude");
  assert.equal(await readFile(join(runs.at(-1).data,"marker"),"utf8"),"retained");
});

test("identical CDP window and session numbers never route across browser users",async t=>{
  const {browser,runs,events}=await fixture(t);
  const cdp = browser.route(()=>{throw new Error("unexpected shared browser command");});
  for (const name of ["claude","grok"]) await browser.open(name);
  const sessions=[], windows=[];
  for (const {id} of runs) {
    sessions.push((await cdp("Target.attachToTarget",{targetId:id})).sessionId);
    windows.push((await cdp("Browser.getWindowForTarget",{targetId:id})).windowId);
  }
  assert.notEqual(sessions[0],sessions[1]);
  assert.notEqual(windows[0],windows[1]);
  await cdp("Page.reload",{},sessions[0]);
  await cdp("Browser.setWindowBounds",{windowId:windows[1]});
  assert.equal(runs[0].calls.at(-1).session,"same-session");
  assert.equal(runs[1].calls.at(-1).params.windowId,1);
  runs[0].onEvent({method:"Target.targetCreated",params:{targetInfo:{type:"page",targetId:"oauth",url:"https://accounts.google.com/"}}});
  assert.equal(events.at(-1).params.targetInfo.platform,"claude");
  await cdp("Target.activateTarget",{targetId:"oauth"});
  assert.equal(runs[0].calls.at(-1).method,"Target.activateTarget");
  await browser.cookies("oauth",cdp)("Storage.clearCookies",{});
  assert.equal(runs[0].calls.at(-1).method,"Storage.clearCookies");
  await runs[0].close();
  await browser.open("claude");
  await assert.rejects(cdp("Page.reload",{},sessions[0]),/closed/);
});

test("invalid profile names and redirected directories fail before launch",async t=>{
  const {directory,browser,runs}=await fixture(t);
  for(const name of ["","constructor","../profile","private",null,["claude"]]) await assert.rejects(browser.open(name));
  await symlink(directory,join(directory,"grok"),process.platform==="win32"?"junction":"dir");
  await assert.rejects(browser.open("grok"));
  assert.equal(runs.length,0);
});

test("separate profiles on the same platform preserve their data and popup ownership", async t => {
  const {browser,runs,events}=await fixture(t);
  const a="a".repeat(24), b="b".repeat(24);
  for (const invalid of ["../other", "abc", null, [a], "A".repeat(24)])
    await assert.rejects(browser.open("codex",invalid));
  await browser.open("codex");
  const first=await browser.open("codex",a);
  const second=await browser.open("codex",b);
  await browser.open("grok",a);
  assert.notEqual(first,second);
  assert.equal(new Set(runs.map(item=>item.data)).size,4);
  assert.equal(await browser.open("codex",a),first+"-next");
  assert.equal(runs.length,4);
  runs[2].onEvent({method:"Target.targetCreated",params:{targetInfo:{type:"page",targetId:"signin",url:"about:blank"}}});
  assert.equal(events.at(-1).params.targetInfo.browserProfile,b);
  await runs[1].close();
  await browser.open("codex",a);
  assert.equal(runs.at(-1).data,runs[1].data);
});
