// Replay IME direct commits against the workbench and inspect what the shell receives.
import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const inputs = [];
const { browser, page, errors } = await createWorkbench({
  mockWebSockets: false,
  async beforeNavigate(page) {
    await page.routeWebSocket("**/api/**", socket => {
      if (!socket.url().includes("/terminals/")) return socket.close();
      socket.onMessage(message => {
        const { type, data } = JSON.parse(message);
        if (type === "input") {
          inputs.push(data);
          if (inputs.join("").endsWith("a\r")) socket.send(Buffer.from("INPUT_DONE"));
        }
      });
      socket.send(Buffer.from("$ "));
    });
  },
});
try {
  await page.getByRole("button", { name: "启动 CCBox 环境", exact: true }).click();
  await page.locator(".cc-keyboard-menu").waitFor({ state: "attached" });
  await page.keyboard.press("ControlOrMeta+Shift+Enter");
  await page.getByRole("menuitem", { name: "普通终端", exact: true }).click();
  await page.getByText("$", { exact: true }).first().waitFor();
  const textarea = page.locator(".xterm-helper-textarea");
  await textarea.focus();
  await textarea.evaluate(async el => {
    const key = (type, key, keyCode, options = {}) => el.dispatchEvent(new KeyboardEvent(type, {
      key, keyCode, shiftKey: true, ...options, bubbles: true, cancelable: true, composed: true,
    }));
    const commit = data => {
      const init = { inputType: "insertText", data, bubbles: true, composed: true };
      el.dispatchEvent(new InputEvent("beforeinput", init));
      el.value += data;
      el.dispatchEvent(new InputEvent("input", init));
    };
    for (const [order, mark] of [
      ["input-first", "（"],
      ["keydown-first", "）"],
      ["modifier-after-keydown", "？"],
    ]) {
      if (order === "modifier-after-keydown") key("keydown", "Process", 229);
      key("keydown", "Shift", 16);
      if (order === "keydown-first") key("keydown", "Process", 229);
      commit(mark);
      if (order === "input-first") key("keydown", "Process", 229);
      // xterm's keyCode 229 handler reads the textarea on its next timer.
      await new Promise(resolve => setTimeout(resolve, 0));
      key("keyup", "Process", 229);
      key("keyup", "Shift", 16);
    }
    const composition = (type, data) => el.dispatchEvent(new CompositionEvent(type, { data, bubbles: true }));

  // Fast commit followed immediately by Enter before xterm's setTimeout(0):
  // 1) Abbreviated preedit ("z") replaced by a longer candidate ("测试长词")
  //    must not truncate to the stale _compositionPosition.end (length 1).
  const beforeLong = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "z");
  el.value = beforeLong + "z";
  await new Promise(resolve => setTimeout(resolve, 0));
  el.value = beforeLong + "测试长词";
  composition("compositionend", "测试长词");
  key("keydown", "Enter", 13, { shiftKey: false });
  key("keyup", "Enter", 13, { shiftKey: false });
  await new Promise(resolve => setTimeout(resolve, 0));

  // 2) Rapid composition commit without waiting for compositionupdate's
  //    setTimeout(0) followed immediately by Enter must not drop the word.
  const beforeRapid = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "速打");
  el.value = beforeRapid + "速打";
  composition("compositionend", "速打");
  key("keydown", "Enter", 13, { shiftKey: false });
  key("keyup", "Enter", 13, { shiftKey: false });
  await new Promise(resolve => setTimeout(resolve, 0));

  // 3) Composition commit followed immediately (before setTimeout(0)) by
  //    a direct 229 punctuation commit, and then a chained composition.
  const beforePunct = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "连打");
  el.value = beforePunct + "连打";
  await new Promise(resolve => setTimeout(resolve, 0));
  composition("compositionend", "连打");
  key("keydown", "Process", 229, { shiftKey: false });
  commit("，");
  key("keyup", "Process", 229, { shiftKey: false });

  // No timer tick before a new composition owns the textarea.
  const beforeChain = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "第一");
  el.value = beforeChain + "第一";
  await new Promise(resolve => setTimeout(resolve, 0));
  composition("compositionend", "第一");
  key("keydown", "Process", 229, { shiftKey: false });
  composition("compositionstart", "");
  composition("compositionupdate", "第二");
  el.value += "第二";
  composition("compositionend", "第二");
  key("keydown", "Enter", 13, { shiftKey: false });
  key("keyup", "Enter", 13, { shiftKey: false });
  await new Promise(resolve => setTimeout(resolve, 0));
  key("keyup", "Process", 229, { shiftKey: false });

  // A cancelled preedit sends no text, even right before another key.
  const beforeCancel = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "qu");
  el.value = beforeCancel + "qu";
  el.value = beforeCancel;
  composition("compositionend", "");

  // 4) Composition commit followed immediately (before setTimeout(0)) by
  //    Backspace must flush the committed word first, then emit DEL.
  const beforeBs = el.value;
  composition("compositionstart", "");
  composition("compositionupdate", "回删");
  el.value = beforeBs + "回删";
  composition("compositionend", "回删");
  key("keydown", "Backspace", 8, { shiftKey: false });
  key("keyup", "Backspace", 8, { shiftKey: false });
  await new Promise(resolve => setTimeout(resolve, 0));
  });
  await page.keyboard.press("a");
  await page.keyboard.press("Enter");
  await page.locator(".xterm-rows").getByText(/INPUT_DONE/).waitFor();
  assert.equal(inputs.join(""), "（）？测试长词\r速打\r连打，第一第二\r回删\x7fa\r");
  assert.deepEqual(errors, []);
  console.log("IME direct commits and ordinary input reached the shell once per key.");
} finally { await browser.close(); }
