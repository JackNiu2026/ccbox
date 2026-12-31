import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

for (const resume of [false, true]) {
  const fixture = await createWorkbench({
    waitForReady: false,
    clientContext: {mode:"local", desktop_gateway:true, connection_id:"local", client_platform:"windows",
      server_platform:"windows", connection:{state:"connected"}},
    initialization: {required:false, tracked:true, prepared:true, home_installation:resume ? "resume" : undefined},
    beforeNavigate: async (page, state) => {
      state.status.local_vm_storage = true;
      state.status.home_installation = "resume";
      await page.addInitScript(() => {
        window.installSeen = false;
        new MutationObserver(records => {
          for (const record of records) for (const node of record.addedNodes) {
            const selector = ".cc-install-card,.cc-install-banner,.cc-setup-panel";
            if (node.matches?.(selector) || node.querySelector?.(selector)) window.installSeen = true;
          }
        }).observe(document, {childList:true, subtree:true});
      });
    },
  });
  const {page, state, browser, errors} = fixture;
  try {
    page.setDefaultTimeout(7500);
    await page.locator(".cc-install-card,.cc-overview").first().waitFor();
    if (resume) {
      await page.getByRole("button",{name:"继续安装",exact:true}).waitFor();
    } else {
      delete state.status.home_installation;
      await page.locator(".cc-overview").waitFor();
      assert.equal(await page.evaluate(() => window.installSeen), false, "upgrade flashed installation");
    }
    assert.ok(!state.requests.some(r => r.path === "/start" || r.path === "/environment/initialization" && r.body?.action));
    assert.deepEqual(errors, []);
    console.log("PASS", resume ? "unfinished installation remains resumable" : "existing environment never renders setup");
  } finally { await browser.close(); }
}

// An incompatible guest closes the network gate. The closed gate alone is
// not evidence of a bad route, and opening settings must not start maintenance.
{
  const message = "环境组件需要更新，请先保存浏览器和编辑器中的修改。";
  const {page, state, browser, errors} = await createWorkbench({
    waitForReady: false,
    initialization: {required:false, tracked:true, prepared:true},
    beforeNavigate: async (page, state) => {
      Object.assign(state.status, {
        vm_running:true, ready:false, environment_update_required:true, environment_update_error:message,
        job:{kind:"start", running:false, error:message, power:{steps:[
          {id:"exit", state:"warning"}, {id:"attach", state:"failed"},
        ]}},
        safety:{gate:{mode:"closed"}, error:"环境组件需要更新，外网保持关闭"},
      });
      await page.route("**/api/environment/versions", route => route.fulfill({json:{
        components:{status:"update_required", update_required:true},
      }}));
    },
  });
  try {
    page.setDefaultTimeout(8000);
    await page.getByRole("heading", {name:"环境组件需要更新",exact:true}).waitFor();
    const dashboard = page.locator(".cc-home");
    assert.doesNotMatch(await dashboard.innerText(), /更换线路|网络需要检查|重启并检查|验证代理出口/);
    await dashboard.getByRole("button",{name:"查看并更新"}).click();
    await page.getByRole("button",{name:"更新环境组件",exact:true}).waitFor();
    assert.ok(!state.requests.some(r => ["/environment/update","/environment/tools","/start"].includes(r.path)));
    assert.deepEqual(errors, []);
    console.log("PASS blocked guest offers explicit maintenance without route or restart prompts");
  } finally { await browser.close(); }
}
