import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

const accounts = ["Team","Personal"].map((label,i) => ({
  id: (i ? "b" : "a").repeat(24), label, email: label+"@example.invalid",
  source: "managed", status: "ready", enabled: true,
}));
const { browser, page, errors, state } = await createWorkbench({
  sidebarPlatforms: ["claude"],
  viewport: {width:1150,height:720},
  beforeNavigate: async (page,state) => {
    state.terminals.push({id:"codeB",kind:"claude",title:"Personal",workspace:state.settings.workspace,
      claude_account_id:accounts[1].id,claude_account_source:"managed"});
    state.account.guest_system = "debian-13";
    Object.assign(state.status,{guest_system:"debian-13",vm_running:true,ready:true,safety:readySafety()});
    await page.route("**/api/claude-desktop",route => route.fulfill({json:{installed:true,running:false}}));
    await page.route("**/api/claude-accounts*",route => route.fulfill({json:{
      accounts, detection_status:"ready", scheduling:{mode:"balanced",switch_policy:"ask"},
    }}));
    await page.route("**/api/ai-clients",route => route.fulfill({json:{supported:false,clients:[]}}));
  },
});
try {
  page.setDefaultTimeout(10000);
  const click = (scope,name) => scope.getByRole("button",{name,exact:true}).click();
  const sidebar = page.locator(".workspace-sidebar");
  const opened = () => state.requests.filter(req=>req.path==="/browser/new").map(req=>req.body.browserProfile);
  const tabs = page.locator(".browser-tabs [role=tab]");
  for (const account of [accounts[0],accounts[1],accounts[0]]) {
    await click(sidebar,"账号管理");
    await click(page.getByRole("article",{name:account.label,exact:true}),"打开网页版");
    await page.locator(".browser-user").filter({hasText:account.label}).waitFor();
    assert.equal(await tabs.count(),1);
  }
  assert.deepEqual(opened(),accounts.map(a=>a.id));
  await page.locator(".browser-new-tab:visible").click();
  await tabs.nth(1).waitFor();
  assert.deepEqual(opened(),[accounts[0].id,accounts[1].id,accounts[0].id]);
  await click(sidebar,"工作台");
  await click(sidebar,"展开 Claude");
  await click(sidebar,"打开 Claude 网页版");
  await page.locator(".browser-user").filter({hasText:"Team"}).waitFor();
  assert.equal(opened().length,3);
  await sidebar.locator('[data-client="code"] button[aria-expanded]').click();
  await sidebar.locator('[data-client="code"] .client-choices button').first().click();
  await sidebar.locator('[data-client="code"] .client-choices button[aria-pressed=true]').waitFor();
  await click(sidebar,"打开 Claude 网页版");
  await page.locator(".browser-user").filter({hasText:"Personal"}).waitFor();
  assert.equal(await tabs.count(),1);
  assert.equal(opened().length,3);
  await page.route("**/api/claude-accounts*",route => route.fulfill({status:503,body:"offline"}));
  const failed = page.waitForResponse(r => r.url().includes("/api/claude-accounts") && r.status()===503);
  await click(sidebar,"账号管理");
  await failed;
  await click(sidebar,"工作台");
  await click(sidebar,"打开 Claude 网页版");
  await page.getByText("暂时无法确认浏览器账号，请刷新账号管理后重试。",{exact:true}).first().waitFor({state:"attached"});
  assert.equal(opened().length,3);
  assert.deepEqual(errors,[]);
  console.log("Claude browser users, tab inheritance and sidebar re-entry passed");
} finally { await browser.close(); }
