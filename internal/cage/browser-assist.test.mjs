import assert from "node:assert/strict";
import test from "node:test";
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";

test("the browser module is packaged alongside the guest agent", () => {
  assert.ok(existsSync(new URL("browser-assist.mjs", import.meta.url)), "missing browser collaboration");
  const read = file => readFileSync(new URL(file, import.meta.url), "utf8");
  assert.match(read("guest.go"), /\/usr\/local\/lib\/browser-assist\.mjs/);
  assert.match(read("browser-agent.mjs"), /import\("\.\/browser-assist\.mjs"\)/);
  assert.match(read("../../scripts/guest-os/build-windows-workbench-payload.ps1"), /'assist'/);
  assert.match(read("../../scripts/guest-os/guest-clipboard-windows/BrowserRpc.cs"), /"assist"/);
});

test("only an authorized ordinary current document can be operated", async () => {
  const {checkTarget} = await import("./browser-assist.mjs");
  const current = {id:"one", url:"https://example.org/page", document:"doc", kind:"web"};
  assert.doesNotThrow(()=>checkTarget(current,current));
  for (const change of [{id:"two"},{document:"new"},{incognito:true},{login:true},{kind:"editor"},{blocked:true},{url:"https://example.org/next"}])
    assert.throws(()=>checkTarget({...current,...change},current));
  for (const url of ["chrome://settings","file:///tmp/test","http://127.0.0.1:18080/","https://user:pass@test.org/","https://claude.ai/login","http://169.254.169.254/"]) {
    const tab={...current,url};
    assert.throws(()=>checkTarget(tab,tab));
  }
});

test("real Chromium with a private test page and no network", {skip:!process.env.CAGE_PLAYWRIGHT_MODULE},async t=>{
  const {assist}=await import("./browser-assist.mjs");
  const {chromium}=createRequire(import.meta.url)(process.env.CAGE_PLAYWRIGHT_MODULE);
  const browser=await chromium.launch({executablePath:process.env.CAGE_TEST_BROWSER_PATH});
  t.after(()=>browser.close());
  const page=await browser.newPage();
  await page.route("**/*",r=>r.fulfill({contentType:"text/html",body:'<h1>Demo</h1><input aria-label="Name"><input type=password value=secret><button onclick="document.title=1">Run</button><input type=file><select><option>yes</option><option>no</option></select>'}));
  await page.goto("https://example.org/demo");
  const session=await page.context().newCDPSession(page);
  const tab={id:"t",url:page.url(),document:"d",kind:"web"};
  const run=(op,args={})=>assist((method,params)=>session.send(method,params),()=>tab,{...tab,op,...args});
  await assert.rejects(run("snapshot"));
  await page.locator("[type=password]").evaluate(e=>e.remove());
  const snap=await run("snapshot");
  assert.match(snap.text,/Demo/);
  assert.doesNotMatch(snap.text,/secret/);
  const rows=JSON.parse(snap.text).elements;
  const ref=label=>rows.find(e=>e.label===label).ref;
  assert.equal((await run("preview",{ref:ref("Name")})).text,"Name");
  assert.equal(JSON.parse((await run("tabs")).text).origin, "https://example.org");
  assert.match((await run("extract")).text, /Demo/);
  assert.equal((await run("save")).text, (await run("extract")).text);
  await run("wait",{delta:100});
  await run("scroll",{delta:120});
  await assert.rejects(run("open",{destination:"https://other.example.org/"}));
  await assert.rejects(run("open",{destination:"https://example.org/payment"}));
  await run("type",{ref:ref("Name"),text:"CCBox"});
  assert.equal(await page.locator("input").first().inputValue(),"CCBox");
  await run("click",{ref:ref("Run")});
  assert.equal(await page.title(),"1");
  await run("select",{ref:rows.find(e=>e.role==="select").ref,text:"no"});
  assert.equal(await page.locator("select").inputValue(),"no");
  await run("upload",{ref:rows.find(e=>e.role==="file").ref,file:"ok.txt",data:"YWJj"});
  assert.equal(await page.locator("[type=file]").evaluate(e=>e.files[0].size),3);
  await assert.rejects(run("screenshot"));
  await page.locator("input").first().fill("");
  await page.locator("[type=file]").evaluate(e=>e.value="");
  assert.ok((await run("screenshot")).image);
  await page.locator("button").evaluate(e=>{e.textContent="Delete"});
  await assert.rejects(run("click",{ref:ref("Run")}));
  await assert.rejects(run("eval",{text:"location.href"}));
  await page.goto("https://example.org/other");
  await assert.rejects(run("snapshot"));
});
