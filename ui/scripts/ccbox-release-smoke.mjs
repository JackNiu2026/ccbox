import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

for (const platform of ["linux", "windows", "darwin"]) {
  const calls = [];
  const { browser, page, errors } = await createWorkbench({
    clientContext: { mode:"local", connection_id:"fixture", client_platform:platform, server_platform:platform, connection:{state:"disconnected"} },
    beforeNavigate: async page => {
      if (platform === "windows") await page.addInitScript(() => {
        Object.defineProperty(navigator, "userAgent", { value: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)" });
      });
    },
    nativeRequest: async request => {
      const { action, operation } = request;
      calls.push(request);
      if (action === "appUpdate") {
        if (operation === "status") return {phase:"idle"};
        if (operation === "install") return {phase:"current", message:"已提交系统安装器"};
        return {phase:"manual", latestVersion:"1.2.9", verifiedLinux:platform === "linux"};
      }
      if (action === "loginStart") return {enabled:["enable","minimized"].includes(operation),minimized:operation==="minimized"};
      return null;
    },
  });
  try {
    page.setDefaultTimeout(8000);
    const notice = page.getByRole("complementary",{name:"CCBox 版本更新"});
    await notice.getByText("CCBox 1.2.9 可更新").waitFor();
    await notice.getByRole("button",{name:"明天提醒"}).click();
    await notice.waitFor({state:"hidden"});
    assert.equal(calls.some(r=>r.operation==="install"),false);
    await page.evaluate(()=>window.dispatchEvent(new CustomEvent("ccbox-tray",{detail:"update"})));
    const about = page.getByRole("region",{name:"关于 CCBox"});
    const auto = about.getByRole("checkbox",{name:"自动检查新版本"});
    if (platform === "windows") {
      const login = about.getByRole("checkbox", { name: "登录系统时启动 CCBox" });
      const tray = about.getByRole("checkbox", { name: "登录启动后最小化到托盘" });
      await tray.waitFor();
      assert.equal(await tray.isDisabled(), true);
      for (const [width, height] of [[1280, 850], [820, 558]]) {
        await page.setViewportSize({ width, height });
        for (const option of [auto, login, tray]) {
          const aligned = await option.evaluate(input => {
            const box = input.getBoundingClientRect();
            const text = document.createRange();
            text.selectNodeContents(input.closest("label"));
            text.setStartAfter(input);
            const caption = text.getBoundingClientRect();
            return Math.abs(box.y + box.height / 2 - caption.y - caption.height / 2) < 3 &&
              caption.left >= box.right && caption.left - box.right < 16;
          });
          assert.ok(aligned, `Checkbox and caption must be on one line at ${width}px`);
        }
      }
      await about.getByText("登录系统时启动 CCBox", { exact: true }).click();
      // The native response drives the controlled checkbox asynchronously.
      await tray.click();
      await about.getByRole("checkbox", { name: "登录启动后最小化到托盘", checked: true }).waitFor();
      assert.ok(calls.some(r => r.action === "loginStart" && r.operation === "minimized"));
    }
    await auto.uncheck();
    assert.equal(await page.evaluate(()=>localStorage.getItem("ccbox:update-auto")),"off");
    const before = calls.filter(r=>r.operation==="check").length;
    await about.getByRole("button",{name:"检查更新",exact:true}).click();
    await about.getByRole("button",{name:/下载安装包/}).waitFor();
    assert.ok(calls.filter(r=>r.operation==="check").length>before);
    if (platform==="linux") {
      await about.getByRole("button",{name:"验签并打开系统安装器"}).click();
      await about.getByText("已提交系统安装器").waitFor();
      assert.deepEqual(calls.filter(r=>r.operation==="install").map(r=>r.version),["1.2.9"]);
    } else {
      assert.equal(await about.getByRole("button",{name:"验签并打开系统安装器"}).count(),0);
      await about.getByRole("button",{name:/下载安装包/}).click();
      assert.ok(calls.some(r=>r.action==="appReference" && r.kind==="update-installer" && r.version==="1.2.9"));
      assert.ok(!calls.some(r=>r.operation==="install"));
    }
    assert.deepEqual(errors,[]);
    console.log("PASS", platform, "manual check, later reminder, tray and update dispatch");
  } finally { await browser.close(); }
}
