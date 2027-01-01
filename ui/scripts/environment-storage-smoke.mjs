import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const platform = process.env.CAGE_STORAGE_PLATFORM || "windows";
const { browser, page, state, errors } = await createWorkbench({
  viewport: { width: Number(process.env.CAGE_STORAGE_WIDTH || 1280), height: 850 },
  clientContext: { mode: "local", connection_id: "local", client_platform: platform, server_platform: platform, connection: { state: "disconnected" } },
});
try {
  state.status.local_vm_storage = true;
  const windows = platform === "windows";
  let location = { directory: windows ? "C:\\Users\\demo\\.ccbox\\state" : "/home/demo/.ccbox/state", has_environment: false };
  const writes = [];
  const destination = windows ? "D:\\开发工具\\Cage 环境" : "/Volumes/开发工具/Cage 环境";
  const occupied = windows ? "E:\\occupied" : "/mnt/occupied";
  const migrated = windows ? "E:\\Cage 环境" : "/mnt/Cage 环境";
  await page.route("**/api/environment/storage", (route) => {
    if (route.request().method() === "GET") return route.fulfill({ json: location });
    const input = route.request().postDataJSON();
    writes.push(input);
    const rejected = input.directory.endsWith("occupied");
    const job = { kind: "storage", id: String(writes.length), running: !rejected && input.migrate, error: rejected ? "目录必须为空" : "", message: "正在复制并校验虚拟磁盘，请保持 CCBox 开启。" };
    state.status.job = job;
    if (!rejected && !job.running) location = { ...location, directory: input.directory, backup: location.has_environment ? location.directory : "" };
    return route.fulfill({ json: job });
  });
  await page.getByRole("button", { name: "选择环境存储位置" }).click();
  const panel = page.getByRole("region", { name: "本机环境存储" });
  const picker = panel.getByRole("button", { name: "选择文件夹" });
  const target = panel.getByLabel("新存储位置");
  state.chosenFolder = "";
  await picker.click();
  assert.equal(await target.inputValue(), "");
  state.chosenFolder = destination;
  await picker.click();
  await page.waitForFunction((path) => [...document.querySelectorAll("input")].some((input) => input.value === path), destination);
  await panel.getByRole("button", { name: "使用此位置" }).click();
  await panel.getByText(destination, { exact: true }).waitFor();
  assert.equal(writes[0].migrate, false);
  location.has_environment = true;
  await page.reload();
  await page.getByRole("button", { name: "选择环境存储位置" }).click();
  await panel.getByText(destination, { exact: true }).waitFor();
  await target.fill(occupied);
  await panel.getByRole("button", { name: "迁移到此位置" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "取消" }).click();
  assert.equal(writes.length, 1);
  await panel.getByRole("button", { name: "迁移到此位置" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "迁移环境" }).click();
  await panel.getByText("目录必须为空", { exact: true }).waitFor();
  await target.fill(migrated);
  await panel.getByRole("button", { name: "迁移到此位置" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "迁移环境" }).click();
  const progress = panel.getByRole("status");
  await progress.waitFor();
  const actions = panel.locator(".storage-actions");
  await actions.scrollIntoViewIfNeeded();
  const geometry = await panel.evaluate((element) => {
    const buttons = element.querySelector(".storage-actions").getBoundingClientRect();
    const status = element.querySelector('[role="status"]').getBoundingClientRect();
    return { buttonsBottom: buttons.bottom, statusTop: status.top };
  });
  if (process.env.CAGE_STORAGE_SCREENSHOT) {
    await panel.getByRole("heading", { name: "本机环境存储" }).scrollIntoViewIfNeeded();
    await page.screenshot({ path: process.env.CAGE_STORAGE_SCREENSHOT });
  }
  assert.ok(geometry.statusTop >= geometry.buttonsBottom + 8, `Migration status overlaps actions: ${JSON.stringify(geometry)}`);
  for (const button of await actions.getByRole("button").all()) {
    assert.equal(await button.isDisabled(), true);
    assert.equal(await button.evaluate((element) => getComputedStyle(element).opacity), "1");
  }
  assert.equal(await target.isDisabled(), true);
  assert.equal(writes.length, 3);
  location = { ...location, directory: writes.at(-1).directory, backup: location.directory };
  state.status.job = { ...state.status.job, running: false };
  await panel.getByText(migrated, { exact: true }).waitFor();
  await page.waitForFunction(() => !document.querySelector('.environment-storage input').disabled);
  assert.equal(await progress.count(), 0);
  assert.equal(writes.at(-1).migrate, true);
  assert.equal(writes.at(-1).previous, destination);
  assert.equal(await panel.locator("code").textContent(), destination);
  assert.deepEqual(errors, []);
  console.log(`Storage selection, picker cancellation, migration confirmation, running layout, failure and backup location passed (${platform}, ${process.env.CAGE_TEST_BROWSER || "chromium"}, ${page.viewportSize().width}px; status gap ${geometry.statusTop - geometry.buttonsBottom}px)`);
} finally { await browser.close(); }

