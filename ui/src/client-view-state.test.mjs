import assert from "node:assert/strict";
import test from "node:test";
import { browserChoice, platformForURL, browserUserTabs, accountPlatforms, visiblePlatforms, platformStorageKey, webPlatform, platformLinks, clientRows, clientScope, openRequest, displayPaths, jobResult, startLogin } from "./client-view-state.mjs";

test("account filters require installed apps, independently of sidebar pins and saved profiles", () => {
  const codex = {provider:"codex",installed:true};
  const ai = {enabled:true,filter:"grok",rows:[codex,
    {provider:"grok",installed:false,profiles:[{id:"old"}]},
    {provider:"antigravity",installed:true,pending:true}]};
  const library = {available:true,selected:["claude","grok"],desktop:{installed:false}};
  assert.deepEqual(accountPlatforms(ai,library),{rows:[codex],claude:false,filter:"all"});
  assert.deepEqual(accountPlatforms({...ai,filter:"codex"},library).filter,"codex");
  for (const state of [{unavailable:true},{external:true},{pending:true},{installed:false}])
    assert.deepEqual(accountPlatforms({...ai,rows:[{...codex,...state}]},library).rows,[]);
  assert.deepEqual(accountPlatforms({...ai,disabled:true},library).rows,[]);
  assert.equal(accountPlatforms(ai,{...library,desktop:null}).claude,false);
  assert.equal(accountPlatforms(ai,{...library,selected:[],desktop:{installed:true}}).claude,true);
  assert.equal(accountPlatforms(ai,{...library,selected:[],available:false}).claude,false);
});

test("only an explicitly linked running desktop instance follows its registered user", async()=>{
  const {desktopBrowserAccount,canUsePlatformBrowser} = await import("./client-view-state.mjs");
  const profiles=[{id:"a"},{id:"b"}], bindings={default:"a","2":"b"};
  assert.equal(desktopBrowserAccount(bindings,profiles,"2",{running:true,slot:"2"}),"b");
  assert.equal(desktopBrowserAccount(bindings,profiles,"",{running:true,slot:""}),"a");
  assert.equal(desktopBrowserAccount(bindings,profiles,"2",{running:true,slot:""}),undefined);
  assert.equal(desktopBrowserAccount(bindings,profiles,"2",{running:false,slot:"2"}),undefined);
  assert.equal(desktopBrowserAccount(bindings,[profiles[0]],"2",{running:true,slot:"2"}),undefined);
  assert.equal(canUsePlatformBrowser("macos"),false);
  assert.equal(canUsePlatformBrowser("windows-remote"),false);
  assert.equal(canUsePlatformBrowser("debian-13"),true);
});

test("platform preferences follow the environment identity, not a shared project or disk mount", () => {
  const status = {environment_identity_directory:"a",environment_directory:"disk-a"};
  const key = platformStorageKey(status, "debian-13");
  assert.equal(platformStorageKey({...status,environment_directory:"disk-b",workspace:"other"}, "debian-13"),key);
  assert.notEqual(platformStorageKey({...status,environment_identity_directory:"b"}, "debian-13"),key);
  assert.notEqual(platformStorageKey(status,"windows-11"),key);
  assert.notEqual(platformStorageKey({environment_directory:"a"}),platformStorageKey({environment_directory:"b"}));
});

test("Claude is the only default shortcut and can be explicitly hidden without an installation", () => {
  const selected = ["grok","claude","codex","unknown"];
  const rows = [{provider:"codex",installed:true},{provider:"grok",installed:false}];
  assert.deepEqual(visiblePlatforms([],[]),["claude"]);
  assert.deepEqual(visiblePlatforms([],rows),["claude"]);
  assert.deepEqual(visiblePlatforms([],rows,true),[]);
  assert.deepEqual(visiblePlatforms(["codex"],rows),["claude","codex"]);
  assert.deepEqual(visiblePlatforms(selected,rows,true),["codex"]);
  assert.deepEqual(visiblePlatforms(selected,[]),["claude","codex","grok"]);
  assert.deepEqual(visiblePlatforms(selected,[{provider:"codex",pending:true},{provider:"grok",external:true}]),["claude"]);
});

