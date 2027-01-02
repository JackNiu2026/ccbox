import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { startDisplay } from "./rfb-wire-fixture.mjs";

const display = await startDisplay(process.env.CAGE_UI_URL || "http://127.0.0.1:5198");
const translations = [];
let updates = 0, connected = false, fixture, reads = 0;
let releaseBrowser;
const browserReady = new Promise(resolve => { releaseBrowser = resolve; });
const { browser, page, errors } = await createWorkbench({
  sidebarPlatforms: ["claude"],
  url: display.url, mockWebSockets: false, viewport: {width: 1264, height: 810},
  clientContext: { mode: "local", connection_id: "b".repeat(64), client_platform: "windows", server_platform: "windows", connection: {state:"connected"} },
  async beforeNavigate(page, state) {
    fixture = state;
    Object.assign(state.status, {ready:true,vm_running:true,guest_system:"linux",local_vm_storage:true});
    state.account.online_username = "fixture";
    state.active = "first";
    state.tabs = [
      {id:"first",kind:"web",title:"Claude Code",url:"https://claude.ai/code/session_01AbC?artifact=test-123",document:"session-doc"},
      {id:"second",kind:"web",title:"Google",url:"https://www.google.com/",document:"other-doc"}
    ];
    await page.route("**/api/vnc-credentials", async r => {
      await browserReady;
      await r.fulfill({json:{password:"fixture-only"}});
    });
    await page.route("**/api/account/claude-reply", r => {
      if (!connected) translations.push("unexpected read");
      if (r.request().postDataJSON().inline?.mode !== "off") reads++;
      return r.fulfill({status:501});
    });
    await page.route("**/api/account/translate", r => {
      translations.push("unexpected translation");
      return r.fulfill({status:401});
    });
    await page.route("**/api/environment/update",r=>{
      updates++;
      return r.fulfill({status:409});
    });
    await page.route("**/api/claude-desktop", r => r.fulfill({json:{
      installed:true,running:true,managed:true,inline_translation:connected
    }}));
    await page.route("**/api/claude-desktop/vnc-credentials", r => r.fulfill({json:{password:"fixture-only"}}));
  }
});
page.setDefaultTimeout(6000);
const button=name => page.getByRole("button",{name,exact:true});
try {
  await page.getByRole("button", { name: "展开 Claude", exact: true }).click();
  for(const name of ["打开浏览器","打开 Claude 桌面版"]) {
    await button(name).click();
    const shortcut = button("翻译");
    const bounds = await shortcut.boundingBox();
    assert.ok(bounds.y>=0 && bounds.y+bounds.height<150);
    if (name === "打开浏览器") {
      await shortcut.click();
      await page.locator(".translation-notice").waitFor();
      assert.equal(translations.length, 0);
      releaseBrowser();
    }
    const canvas = page.locator(".remote-canvas canvas");
    await canvas.waitFor();
    await page.locator('.translation-shortcut[data-available="true"]').waitFor();
    await page.mouse.move(0, 0);
    assert.equal(await shortcut.evaluate(el => getComputedStyle(el).backgroundColor),"rgb(249, 115, 22)");
    const stage = page.locator(".translation-stage:visible");
    const before = await stage.boundingBox();
    await canvas.evaluate(node => {
      node.dataset.downs = "0";
      node.addEventListener("pointerdown", () => { node.dataset.downs = "1"; });
    });
    assert.equal(await page.locator(".component-install").count(),0);
    await shortcut.click();
    const hint = page.locator(".translation-notice:visible");
    await hint.waitFor();
    assert.match(await hint.innerText(),/重新启动环境|重新打开受管/);
    assert.doesNotMatch(await hint.innerText(),/更新/);
    if (process.env.CCBOX_PLUGIN_SHOT) await page.screenshot({path:process.env.CCBOX_PLUGIN_SHOT+(name==="打开浏览器"?"web":"desktop")+".png"});
    await page.waitForTimeout(500);
    assert.equal(await page.locator(".translation-dock,.translation-divider,.translation-write").count(),0);
    assert.deepEqual(await stage.boundingBox(),before);
    assert.equal(await canvas.getAttribute("data-downs"),"0");
    assert.deepEqual(translations,[]);
    await hint.getByRole("button",{name:"关闭"}).click();
    await hint.waitFor({state:"hidden"});
    await button("工作台").click();
  }
  connected=true;
  fixture.tabs[0].inlineTranslation=true;
  await page.reload();
  for(const name of ["打开浏览器","打开 Claude 桌面版"]) {
    await button(name).click();
    await button("翻译模式").click();
    await button("双语对照").waitFor();
    assert.equal(await page.locator(".translation-dock, .component-install").count(),0);
    // A stale capability flag may outlive its session. A 501 must not
    // trigger maintenance, a retry loop or a screen-reading fallback.
    const before = reads;
    await button("双语对照").click();
    const unavailable = page.locator(".translation-notice:visible");
    await unavailable.waitFor();
    assert.match(await unavailable.innerText(), /重新启动环境|重新打开受管/);
    assert.doesNotMatch(await unavailable.innerText(), /更新/);
    await page.waitForTimeout(650);
    assert.equal(reads, before+1);
    assert.equal(await page.locator(".translation-dock,.component-install").count(),0);
    await button("翻译").click();
    await unavailable.waitFor({state:"hidden"});
    await button("工作台").click();
  }
  assert.deepEqual(translations,[]);
  assert.equal(updates,0);
  assert.deepEqual(errors,[]);
  console.log("PASS web and desktop reconnect without sidebar, OCR, maintenance or external requests");
} catch(e){
  console.log(errors, (await page.locator("body").innerText()).slice(-300));
  throw e;
} finally {
  releaseBrowser();
  await browser.close();
  await display.close();
}
