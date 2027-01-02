// Disposable headless browsers visit a single loopback test origin. No real accounts.
import assert from "node:assert/strict";
import {createPrivacyController} from "./browser-privacy-fixture.mjs";

const {api, cdp, waitFor, origin, evaluate, close} = await createPrivacyController();
try {
  const url = origin + "/fixture";
  const read = id => evaluate(id, '[document.cookie, localStorage.getItem("user")]');
  const open = async platform => {
    const result = await api(platform ? "/platform-new" : "/new",{platform,url});
    assert.equal(result.platform,platform);
    await waitFor(async()=> (await api("/tabs")).tabs.some(t=>t.id===result.id && t.platform===platform && t.url===url),"profile ownership");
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
  console.log("PASS four platform profiles and shared browser, same-origin cookie and local storage isolation, restart and clearing only one profile");
} finally { await close(); }
