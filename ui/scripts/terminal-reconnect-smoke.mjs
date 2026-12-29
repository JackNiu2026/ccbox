import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, state, errors } = await createWorkbench({mockWebSockets: false});
try {
  let attempts = 0;
  await page.routeWebSocket("**/api/**", (socket) => {
    if (!socket.url().includes("/terminals/")) return socket.close();
    attempts++;
    console.log("connection", attempts);
    if (attempts === 1) {
      if (process.env.CCBOX_TEST_RENDER_OVERFLOW) {
        socket.send(Buffer.alloc(11 * 1024 * 1024, 65));
        return;
      }
      socket.send(Buffer.alloc(128 * 1024, 65));
      socket.close({ code: 1013, reason: "slow reader" });
    } else {
      socket.send(JSON.stringify({ type: "history" }));
      socket.send(Buffer.from("recovered-output"));
    }
  });
  await page.reload();
  await page.getByRole("button", { name: "启动 CCBox 环境", exact: true }).click({timeout: 5000});
  await page.locator(".cc-keyboard-menu").waitFor({ state: "attached" });
  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await page.getByRole("menuitem", { name: "普通终端", exact: true }).click({timeout: 5000});
  await page.locator(".xterm-rows").filter({hasText: "recovered-output"}).waitFor({timeout: 5000}).catch(async (error) => {
    console.log("render", await page.locator(".xterm-rows").allTextContents().then(parts => parts.map(text => text.slice(-60))), errors);
    throw error;
  });
  assert.equal(attempts, 2);
  assert.equal(state.terminals.length, 1);
  assert.deepEqual(errors, []);
  console.log("terminal history reconnected without creating a new session");
} finally {
  await browser.close();
}