test("platform shortcuts follow browser ownership through OAuth without adopting ordinary tabs", () => {
  assert.deepEqual(platformLinks.map(link => link.id), ["antigravity","claude","codex","grok"]);
  const ordinary = {kind:"web",url:"https://claude.ai/"};
  const tabs = [ordinary, ...platformLinks.map(({id})=>({kind:"web",platform:id,url:"https://accounts.google.com/"}))];
  assert.equal(webPlatform(ordinary), undefined);
  assert.deepEqual(browserUserTabs(tabs,ordinary),[ordinary]);
  for (const {id, url} of platformLinks) {
    const tab = tabs.find(t => t.platform === id);
    assert.equal(platformForURL(url + "?source=app"), id);
    assert.equal(webPlatform(tab), id);
    assert.deepEqual(browserUserTabs(tabs,tab), [tab]);
    for (const change of [{incognito:true},{login:true},{kind:"editor"},{platform:"../../unknown"}])
      assert.equal(webPlatform({...tab,...change}), undefined);
  }
  for (const url of ["https://chatgpt.com/codex2","https://grok.com.example.org","https://antigravity.google.com/", "invalid"])
    assert.equal(platformForURL(url), undefined);
  assert.equal(platformForURL("https://chatgpt.com/codex/tasks/abc"), "codex");
});

test("canceled and stalled jobs do not focus a client",()=>{
  const pending = {id:"request",accepted:20};
  assert.equal(jobResult(pending,{id:"request",canceled:true},100),"canceled");
  assert.equal(jobResult(pending,{id:"request",running:true},32*60000),"timeout");
});

test("consumed login is released before the five minute deadline", async () => {
  const ended = Promise.withResolvers();
  const login = startLogin(async (path,body) => {
    if (body?.action === "begin-login") return {ok:true,expiresIn:300};
    if (body?.action === "cancel-login") return {};
    assert.match(path,/login-status\?requestId=/);
    return {active:false};
  },"sessionA",ended.resolve);
  try {
    await login.ready;
    assert.equal(await ended.promise,"ended");
  } finally { await login.cancel(); }
});

const profiles = [
  { id: "a", provider: "codex", label: "Work" },
  { id: "b", provider: "codex", label: "Personal" },
  { id: "c", provider: "antigravity", label: "Work" },
  { id: "d", provider: "antigravity", label: "Old", archived: true },
];
const index = { profiles, defaultByProvider: {codex:"b", antigravity:"d"} };
const clients = [
  {provider:"codex", installed:true, session:{id:"abc",profileId:"a"}},
  {provider:"antigravity", installed:true},
  {provider:"other", installed:true},
];

test("only native local Debian with an active connection can query the new providers", () => {
  const context = {mode:"local", connection_id:"abc"};
  assert.equal(clientScope(context, "debian-13", true), "abc");
  for (const mode of ["none", "remote"]) assert.equal(clientScope({...context,mode}, "debian-13", true), "");
  assert.equal(clientScope(context, "windows-11", true), "");
  assert.equal(clientScope(context, "debian-13", false), "");
});

test("disconnect while starting invalidates only the accepted session callback, once", async () => {
  const calls = [];
  let begin;
  const login = startLogin((path, body) => {
    calls.push([path,body.action]);
    return new Promise(resolve => {
      if (body.action === "begin-login") begin = resolve;
      else resolve({ok:true,expiresIn:0});
    });
  }, "sessionA", () => assert.fail("cancelled timer"));
  const cancelled = login.cancel();
  assert.equal(login.cancel(),cancelled);
  assert.equal(calls.length,1);
  begin({ok:true,expiresIn:300});
  await cancelled;
  assert.deepEqual(calls, [
    ["/ai-sessions/sessionA/actions","begin-login"],
    ["/ai-sessions/sessionA/actions","cancel-login"],
  ]);
});

test("a lost login reply cancels only the matching generation", async () => {
  const calls = [];
  const login = startLogin(async (_, body) => {
    calls.push(body);
    if (body.action === "begin-login") throw new Error("lost reply");
  }, "sessionA", () => assert.fail());
  await assert.rejects(login.ready, /lost reply/);
  assert.equal(calls[1].action, "cancel-login");
  assert.equal(calls[1].requestId, calls[0].requestId);
});

