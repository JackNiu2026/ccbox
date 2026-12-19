import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const calls = [];
const archive = "E:\\CCBox.ccbox";
const password = "fixture passphrase";
const { page, browser, errors } = await createWorkbench({
  viewport: { width: 1180, height: 780 },
  nativeRequest: ({ action, operation }) => action === "chooseMigrationPath"
    ? operation === "target" ? "D:\\" : archive : null,
  beforeNavigate: async (page, state) => {
    state.status.local_vm_storage = true;
    state.status.ready = state.status.vm_running = true;
    await page.route("**/api/environment/migration", async route => {
      const input = route.request().postDataJSON();
      calls.push(input);
      const job = { id: String(calls.length), kind: "migration-" + input.operation, running: true };
      state.status.job = { ...job, running: false, message: "已完成" };
      await route.fulfill({ json: job });
    });
  },
});
try {
  page.setDefaultTimeout(10000);
  const button = (name, parent = page) => parent.getByRole("button", { name, exact: true });
  await button("设置").click();
  const nav = page.getByRole("navigation", { name: "设置分组" });
  const left = page.locator(".workspace-sidebar");
  await button("冷迁移", left).click();
  assert.equal(await button("冷迁移", left).getAttribute("aria-current"), "page");
  await button("环境与恢复", nav).click();
  await page.getByRole("searchbox").fill("冷迁移");
  await button("冷迁移", nav).click();
  await page.getByRole("searchbox").fill("");
  const panel = page.getByRole("region", { name: "冷迁移" });
  await button("停止环境", panel).waitFor();
  assert.equal(calls.length, 0);
  await button("停止环境", panel).click();
  await button("停止环境", page.getByRole("dialog")).click();
  await button("另存为", panel).click();
  assert.equal(await panel.getByLabel("迁移包路径").inputValue(), archive);
  const submit = panel.locator('button[type="submit"]');
  const pass = panel.getByLabel("迁移密码", { exact: true });
  if (process.env.CCBOX_MIGRATION_SCREENSHOT) await page.screenshot({ path: process.env.CCBOX_MIGRATION_SCREENSHOT });
  await pass.fill(password);
  await panel.getByLabel("确认迁移密码").fill("different");
  assert.equal(await submit.isDisabled(), true);
  await panel.getByLabel("确认迁移密码").fill(password);
  await submit.click();
  await panel.getByText(/迁移包已导出/).waitFor();
  assert.equal(await pass.inputValue(), "");
  await button("验证迁移包", panel.getByRole("group")).click();
  await pass.fill(password);
  await submit.click();
  await panel.getByText(/验证通过/).waitFor();
  await button("导入环境", panel.getByRole("group")).click();
  await button("选择父目录", panel).click();
  await pass.fill(password);
  await submit.click();
  assert.equal(calls.length, 2);
  await button("导入环境", page.getByRole("dialog")).click();
  await panel.getByText("CCBOX_CONFIG=D:\\CCBox-VM\\config.json").waitFor();
  await button("通用", nav).click();
  await button("冷迁移", left).click();
  await panel.getByText("CCBOX_CONFIG=D:\\CCBox-VM\\config.json").waitFor();
  assert.equal(await pass.inputValue(), "");
  await button("收起侧栏").click();
  await button("冷迁移", nav).waitFor();
  assert.equal(await button("冷迁移", nav).getAttribute("aria-current"), "page");
  assert.deepEqual(calls, [
    { operation: "export", archive, password },
    { operation: "verify", archive, password },
    { operation: "import", archive, password, target: "D:\\CCBox-VM" },
  ]);
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
