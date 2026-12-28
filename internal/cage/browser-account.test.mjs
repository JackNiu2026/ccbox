import assert from "node:assert/strict";
import test from "node:test";
import { mkdtemp, rm } from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { LoginBrowser } from "./browser-login.mjs";
import { AccountWindows } from "./browser-account.mjs";

const flow = "a".repeat(32), next = "b".repeat(32), profile = "a".repeat(24);
const url = "https://claude.ai/oauth/authorize?state=private";

async function fixture(t) {
  const directory = await mkdtemp(join(tmpdir(), "login-"));
  t.after(() => rm(directory, {recursive:true, force:true}));
  const runs = [];
  const windows = new AccountWindows({ directory, binary:"unused", spawn: (_, args) => {
    let finish;
    const events = [];
    const closed = new Promise(resolve => {finish=resolve;});
    const pipe = {
      closed, close:async () => {events.push("closed");finish();},
      send:async (method, input) => {
        events.push(method);
        if (method === "Target.getTargets") return {targetInfos:[{targetId:"page",url:"about:blank",type:"page"}]};
        if (method === "Target.attachToTarget") return {sessionId:"session"};
        if (method === "Page.navigate") assert.equal(input.url,url);
        return {};
      },
    };
    runs.push({args,events,pipe});
    return pipe;
  }});
  t.after(() => windows.shutdown());
  return {windows,runs};
}

test("profile requires a controller reservation, with no fallback after finish", async t => {
  const {windows,runs}=await fixture(t);
  await assert.rejects(windows.open(flow,"tab",url));
  assert.throws(() => windows.reserve(flow,"../invalid"));
  windows.reserve(flow,profile);
  assert.throws(() => windows.reserve(next,profile));
  await windows.open(flow,"tab",url);
  assert.equal(runs.length,1);
  assert(!JSON.stringify(runs[0].args).includes("private"));
  assert(runs[0].args.includes("--remote-debugging-pipe"));
  await windows.finish(flow);
  await assert.rejects(windows.open(flow,"new",url));
  assert.equal(runs[0].events.filter(x=>x==="closed").length,1);
});

test("relogin keeps its profile, closing another terminal does not close it", async t => {
  const {windows,runs}=await fixture(t);
  const data=i=>runs[i].args.find(x=>x.startsWith("--user-data-dir="));
  windows.reserve(flow,profile);
  await windows.open(flow,"A",url);
  windows.reserve(next,"b".repeat(24));
  await windows.open(next,"B",url);
  assert.notEqual(data(0),data(1));
  await windows.finish(flow);
  assert(!runs[1].events.includes("closed"));
  await windows.activate("B");
  assert(runs[1].events.includes("Page.bringToFront"));
  windows.reserve("c".repeat(32),profile);
  await windows.open("c".repeat(32),"C",url);
  assert.equal(data(0),data(2));
  await windows.closeTab("C");
  assert.equal(runs[2].events.at(-1),"closed");
});

test("invalid requests never start a saved browser",async t=>{
  const {windows,runs}=await fixture(t);
  windows.reserve(flow,profile);
  for (const bad of ["http://claude.ai/oauth/authorize","https://example.org/","https://claude.ai:8080/oauth/authorize","https://claude.ai/"]) {
    await assert.rejects(windows.open(flow,"tab",bad));
  }
  assert.deepEqual(runs,[]);
});
test("concurrent helper and terminal login coalesce before target creation", async t => {
  const {windows, runs} = await fixture(t);
  const gate = Promise.withResolvers();
  let contexts = 0;
  const browser = new LoginBrowser(async method => {
    if (method === "Target.createBrowserContext") {
      const key = String(++contexts);
      await gate.promise;
      return {browserContextId:key};
    }
    if (method === "Target.createTarget") return {targetId:"tab"};
  }, {accounts:windows});
  windows.reserve(flow,profile);
  const open = (address=url) => browser.open(flow,address,async () => "session");
  const first = open();
  const second = open();
  const changed = open(url+"2");
  gate.resolve();
  const outcomes = await Promise.allSettled([first,second,changed]);
  assert.equal(contexts,1);
  assert.deepEqual(outcomes.map(o=>o.status),["fulfilled","fulfilled","rejected"]);
  assert.equal(runs.length,1);
  assert.equal(windows.forTab("tab").flow,flow);
  await browser.finish(flow);
});

test("close waits for the retiring profile before allowing another reservation", async t => {
  const {windows,runs} = await fixture(t);
  windows.reserve(flow,profile);
  await windows.open(flow,"A",url);
  const gate = Promise.withResolvers();
  const close = runs[0].pipe.close;
  runs[0].pipe.close = async () => {await gate.promise; await close();};
  const retiring = windows.finish(flow);
  try { assert.throws(()=>windows.reserve(next,profile)); }
  finally { gate.resolve(); await retiring; }
  windows.reserve(next,profile);
  await windows.finish(next);
});

test("the saved sign-in never publishes a URL or reuses another challenge", async t => {
  const {windows,runs} = await fixture(t);
  const disposed = [];
  const browser = new LoginBrowser(async (method, params) => {
    if (method === "Target.createBrowserContext") return {browserContextId:"context"};
    if (method === "Target.createTarget") return {targetId:"tab"};
    if (method === "Target.disposeBrowserContext") disposed.push(params.browserContextId);
  }, {accounts:windows});
  windows.reserve(flow,profile,7);
  const activate = async tab => {
    assert(!JSON.stringify(tab).includes("private"));
    return "session";
  };
  assert.deepEqual(await browser.open(flow,url,activate),{id:"tab"});
  assert.deepEqual(await browser.open(flow,url,activate),{id:"tab"});
  assert(!JSON.stringify({...windows.forTab("tab"),timer:undefined}).includes("private"));
  assert.equal(runs.length,1);
  await assert.rejects(browser.open(flow,url+"2",activate));
  await browser.finish(flow);
  assert.deepEqual(disposed,["context"]);
  assert.equal(windows.flows.size,0);
  await assert.rejects(browser.open(flow,url,activate));
});
