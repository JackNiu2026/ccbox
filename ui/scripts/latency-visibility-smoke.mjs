import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || "playwright");
const browser = await chromium.launch({ executablePath: process.env.CAGE_TEST_BROWSER_PATH });
try {
  const page = await browser.newPage();
  const origin = process.env.CAGE_UI_URL || "http://127.0.0.1:5173";
  await page.route("**/latency-test", route => route.fulfill({ contentType: "text/html", body: "<main></main>" }));
  await page.goto(origin + "/latency-test");
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.evaluate(async () => {
    window.measures = 0;
    window.fetch = async url => {
      const result = String(url).endsWith("/proxy/delay") ?
        { delay: ++window.measures } : { running: true, active: true, selected: "test", revision: 1 };
      return Response.json(result);
    };
    const { NetworkLatency } = await import("/src/network-latency.jsx");
    const { React, createRoot } = await import("/scripts/latency-fixture.mjs");
    const root = createRoot(document.querySelector("main"));
    window.render = revision => root.render(React.createElement(NetworkLatency, { enabled: true, selected: "test", revision }));
    window.render(1);
  });
  const count = () => page.evaluate(() => window.measures);
  const visible = async value => {
    await page.evaluate(show => {
      window.cageWindowVisible = show;
      window.dispatchEvent(new Event("cage-window-visibility"));
    }, value);
    await page.evaluate(() => new Promise(resolve => {
      const channel = new MessageChannel();
      channel.port1.onmessage = () => resolve();
      channel.port2.postMessage(true);
    }));
  };
  await page.locator(".status-latency").getByText("1 ms").waitFor({timeout:5000});
  for (let cycle = 0; cycle < 60; cycle++) {
    await visible(false);
    await page.clock.runFor(2000);
    await visible(true);
    await page.clock.runFor(3000);
    if (cycle === 0) assert.equal(await count(), 1);
  }
  assert.equal(await count(), 11);
  await visible(false);
  await page.clock.runFor(90000);
  assert.equal(await count(), 11);
  await visible(true);
  await page.getByText("12 ms").waitFor({timeout:3000});
  await page.evaluate(() => document.querySelector("button").click());
  await page.getByText("13 ms").waitFor({timeout:3000});
  await page.evaluate(() => window.render(2));
  await page.getByText("14 ms").waitFor({timeout:3000});
  console.log("PASS: 60 visibility cycles in five minutes, 11 probes including initial, overdue resume, manual and revision refresh");
} finally {
  await browser.close();
}