if (platform === "windows") {
  const old = "E:\\ccBox\\CageData";
  const suggested = "D:\\CCBox\\BoxData";
  const selected = "D:\\自选位置\\新环境";
  const saves = [];
  let readFailure = true;
  let storage = { directory: old, suggested_directory: suggested, missing: true };
  const f = await createWorkbench({
    waitForReady: false,
    initialization: { required: false, tracked: true, storage_missing: true },
    clientContext: { mode: "local", connection_id: "local", client_platform: platform, server_platform: platform, connection: { state: "disconnected" } },
    beforeNavigate: async (page, state) => {
      state.status.local_vm_storage = true;
      await page.route("**/api/environment/storage", route => {
        if (route.request().method() === "GET") {
          if (readFailure) return route.fulfill({ status: 400, contentType: "text/plain; charset=utf-8", body: "环境存储不可用，请重新连接原磁盘：" + old });
          return route.fulfill({ json: storage });
        }
        const input = route.request().postDataJSON();
        saves.push(input);
        const job = { kind: "storage", id: "storage-" + saves.length, running: false };
        if (saves.length === 1) job.error = "请选择空目录";
        else {
          storage = { directory: input.directory, backup: old };
          state.initialization = { required: true, tracked: true, lite: true };
        }
        state.status.job = job;
        return route.fulfill({ json: job });
      });
    },
  });
  try {
    const { page, state } = f;
    const button = name => page.getByRole("button", { name, exact: true });
    const input = page.locator("#initialization-directory");
    await page.getByText(/环境存储不可用/).waitFor();
    readFailure = false;
    await button("重新检查原目录").click();
    await page.getByText(/仍未找到原目录/).waitFor();
    assert.equal(await button("选择文件夹").isEnabled(), true);
    assert.equal(await page.getByText(/环境存储不可用/).count(), 0);
    assert.equal(await input.inputValue(), suggested);
    await page.getByText(old, { exact: true }).waitFor();
    if (process.env.CCBOX_STORAGE_REINSTALL_SCREENSHOT) await page.screenshot({path: process.env.CCBOX_STORAGE_REINSTALL_SCREENSHOT});
    await button("重新检查原目录").click();
    await page.getByText(/仍未找到原目录/).waitFor();
    await input.fill("D:\\occupied");
    await button("使用新目录").click();
    await button("取消").click();
    assert.equal(saves.length, 0);
    await button("使用新目录").click();
    await button("确认使用").click();
    await page.getByText("请选择空目录").waitFor();
    state.chosenFolder = selected;
    await button("选择文件夹").click();
    await page.waitForFunction(path => document.querySelector("#initialization-directory")?.value === path, selected);
    await button("使用新目录").click();
    await button("确认使用").click();
    await page.getByRole("heading", {name:"欢迎使用 CCBox"}).waitFor();
    await page.waitForFunction(path=>document.querySelector("#initialization-directory")?.value===path,selected);
    assert.equal(await page.getByRole("region",{name:"工作台首页"}).count(),1);
    assert.deepEqual(saves[1], {directory:selected, previous:old, missing:true, migrate:false});
    assert.equal(saves.length, 2);
    assert.deepEqual(f.errors, []);
    console.log("Reinstall storage selection, retry, cancellation, occupied folder and confirmed replacement passed");
  } finally { await f.browser.close(); }

}

if (platform === "windows") {
  const old = "E:\\CCBox\\BoxData";
  const selected = "E:\\CCBoxData-New";
  let restored = false, reads = 0;
  const desktop = await createWorkbench({
    waitForReady: false,
    initialization: { required: false, tracked: true, storage_missing: true, storage_location: { directory: old, missing: true, custom: true } },
    clientContext: { mode: "local", connection_id: "local", client_platform: platform, server_platform: platform, connection: { state: "disconnected" } },
    beforeNavigate: async (page, state) => {
      state.status.local_vm_storage = true;
      await page.route("**/api/environment/storage", route => {
        assert.equal(route.request().method(), "GET");
        reads++;
        if (!restored) return route.fulfill({ status: 400, contentType: "text/plain", body: "环境存储不可用，请重新连接原磁盘：" + old });
        state.initialization = { required: false, tracked: true, prepared: true };
        return route.fulfill({ json: { directory: old, has_environment: true } });
      });
    },
  });
  try {
    const { page, state } = desktop;
    const button = name => page.getByRole("button", { name, exact: true });
    const input = page.locator("#initialization-directory");
    await page.getByText(old, { exact: true }).waitFor();
    assert.equal(reads, 0);
    assert.equal(await input.isEnabled(), true);
    assert.equal(await input.inputValue(), "");
    assert.equal(await button("使用新目录").isDisabled(), true);
    assert.equal(await page.getByText(/安装目录以外/).count(), 1);
    await input.fill("e:/ccbox/boxdata/");
    assert.equal(await button("使用新目录").isDisabled(), true);
    await input.fill(old);
    assert.equal(await button("使用新目录").isDisabled(), true);
    state.chosenFolder = selected;
    await button("选择文件夹").click();
    await page.waitForFunction(path => document.querySelector("#initialization-directory")?.value === path, selected);
    await button("重新检查原目录").click();
    await page.getByText(/环境存储不可用/).waitFor();
    assert.equal(await page.getByText(/环境存储不可用/).count(), 1);
    assert.equal(await input.inputValue(), selected);
    assert.equal(await button("选择文件夹").isEnabled(), true);
    await button("使用新目录").click();
    await button("取消").click();
    restored = true;
    await button("重新检查原目录").click();
    await page.getByRole("heading", { name: "先启动 CCBox 环境" }).waitFor();
    assert.equal(reads, 2);
    assert.deepEqual(desktop.errors, []);
    console.log("Deleted BoxData snapshot, transient read failure and restoration without a write passed");
  } finally { await desktop.browser.close(); }
}
