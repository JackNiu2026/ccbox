import assert from "node:assert/strict";
import { createWorkbench, readySafety } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench({
  beforeNavigate: async (_, state) => {
    state.status.ready = state.status.vm_running = true;
    state.status.safety = readySafety();
    state.tabs = [{ id: "start", kind: "web", title: "新标签页", url: "about:blank" }];
    state.active = "start";
    delete state.settings.browser_home_url;
  },
});
try {
  page.setDefaultTimeout(8000);
  const open = () => page.getByRole("button", { name: "打开浏览器", exact: true }).click();
  const address = page.getByLabel("网页地址或搜索");
  for (const [existing, home, expected] of [
    ["about:blank", "", "https://www.google.com/"],
    ["about:blank", "https://example.test/start", "https://example.test/start"],
    ["https://example.test/project", "", "https://example.test/project"],
  ]) {
    state.tabs[0].url = existing;
    state.settings.browser_home_url = home;
    await page.reload();
    await open();
    await address.waitFor();
    await page.waitForFunction(url => document.querySelector('[aria-label="网页地址或搜索"]')?.value === url, expected);
    assert.deepEqual(state.tabs.map(t => t.url), [expected]);
  }
  assert.deepEqual(errors, []);
  console.log("Default Google homepage, custom homepage and restored tab passed");
} finally {
  await browser.close();
}
