import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

test("Linux software fallback never invokes the WebCodecs H264 probe", async () => {
  const source = readFileSync(new URL("../vendor/novnc/core/util/browser.js", import.meta.url), "utf8");
  const probe = source.match(/async function _checkWebCodecsH264DecodeSupport\(\) \{[\s\S]*?\n\}/)[0];
  let calls = 0;
  const VideoDecoder = { isConfigSupported: async () => { calls++; return { supported: false }; } };
  const context = { window: { VideoDecoder }, VideoDecoder, ccboxDisableH264Probe: true };
  const run = () => vm.runInNewContext(`(${probe})()`, context);
  assert.equal(await run(), false);
  assert.equal(calls, 0);
  context.ccboxDisableH264Probe = false;
  assert.equal(await run(), false);
  assert.equal(calls, 1);
});
