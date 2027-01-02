// Both pages are local fixtures. No Claude or CCBox account is used.
import assert from "node:assert/strict";
import {claudeReply} from "../../internal/cage/browser-assist.mjs";
import {desktopReader} from "../../internal/cage/desktop-inline.mjs";
import {createWorkbench} from "./workbench-fixture.mjs";
import {startDisplay} from "./rfb-wire-fixture.mjs";

const display=await startDisplay(process.env.CAGE_UI_URL || "http://127.0.0.1:5198");
const tab={id:"first",kind:"web",title:"Claude Code",url:"https://claude.ai/code/session_01AbC?artifact=test",document:"session-doc",inlineTranslation:true};
const requests=[], failures=[];
const desktop=process.env.CCBOX_TEST_INLINE_DESKTOP==="1";
const engine=process.env.CCBOX_TEST_LIBRETRANSLATE;
if (engine) assert.match(engine,/^http:\/\/127\.0\.0\.1:\d+$/);
const {browser,page,errors}=await createWorkbench({
  sidebarPlatforms: ["claude"],
  url:display.url,mockWebSockets:false,viewport:{width:1264,height:810},
  clientContext:{mode:"local",connection_id:"b".repeat(64),client_platform:"windows",server_platform:"windows",connection:{state:"connected"}},
  async beforeNavigate(page,state) {
    Object.assign(state.status,{ready:true,vm_running:true,guest_system:"linux",local_vm_storage:true});
    state.account.online_username="fixture";
    state.active=tab.id;
    state.tabs=[tab];
    await page.route("**/api/claude-desktop",r=>r.fulfill({json:{installed:true,running:true,managed:true,inline_translation:true}}));
    await page.route("**/api/claude-desktop/vnc-credentials",r=>r.fulfill({json:{password:"fixture-only"}}));
    await page.route("**/api/vnc-credentials",r=>r.fulfill({json:{password:"fixture-only"}}));
    await page.route("**/api/account/translate",async r=>{
      const body=r.request().postDataJSON();
      requests.push(body);
      if (body.text==="Old sentence.") await new Promise(resolve=>setTimeout(resolve,800));
      let text=body.source==="zh"?"Check my page.":"译文 "+body.text;
      if (engine) {
        const result=await fetch(engine+"/translate",{method:"POST",redirect:"error",headers:{"Content-Type":"application/json"},
          body:JSON.stringify({q:body.text,source:body.source,target:body.source==="en"?"zh":"en",format:"text"})});
        text=(await result.json()).translatedText;
      }
      await r.fulfill({json:{text}}).catch(()=>{});
    });
    await page.route("**/api/account/claude-reply",async r=>{
      try {
        const result=await read(r.request().postDataJSON());
        await r.fulfill({json:result});
      } catch(e) {
        failures.push(e.message);
        await r.fulfill({status:410,body:""}).catch(()=>{});
      }
    });
  }
});
let read;
try {
  const guest=await browser.newPage();
  await guest.route("**/*",r=>r.fulfill({contentType:"text/html; charset=utf-8",body:
    '<main><aside>Private sidebar</aside><div data-testid="user-message">User text</div>'+
    '<div class="font-claude-response" data-is-streaming="true"><p>Old sentence.</p>'+
    '<table><tr><th>Fix</th><th>My time</th><th>What I need from you</th></tr>'+
    '<tr><td>获取方案 button on the first screen</td><td>about 2 min</td><td>Nothing</td></tr>'+
    '<tr><td>Draft 隐私政策 and 服务条款 pages</td><td>about 4 min</td><td>Legal review</td></tr></table>'+
    '<div data-testid="artifact"><p>Never read this</p></div><pre>Keep code</pre><p>Secret bearer token</p></div></main>'+
    '<form><textarea data-testid="chat-input"></textarea><button type="button" data-testid="send-button">Send</button></form>'}));
  await guest.goto(tab.url);
  await guest.addStyleTag({content:`
    body { margin:32px; color:#292824; font:16px/1.5 Arial,sans-serif; }
    table { width:820px; border-collapse:collapse; }
    th,td { padding:14px 16px; border-bottom:1px solid #dedbd6; text-align:left; vertical-align:top; }
    th { background:#f7f6f3; }
    th:nth-child(2) { width:120px; }
    th:nth-child(3) { width:235px; }
  `});
  await guest.evaluate(()=>{
    window.sent=[];
    document.querySelector("button").onclick=()=>window.sent.push(document.querySelector("textarea").value);
  });
  const cdp=await guest.context().newCDPSession(guest);
  const desktopSync=desktopReader((m,p)=>{
    if (m==="Target.getTargets") return {targetInfos:[{targetId:"native",type:"webview",url:guest.url()}]};
    if (m==="Target.attachToTarget") return {sessionId:"native-session"};
    if (m==="Target.detachFromTarget") return Promise.resolve();
    return cdp.send(m,p);
  });
  read=body=>{
    if (desktop) {
      assert.equal(body.desktop,"default");
      return desktopSync(body.inline);
    }
    return claudeReply((m,p)=>cdp.send(m,p),()=>tab,body);
  };
  for (const p of [page,guest]) p.setDefaultTimeout(engine?60000:15000);
  const button=name=>page.getByRole("button",{name,exact:true});
  await page.getByRole("button", { name: "展开 Claude", exact: true }).click();
  await button(desktop?"打开 Claude 桌面版":"打开浏览器").click();
  await button("翻译模式").waitFor();
  assert.match(await button("翻译").getAttribute("title"),/DeepSeek/);
  assert.equal(requests.length,0);
  await button("翻译").click();
  for(let n=0;n<70 && !requests.length;n++) await page.waitForTimeout(100);
  assert.equal(requests[0]?.text,"Old sentence.");
  await guest.locator("main p").first().evaluate(el=>{el.textContent="Updated sentence.";});
  await guest.waitForFunction(()=>document.querySelectorAll("td [data-ccbox-inline],th [data-ccbox-inline]").length===9);
  await guest.locator("p [data-ccbox-inline]").waitFor();
  assert.equal(await page.locator(".translation-dock").count(),0);
  assert.ok(requests.some(r=>r.text==="Updated sentence."));
  assert.ok(requests.some(r=>r.text==="about 2 min"));
  assert.ok(!requests.some(r=>/获取|隐私|条款|User text|Keep code|Never read|token|Private sidebar|about 2 min.+Nothing/i.test(r.text)));
  assert.equal(await guest.locator("[data-ccbox-inline]").count(),10);
  const snapshot=async()=> (await cdp.send("DOMSnapshot.captureSnapshot",{computedStyles:[]})).strings;
  const rendered=await snapshot();
  assert.ok(rendered.some(line=>line.includes("获取方案") && line!=="获取方案 button on the first screen"));
  assert.ok(rendered.includes("起草隐私政策和服务条款页面"));
  assert.ok(!rendered.some(line=>line.includes("[[#")));
  assert.ok(!rendered.includes("译文 Old sentence."));
  if(engine) assert.ok(rendered.some(line=>/2\s*分钟/.test(line)));
  if (process.env.CCBOX_INLINE_SHOT) await guest.locator("table").screenshot({path:process.env.CCBOX_INLINE_SHOT});
  if (!engine) {
    // Stream through the same text node without removing the rendered translation.
    await guest.locator("main p").first().evaluate(el=>{
      el.firstChild.appendData(" Another sentence.");
      for(let i=0;i<2;i++) {
        const p=document.createElement("p");
        p.textContent="Repeated sentence.";
        el.after(p);
      }
      const later=document.createElement("p");
      later.style.marginTop="2000px";
      later.textContent="Offscreen sentence.";
      el.parentElement.append(later);
    });
    await guest.waitForFunction(()=>document.querySelectorAll("main p [data-ccbox-inline]").length===3);
    assert.equal(requests.filter(r=>r.text==="Repeated sentence.").length,1);
    assert.equal(requests.filter(r=>r.text==="Another sentence.").length,1);
    assert.ok(!requests.some(r=>r.text.includes("Offscreen") || r.text.includes("Updated sentence. Another")));
    assert.ok((await snapshot()).includes("译文 Updated sentence.译文 Another sentence."));
    await guest.locator("main p").last().scrollIntoViewIfNeeded();
    await guest.locator("main p").last().locator("[data-ccbox-inline]").waitFor();
    await guest.evaluate(()=>window.scrollTo(0,0));
    await guest.locator("main p").last().evaluate(el=>el.remove());
    assert.equal(requests.filter(r=>r.text==="Offscreen sentence.").length,1);
  }
  await button("翻译模式").click();
  await button("仅显示中文").click();
  await guest.locator("td[data-ccbox-zh]").first().waitFor();
  // Hiding the source must never make author-hidden content eligible on
  // the next poll. Use synthetic text, even with the local translation engine.
  await guest.locator("main p").first().evaluate(el=>{
    const extra=document.createElement("span");
    extra.style.display="none";
    extra.textContent=" Hidden review example.";
    el.append(extra);
    const invisible=document.createElement("p");
    invisible.style.opacity="0";
    invisible.textContent="Invisible review example.";
    el.after(invisible);
  });
  await guest.waitForTimeout(1250);
  assert.ok(!requests.some(r=>r.text.includes("review example")));
  await button("翻译模式").click();
  await button("双语对照").click();
  await guest.locator("[data-ccbox-zh]").first().waitFor({state:"detached"});
  const input=guest.locator("textarea");
  await input.fill("检查我的页面。");
  await guest.waitForFunction(()=>document.querySelector('[data-ccbox-inline="draft"]'));
  for(let n=0;n<60&&!requests.some(r=>r.source==="zh");n++) await page.waitForTimeout(100);
  assert.equal(requests.filter(r=>r.source==="zh").length,1);
  let preview;
  for(let i=0;i<100&&!preview;i++) {
    await guest.waitForTimeout(150);
    preview=(await snapshot()).find(line=>/check.*page/i.test(line));
  }
  assert.ok(preview);
  assert.deepEqual(await guest.evaluate(()=>window.sent),[]);
  await input.press("Enter");
  await guest.waitForFunction(()=>window.sent.length===1);
  assert.deepEqual(await guest.evaluate(()=>window.sent),[preview]);
  await guest.evaluate(()=>{
    window.enters=0;
    window.addEventListener("keydown",e=>{ if(e.key==="Enter") window.enters++; });
  });
  await input.fill("请解释 token 计费");
  await input.press("Enter");
  await guest.locator('[data-ccbox-inline="notice"]').waitFor();
  assert.equal(await input.inputValue(),"请解释 token 计费");
  assert.equal(await guest.evaluate(()=>window.enters),0);
  await guest.evaluate(()=>document.querySelector("form").append(document.querySelector("textarea").cloneNode()));
  await input.first().fill("不确定输入框");
  await input.first().press("Enter");
  await guest.locator('[data-ccbox-inline="notice"]').waitFor();
  assert.equal(await guest.evaluate(()=>window.enters),0);
  await guest.waitForTimeout(650);
  assert.equal(requests.filter(r=>r.source==="zh").length,1);
  assert.deepEqual(await guest.evaluate(()=>window.sent),[preview]);
  await button("翻译").click();
  await guest.locator("[data-ccbox-inline]").first().waitFor({state:"detached"});
  assert.equal(await guest.locator("td").first().innerText(),"获取方案 button on the first screen");
  assert.deepEqual(errors,[]);
  assert.deepEqual(failures,[]);
  console.log("PASS",desktop?"desktop adapter":"web",engine?"LibreTranslate":"fixture","inline table, streaming, native input, modes and cleanup");
} catch(error) {
  console.log("FAIL",errors,failures,requests,(await page.locator("body").innerText()).slice(-160));
  throw error;
} finally {
  await browser.close();
  await display.close();
}