test("live sessions precede defaults and provider aliases never merge", () => {
  const rows = clientRows({supported:true,clients}, index);
  assert.equal(rows.length,2);
  assert.equal(rows[0].target.id,"a");
  assert.equal(rows[1].target.id,"c");
  assert.equal(rows[1].profiles.length,2);
  assert.equal(clientRows({supported:false,clients},index).length,0);
  assert.equal(clientRows({supported:true,clients:[{provider:"codex"}]},index)[0].target.id,"b");
  assert.equal(clientRows({supported:true,clients:[{provider:"codex"}]},{profiles,lastByProvider:{codex:"b"}})[0].target.id,"b");
  assert.equal(clientRows({supported:true,clients},null)[0].target,undefined);
  const mismatch = {...clients[0], session:{id:"x",profileId:"c"}};
  assert.equal(clientRows({supported:true,clients:[mismatch]},index)[0].target,undefined);
});

test("open is idempotent, switches compare live session and require confirmation", () => {
  const [row] = clientRows({supported:true,clients}, index);
  assert.equal(openRequest(row, "a", false),null);
  assert.equal(openRequest(row, "b", false),null);
  assert.deepEqual(openRequest(row, "b", true), {profileId:"b", confirmSwitch:true, expectedSessionId:"abc"});
  assert.equal(openRequest(row, "c", true),null);
  assert.deepEqual(openRequest({...row,session:null}, "b", false), {profileId:"b"});
});

test("display paths bind credentials, input and resize to a single live session", () => {
  assert.deepEqual(displayPaths(false),{prefix:"",input:"/input"});
  assert.deepEqual(displayPaths(true),{prefix:"/claude-desktop",input:"/input"});
  for (const slot of ["2","3","4"]) {
    const prefix = "/claude-desktop/instances/"+slot;
    assert.deepEqual(displayPaths(true,slot),{prefix,input:prefix+"/input"});
  }
  for (const id of ["ai-one","ai_two"]) {
    const prefix = "/ai-sessions/"+id;
    assert.deepEqual(displayPaths(true,"",id),{prefix,input:prefix+"/input"});
  }
  for (const id of ["../foo","", "a?b","a/b"]) assert.throws(()=>displayPaths(true,"",id));
});

test("only the accepted job may trigger focus, unrelated work cannot strand the UI", () => {
  const pending = {id:"ours",previous:"old",accepted:1000};
  assert.equal(jobResult(pending,{id:"old"},2000),"waiting");
  assert.equal(jobResult(pending,{id:"ours",running:true},60000),"waiting");
  assert.equal(jobResult(pending,{id:"ours"},2000),"complete");
  assert.equal(jobResult(pending,{id:"ours",error:"bad"},2000),"failed");
  assert.equal(jobResult(pending,{id:"other"},2000),"lost");
  assert.equal(jobResult(pending,{id:"old"},20000),"lost");
});

test("account web tabs and OAuth windows stay in their own tab group",()=>{
  const a={kind:"web",platform:"codex",browserProfile:"a"};
  const b={...a,browserProfile:"b"};
  const tabs=[a,b,{...b,url:"https://accounts.google.com/"},{...b,platform:"grok"},{kind:"web",platform:"codex"}];
  assert.deepEqual(browserUserTabs(tabs,b),tabs.slice(1,3));
  assert.deepEqual(browserUserTabs(tabs,a),[a]);
});

test("web selection follows confirmed sessions, ignores stale or archived profiles and survives renames",()=>{
  const profiles=[{id:"a",label:"Shared"},{id:"b",label:"Shared"}];
  const row={profiles,defaultId:"b",session:{id:"s1",profileId:"a"}};
  assert.equal(browserChoice(row).id,"a");
  const saved={id:"b",session:"s1",live:"a",defaultId:"b"};
  assert.equal(browserChoice(row,saved).id,"b");
  assert.equal(browserChoice({...row,session:{id:"s2",profileId:"a"}},saved).id,"a");
  assert.equal(browserChoice({...row,session:null},saved).id,"b");
  assert.equal(browserChoice({...row,session:null,defaultId:"a"},saved).id,"a");
  assert.equal(browserChoice({...row,session:{id:"s3",profileId:"missing"}},saved),null);
  assert.equal(browserChoice({...row,profiles:[profiles[0],{...profiles[1],archived:true}]},saved).id,"a");
  assert.equal(browserChoice({profiles:[]}).id,"");
  assert.equal(browserChoice({profiles:[{id:"x",archived:true}]}),null);
  assert.equal(browserChoice({profiles:[]},{id:"previous"}),null);
  assert.equal(browserChoice({profiles:[{id:"x",status:"duplicate"}]}),null);
  assert.equal(browserChoice(null),null);
});
