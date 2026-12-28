// Two disposable Chromium profiles, with no CCBox controller or user data.
// Wheel input and screen updates both travel over the patched RFB client.
import { createRequire } from "node:module";
import assert from "node:assert/strict";
import { setTimeout as sleep } from "node:timers/promises";
const { chromium } = createRequire(import.meta.url)("playwright");
const password = process.env.CCBOX_FIXTURE_PASSWORD;
assert.ok(password);
delete process.env.CCBOX_FIXTURE_PASSWORD;
const executablePath = "/usr/bin/google-chrome";
const guest = await chromium.launch({ executablePath, headless: false,
  args: ["--window-position=0,0", "--window-size=1024,768", "--disable-session-crashed-bubble"] });
let viewer;
try {
  const page = await guest.newPage({viewport: null});
  await page.setContent(`<style>body{margin:0} section{height:256px;font:48px sans-serif}</style>
    <main></main><script>
    const root=document.querySelector("main");
    for(let i=0;i<256;i++) {
      const section=document.createElement("section");
      section.style.background="hsl("+(i*113%360)+" 80% 72%)";
      section.textContent="CCBox · "+i;
      root.append(section);
    }
    </script>`);
  viewer = await chromium.launch({ executablePath });
  const client = await viewer.newPage({viewport: {width:1024, height:768}});
  const failures = [];
  client.on("pageerror", e => failures.push(e.message));
  await client.goto("http://127.0.0.1:16080/");
  await client.evaluate(async password => {
    const {default: RFB} = await import("/core/rfb.js");
    document.body.replaceChildren();
    document.body.style.cssText = "margin:0;height:100vh";
    window.runState = { connected: false, errors: 0, backlog: 0 };
    const rfb = window.client = new RFB(document.body, "ws://127.0.0.1:16080/websockify", {
      credentials: {password}, cageBrowserDisplay: true, ccboxLocalBrowser: true
    });
    rfb.qualityLevel = 8;
    rfb.compressionLevel = 2;
    rfb.addEventListener("connect", () => runState.connected = true);
    rfb.addEventListener("disconnect", () => runState.errors++);
    rfb.addEventListener("ccboxdisplaybacklog", () => runState.backlog++);
  }, password);
  await client.waitForFunction(() => runState.connected, null, {timeout: 15000});
  await client.mouse.move(510, 410);
  let steps = 0, changes = 0, maxDelay = 0, direction = 1, last = "";
  const start = Date.now();
  let lastFrame = start, lastInput = start, previous = 0, next = 0;
  while (Date.now() - start < 31 * 60000) {
    await client.mouse.wheel(0, direction * 120);
    await sleep(220);
    const y = await page.evaluate(() => scrollY);
    const current = await client.evaluate(() => {
      const ctx = document.querySelector("canvas").getContext("2d");
      const sample = [140, 260, 410, 590].map(y => ctx.getImageData(400, y, 1, 1).data.join(","));
      return {...runState, pixels: sample.join("/"), bytes: client._sock._rQlen - client._sock._rQi};
    });
    const now = Date.now();
    assert.equal(current.errors, 0, "RFB disconnected");
    assert.deepEqual(failures, []);
    if (y !== previous) { lastInput = now; previous = y; }
    if (y > 54000) direction = -1;
    if (y < 4000) direction = 1;
    if (current.pixels !== last) {
      maxDelay = Math.max(maxDelay, now - lastFrame);
      last = current.pixels;
      lastFrame = now;
      changes++;
    }
    assert.ok(now - lastInput < 10000, "wheel stopped reaching Chromium");
    assert.ok(now - lastFrame < 10000, "viewer stopped presenting new scroll positions");
    steps++;
    if (now >= next) {
      console.log({seconds: Math.round((now-start)/1000), steps, changes, maxDelay,
        backlog: current.backlog, unread: current.bytes, y});
      next = now + 60000;
    }
  }
  assert.ok(steps > 3000 && changes > 1000);
  console.log("PASS 31-minute Chromium / TigerVNC scroll", {steps, changes, maxDelay});
} finally {
  await viewer?.close();
  await guest.close();
}
