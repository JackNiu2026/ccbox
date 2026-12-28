import test from "node:test";
import assert from "node:assert/strict";
import { displaySession, displayRect, sameLocalRoute } from "./native-display.mjs";

test("local gateway uses a random generation and rejects stale routes", () => {
  const local = { mode: "local", connection_id: "nonce-33" };
  assert.equal(sameLocalRoute(local, "nonce-33"), true);
  assert.equal(sameLocalRoute(local, "nonce-32"), false);
  assert.equal(sameLocalRoute({ ...local, mode: "remote" }, "nonce-33"), false);
});

test("native surfaces require a local authenticated display identity", () => {
  const id = "a".repeat(32);
  const name = "ccbox-gpu-" + id + "-0";
  assert.equal(displaySession(name, "local"),id);
  for (const bad of ["gpu-head-0", name+"x", name.replace("-0","-9"), "", name.toUpperCase()])
    assert.equal(displaySession(bad, "local"), null);
  assert.equal(displaySession(name, "remote"), null);
});
test("no native layer across tabs, locked dialogs, or empty pages", () => {
  const canvas = {x:8.5,y:2,width:400,height:200};
  const clip = {x:12,y:0,width:320,height:240};
  const box = displayRect(canvas,clip,1.5,true);
  assert.equal(box.clip.x,12);
  assert.equal(box.rect.x,8.5);
  assert.equal(box.dpr,1.5);
  assert.equal(displayRect(canvas,clip,1.5,false).hide,true);
  assert.equal(displayRect(canvas,{...clip,x:600},1.5,true).hide,true);
});
