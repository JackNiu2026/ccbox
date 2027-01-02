// Disposable headless browsers visit a single loopback test origin. No real accounts.
import assert from "node:assert/strict";
import {createPrivacyController} from "./browser-privacy-fixture.mjs";

const {api, cdp, waitFor, origin, evaluate, close} = await createPrivacyController();
try {
  const url = origin + "/fixture";
  const read = id => evaluate(id, '[document.cookie, localStorage.getItem("user")]');
  const open = async (platform,browserProfile) => {
    const result = await api(browserProfile ? "/platform-account-new" : platform ? "/platform-new" : "/new",{platform,browserProfile,url});
    assert.equal(result.browserProfile,browserProfile);
    assert.equal(result.platform,platform);
    await waitFor(async()=> (await api("/tabs")).tabs.some(t=>t.id===result.id && t.platform===platform && t.browserProfile===browserProfile && t.url===url),"profile ownership");
    await waitFor(async()=> (await evaluate(result.id,"document.title"))==="Privacy fixture","fixture ready");
    return result.id;
  };
  const users = new Map();
  for (const platform of [undefined,"claude","codex","antigravity","grok"]) {
    const id = await open(platform);
    const label = platform || "shared";
    assert.deepEqual(await read(id),["",null]);
    await evaluate(id,`document.cookie="user=${label}; Path=/; Max-Age=3600"; localStorage.setItem("user","${label}")`);
    users.set(label,id);
  }
  for (const [label,id] of users) {
    await api("/activate",{id});
    assert.deepEqual(await read(id),["user="+label,label]);
  }
  const opener = users.get("grok");
  await api("/activate",{id:opener});
  await cdp(opener,"Runtime.evaluate",{expression:'void window.open("/fixture?sign-in")',userGesture:true});
  const popup = await waitFor(async()=> (await api("/tabs")).tabs.find(t=>t.url===url+"?sign-in"),"popup");
  assert.equal(popup.platform,"grok");
  assert.deepEqual(await read(popup.id),["user=grok","grok"]);
  await api("/close",{id:popup.id});
  await waitFor(async()=> (await api("/tabs")).active===opener,"return to popup owner");
  const extra = await open("codex");
  assert.deepEqual(await read(extra),["user=codex","codex"]);
  await api("/close",{id:extra});
  await api("/close",{id:users.get("codex")});
  const reopened = await open("codex");
  assert.deepEqual(await read(reopened),["user=codex","codex"]);
  await api("/cookies",{id:reopened,url,mode:"clear",scope:"all"});
  assert.deepEqual(await read(reopened),["","codex"]);
  for (const [label,id] of users) if (label!=="codex") assert.deepEqual(await read(id),["user="+label,label]);
  const a="a".repeat(24), b="b".repeat(24);
  const first=await open("codex",a);
  assert.deepEqual(await read(first),["",null]);
  await evaluate(first, 'document.cookie="user=one; Path=/; Max-Age=3600";localStorage.setItem("user","one")');
  const second=await open("codex",b);
  assert.deepEqual(await read(second),["",null]);
  await evaluate(second, 'document.cookie="user=two; Path=/; Max-Age=3600";localStorage.setItem("user","two")');
  await cdp(second,"Runtime.evaluate",{expression:'void window.open("/fixture?account-sign-in")',userGesture:true});
  const login=await waitFor(async()=> (await api("/tabs")).tabs.find(t=>t.url===url+"?account-sign-in"),"account popup");
  assert.equal(login.browserProfile,b);
  assert.deepEqual(await read(login.id),["user=two","two"]);
  await api("/close",{id:login.id});
  await api("/close",{id:first});
  const again=await open("codex",a);
  assert.deepEqual(await read(again),["user=one","one"]);
  await api("/activate",{id:second});
  assert.deepEqual(await read(second),["user=two","two"]);
  assert.deepEqual(await read(reopened),["","codex"]);
  await api("/close",{id:again});
  const user=await waitFor(async()=>{
    const {users}=await api("/platform-users",{mode:"list"});
    return users.find(item=>item.browserProfile===a && !item.running && item.ticket);
  },"account browser exit");
  await api("/platform-users",{mode:"forget",platform:"codex",browserProfile:a,ticket:user.ticket});
  assert.deepEqual(await read(await open("codex",a)),["",null]);
  assert.deepEqual(await read(second),["user=two","two"]);
  assert.deepEqual(await read(reopened),["","codex"]);
  console.log("PASS deleting one closed user preserves siblings and unassigned storage");
  console.log("PASS same-platform account isolation, switching, popup and restart");
  console.log("PASS four platform profiles and shared browser, same-origin cookie and local storage isolation, restart and clearing only one profile");
} finally { await close(); }
