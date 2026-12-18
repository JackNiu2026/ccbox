import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

for (const platform of ["darwin", "windows", "linux"]) {
  let checks = 0;
  let build = { version: "1.2.6", commit: "a".repeat(40), modified: true };
  const remoteContext = { mode: "remote", connection_id: "remote-test", instance_id: "test-instance", client_platform: platform, server_platform: "linux", connection: { state: "connected" } };
  const { browser, page, errors } = await createWorkbench({
    clientContext: remoteContext,
    clientRequest: async (route, path) => {
      if (path === "/client/context") return route.fulfill({ json: remoteContext });
      if (path !== "/client/about") return route.fulfill({ json: {} });
      if (route.request().method() !== "GET") checks++;
      return build ? route.fulfill({ json: build }) : route.fulfill({ status: 503, body: "测试：版本信息不可用" });
    },
  });
  try {
    await page.getByRole("button", { name: "设置", exact: true }).click();
    const nav = page.getByRole("navigation", { name: "设置分组" });
    const about = page.getByRole("region", { name: "关于 CCBox", exact: true });
    const open = async () => {
      await nav.getByRole("button", { name: "通用", exact: true }).click();
      await nav.getByRole("button", { name: "关于", exact: true }).click();
    };
    await open();
    await about.getByText(build.version, { exact: true }).waitFor();
    assert.equal(await about.getByText("aaaaaaaaaaaa", { exact: true }).getAttribute("title"), build.commit);
    assert.ok(await about.getByText(/包含未提交的修改/).isVisible());
    assert.equal(await about.getByRole("button", { name: "检测更新" }).count(), 0);
    build = null;
    await open();
    await about.getByRole("alert").waitFor();
    build = { version: "1.2.6", modified: false };
    await open();
    await about.getByText("未记录", { exact: true }).waitFor();
    assert.equal(await about.getByText(/包含未提交的修改/).count(), 0);
    assert.equal(await about.getByRole("alert").count(), 0);
    assert.equal(checks, 0, "About should only read the local build metadata");
    assert.equal(await about.evaluate(el => el.scrollWidth > el.clientWidth + 1), false);
    assert.deepEqual(errors, []);
    console.log("PASS", platform, "CCBox About version, revision, error and retry");
  } finally { await browser.close(); }
}
