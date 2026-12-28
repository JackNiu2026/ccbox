import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { pathToFileURL } from "node:url";

const enabled = process.env.CAGE_BROWSER_TEST_PLAYWRIGHT && process.env.CAGE_BROWSER_TEST_CHROMIUM;
test("native overlay yields to occlusion, route changes and disconnect without replacing VNC", {
  skip: !enabled, timeout: 40000,
}, async t => {
  const { chromium } = await import(pathToFileURL(process.env.CAGE_BROWSER_TEST_PLAYWRIGHT));
  const browser = await chromium.launch({ executablePath: process.env.CAGE_BROWSER_TEST_CHROMIUM, headless: true });
  t.after(() => browser.close());
  const source = await readFile(new URL("../src/native-display.mjs", import.meta.url), "utf8");
  const page = await browser.newPage({ deviceScaleFactor: 1.5 });
  page.setDefaultTimeout(4000);
  await page.setContent('<main><canvas width="400" height="200"></canvas></main>');
  await page.evaluate(async source => {
    const { followDisplay } = await import("data:text/javascript," + encodeURIComponent(source));
    window.chrome ??= {};
    window.chrome.webview = {};
    window.route = { mode: "local", connection_id: "test" };
    window.messages = [];
    const client = { _fbName: "ccbox-gpu-" + "e".repeat(32) + "-0" };
    const canvas = document.querySelector("canvas");
    canvas.getContext("2d").fillRect(0,0,10,10);
    window.stopDisplay = followDisplay(client, document.querySelector("main"), () => route,
      async (action, data) => { messages.push({ action, ...data }); }, () => true);
  }, source);
  const shown = () => page.waitForFunction(() => messages.at(-1)?.rect?.w === 400);
  const hidden = () => page.waitForFunction(() => messages.at(-1)?.hide === true);
  await shown();
  assert.equal(await page.evaluate(() => messages.at(-1).dpr), 1.5);
  await page.evaluate(() => {
    const button = document.createElement("button");
    button.style = "position:fixed;left:43px;top:44px;width:20px;height:20px";
    document.body.append(button);
  });
  await hidden();
  await page.locator("button").evaluate(el => el.remove());
  await shown();
  await page.evaluate(() => { route.connection_id = "changed"; });
  await hidden();
  await page.evaluate(() => { route.connection_id = "test"; });
  await shown();
  await page.evaluate(() => stopDisplay());
  await hidden();
  assert.equal(await page.evaluate(() => document.querySelector("canvas").getContext("2d").getImageData(0,0,1,1).data[3]),255);
});
