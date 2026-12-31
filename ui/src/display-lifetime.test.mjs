import test from "node:test";
import assert from "node:assert/strict";
globalThis.window = {};
const {default: Display} = await import("../vendor/novnc/core/display.js");
const {default: BrowserDisplay} = await import("../vendor/novnc/core/cage-browser-display.js");
delete globalThis.window;

test("fullscreen Chromium avoids the exit hotspot after framebuffer scaling", () => {
  const d = Object.create(BrowserDisplay.prototype);
  d._target = {getBoundingClientRect: () => ({width: 800, height: 600})};
  d._fbWidth = 1200;
  d._fbHeight = 900;
  assert.equal(d.absY(0), 0); // ordinary browser surfaces
  for (const scale of [0.75, 1, 1.25, 1.5, 2, 2.125, 4]) {
    d.fullscreenScale = scale;
    assert.ok(d.absY(0) > 3 * scale);
    assert.ok(Math.floor(d.absY(0) / 4) > 3, "cover a pending guest scale of up to 4");
    assert.ok(Math.floor(d.absY(1) / scale) > 3);
    assert.equal(d.absX(0), 0);
    assert.equal(d.absY(20), 30);
    assert.equal(d.absY(599), 898);
  }
  d._target = {getBoundingClientRect: () => ({width: 0, height: 0})};
  assert.ok(d.absY(0) > 3 * d.fullscreenScale, "queued pointer while hiding or resizing");
  d._fbHeight = 0;
  assert.equal(d.absY(0), 0);
});

function display(t) {
  const canvas = () => ({width: 800, height: 600, getContext: () => ({})});
  globalThis.document = {createElement: canvas};
  globalThis.Image = class extends EventTarget {};
  t.after(() => { delete globalThis.document; delete globalThis.Image; });
  return new Display(canvas());
}

test("disconnect frees the queue, both canvases and a late frame", async (t) => {
  const d = display(t);
  let finish, closed = 0;
  const pending = {ready: false, promise: new Promise(resolve => {finish=resolve;})};
  d.videoFrame(0,0,1,1,pending);
  const flushed = d.flush();
  d.dispose();
  d.dispose();
  pending.frame = {close() {closed++;}};
  pending.ready = true;
  finish();
  await flushed;
  assert.equal(closed,1);
  assert.equal(d.pending(),false);
  assert.equal(d._target.width + d._backbuffer.width,0);
});

test("queued RFB blits copy only the rectangle at the view offset", (t) => {
  const d = display(t);
  d.imageRect(0,0,1,1,"image/png",new Uint8Array([1]));
  const data = Uint8Array.of(0,1,2,3,4,5,6,7,8,9,10,11);
  d.blitImage(0,0,1,1,data.subarray(4),4);
  data.fill(0);
  const copy = d._renderQ[1].data;
  d.dispose();
  assert.deepEqual([...copy],[8,9,10,11]);
});

test("image URLs live only until drawing or disconnect", (t) => {
  const d = display(t);
  let drawn=0;
  d.drawImage=()=>drawn++;
  const revoke=t.mock.method(URL,"revokeObjectURL");
  for (const action of ["load","dispose"]) {
    d.imageRect(0,0,1,1,"image/png",new Uint8Array([1]));
    const img=d._renderQ[0].img;
    assert.match(img.src,/^blob:/);
    if(action==="dispose") d.dispose();
    Object.assign(img,{width:1,height:1,complete:true});
    img.dispatchEvent(new Event("load"));
  }
  assert.equal(drawn,1);
  assert.equal(revoke.mock.callCount(),2);
});
