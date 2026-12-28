// Isolated Chromium. No request goes to an OAuth service. The only test
// data is a marker on a reserved example domain in a new temporary profile.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, mkdir, rm } from "node:fs/promises";
import { resolve, join } from "node:path";
import { fileURLToPath } from "node:url";
import { AccountWindows } from "./browser-account.mjs";
import { BrowserPipe } from "./browser-phone.mjs";

const binary = process.env.CCBOX_TEST_ACCOUNT_CHROMIUM;
test("isolated Chromium remembers only the selected profile across close and reopen", {
  skip: !binary, timeout: 60000,
}, async t => {
  const root = resolve(fileURLToPath(new URL("../../tmp/q", import.meta.url)));
  await mkdir(root, {recursive:true});
  const directory = await mkdtemp(join(root, "browser-profile-"));
  const windows = new AccountWindows({directory, binary, spawn(exe, args) {
    assert(!args.some(value => value.includes("authorize")));
    const pipe = new BrowserPipe(exe, [
      "--headless=new", "--disable-component-update", "--host-resolver-rules=MAP * ~NOTFOUND", ...args,
    ]);
    const send = pipe.send.bind(pipe);
    pipe.send = (method, params, session) => {
      if (method === "Page.navigate") {
        assert.equal(params.url, "https://claude.ai/oauth/authorize?state=test");
        params = {url:"about:blank"};
      }
      return send(method, params, session);
    };
    return pipe;
  }});
  t.after(async () => {
    await windows.shutdown();
    await rm(directory, {recursive:true,force:true,maxRetries:3});
  });
  const url = "https://ccbox.example.test/";
  async function check(key, prior) {
    const flow = key.repeat(32);
    windows.reserve(flow, key.repeat(24), 1);
    await windows.open(flow, key, "https://claude.ai/oauth/authorize?state=test");
    const {pipe, session} = windows.forTab(key);
    const {cookies} = await pipe.send("Network.getCookies", {urls:[url]}, session);
    assert.deepEqual(cookies.filter(c=>c.name==="fixture").map(c=>c.value), prior);
    if (!prior.length) {
      const {success} = await pipe.send("Network.setCookie", {
        url, name:"fixture", value:key, expires: Math.floor(Date.now()/1000)+3600,
      }, session);
      assert.equal(success,true);
    }
    await windows.finish(flow);
    assert.equal(windows.flows.size,0);
  }
  await check("a", []);
  await check("b", []);
  await check("a", ["a"]);
  await check("b", ["b"]);
});
