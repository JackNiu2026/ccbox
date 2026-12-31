// Translation stays inside Claude and must never initiate maintenance.
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const {page,browser,state,errors} = await createWorkbench({
  waitForReady:false,
  clientContext:{mode:"local",connection_id:"b".repeat(64),client_platform:"windows",server_platform:"windows",connection:{state:"connected"}},
  initialization:{required:false,tracked:true,prepared:true},
  async beforeNavigate(page,state) {
    Object.assign(state.status,{ready:true,vm_running:true,guest_system:"linux",local_vm_storage:true});
  }
});
try {
  page.setDefaultTimeout(12000);
  await page.locator(".cc-overview").waitFor();
  for(const [width,height] of [[1264,810],[820,558]]){
    await page.setViewportSize({width,height});
    await page.waitForTimeout(600);
    assert.doesNotMatch(await page.locator(".cc-home").innerText(),/翻译|一键更新|查看并更新/);
    assert.equal(await page.locator(".translation-dock,.component-install,.translation-notice").count(),0);
    if (process.env.CCBOX_PLUGIN_SHOT) await page.screenshot({path:process.env.CCBOX_PLUGIN_SHOT+width+".png"});
  }
  assert.ok(!state.requests.some(r=>["/environment/versions","/environment/update","/environment/tools","/start","/setup","/account/translate","/account/claude-reply"].includes(r.path)));
  assert.deepEqual(errors,[]);
  console.log("PASS no plugin entry on home, no translation reads or maintenance");
} finally {await browser.close();}
