// Real workbench UI with isolated, synthetic account and guest endpoints.
import assert from "node:assert/strict";
import {createWorkbench, readySafety} from "./workbench-fixture.mjs";

const a = "a".repeat(24), b = "b".repeat(24);
const click = (scope,name)=>scope.getByRole("button",{name,exact:true}).click();
for (const system of ["debian-13","macos"]) {
  let records = [{id:a,label:"one@example.invalid",email:"one@example.invalid",status:"ready",enabled:true,source:"managed"},
    {id:b,label:"Team",status:"ready",enabled:true,source:"managed"}];
  let forget = 0;
  const {page,state,browser,errors} = await createWorkbench({
    sidebarPlatforms:["claude"],viewport:{width:1230,height:810},
    beforeNavigate:async(p,s)=>{
      await p.addInitScript(()=>localStorage.setItem("ccbox:hide-emails","true"));
      s.account.guest_system=system;
      Object.assign(s.status,{guest_system:system,vm_running:true,ready:true,safety:readySafety()});
      s.terminals.push({id:"code",kind:"claude",title:"work",workspace:s.settings.workspace,claude_account_id:a});
      await p.route("**/api/claude-accounts*",r=>r.fulfill({json:{accounts:records,detection_status:"ready"}}));
      await p.route("**/api/claude-desktop",r=>r.fulfill({json:{installed:true,running:false}}));
      await p.route("**/api/claude-desktop/instances/2",r=>r.fulfill({json:{installed:true,running:true}}));
      await p.route("**/api/ai-clients",r=>r.fulfill({json:{supported:false,clients:[]}}));
      await p.route("**/api/ai-browser-users",r=>{
        const req=r.request().postDataJSON();
        if (req.mode==="forget") {
          assert.equal(req.browserProfile,b);
          assert.equal(req.platform,"claude");
          forget++;
        }
        return r.fulfill({json:{users:forget?[]:[{platform:"claude",browserProfile:b,running:false,ticket:"test"}]}});
      });
    },
  });
  try {
    page.setDefaultTimeout(8500);
    const side=page.locator(".workspace-sidebar");
    await click(side,"展开 Claude");
    const web=side.getByRole("button",{name:"打开 Claude 网页版"});
    if (system==="macos") {
      assert.equal(await web.isEnabled(),false);
      console.log("Unsupported guest web action disabled");
      continue;
    }
    await side.locator('[data-client="code"] button[aria-expanded]').click();
    await side.locator('[data-client="code"] .client-choices button').first().waitFor();
    assert.equal(await side.locator('[data-client="code"] .client-choices button').first().innerText(),"o***@***");
    let release;
    const barrier=new Promise(done=>{release=done;});
    await page.route("**/api/browser/new",async r=>{await barrier;await r.fallback();});
    const started=page.waitForRequest(r=>r.url().endsWith("/api/browser/new"));
    await web.click();
    await started;
    await click(side,"账号管理");
    const card=page.getByRole("article",{name:"o***@***",exact:true});
    await card.waitFor();
    const finished=page.waitForResponse(r=>r.url().endsWith("/api/browser/new"));
    release();
    await finished;
    await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
    assert.ok(await card.isVisible());
    assert.ok(await page.getByRole("checkbox",{name:"隐藏邮箱"}).isChecked());
    console.log("Late navigation and sidebar privacy passed");
    await page.getByText("管理浏览器用户",{exact:true}).click();
    await click(page,"清理资料");
    await click(page.getByRole("dialog"),"取消");
    assert.equal(forget,0);
    await click(page,"清理资料");
    await click(page.getByRole("dialog"),"永久清除网页资料");
    await page.getByText("暂无独立浏览器用户").waitFor();
    assert.equal(forget,1);
    await page.getByText("Claude Desktop 实例与网页账号",{exact:true}).click();
    await page.locator('[aria-label="独立实例 2"]').first().click();
    await page.getByRole("option",{name:/Team/}).click();
    await click(side,"展开 Claude Desktop");
    await side.locator('[data-client="desktop"] .client-choices button').nth(1).click();
    await side.locator('[data-client="desktop"] .client-live').waitFor();
    await web.click();
    await page.locator(".browser-user").filter({hasText:"Team"}).waitFor();
    assert.equal(state.requests.filter(r=>r.path==="/browser/new").at(-1).body.browserProfile,b);
    console.log("Explicit cleanup and Desktop binding passed");
    records=[];
    const response=page.waitForResponse(r=>r.url().includes("/api/claude-accounts"));
    await click(side,"账号管理");
    await response;
    await card.waitFor({state:"hidden"});
    const total=state.requests.filter(r=>r.path==="/browser/new").length;
    await web.click();
    await click(page.getByRole("dialog"),"取消");
    assert.equal(state.requests.filter(r=>r.path==="/browser/new").length,total);
    await page.reload();
    await web.waitFor();
    await web.click();
    await click(page.getByRole("dialog"),"继续使用未绑定用户");
    await page.locator(".browser-user").filter({hasText:"Claude"}).waitFor();
    assert.equal(state.requests.filter(r=>r.path==="/browser/new").at(-1).body.browserProfile,undefined);
    assert.deepEqual(errors,[]);
    console.log("No implicit fallback after removal or reload");
  } finally {await browser.close();}
}
