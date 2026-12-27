import { test } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import { readFile } from 'node:fs/promises';
import { resolve, sep } from 'node:path';
import { pathToFileURL } from 'node:url';

const enabled = process.env.CAGE_BROWSER_TEST_PLAYWRIGHT && process.env.CAGE_BROWSER_TEST_CHROMIUM;
test('direct surface preserves the RFB image and falls back once on loss', {skip: !enabled, timeout: 60000}, async t => {
  const { chromium } = await import(pathToFileURL(process.env.CAGE_BROWSER_TEST_PLAYWRIGHT));
  const root = resolve('ui/vendor/novnc');
  const server = http.createServer(async (req, res) => {
    const path = resolve(root, '.' + new URL(req.url, 'http://localhost').pathname);
    if (!path.startsWith(root + sep)) { res.end('<html></html>'); return; }
    try { res.setHeader('Content-Type', 'text/javascript'); res.end(await readFile(path)); }
    catch { res.writeHead(404); res.end(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => server.close());
  const browser = await chromium.launch({ executablePath: process.env.CAGE_BROWSER_TEST_CHROMIUM, headless: true });
  t.after(() => browser.close());
  for (const dpr of [1, 1.5, 2]) {
    const page = await browser.newPage({ deviceScaleFactor: dpr });
    page.on("console", msg => { if (msg.text().includes("INVALID_")) t.diagnostic(msg.text()); });
    await page.goto('http://127.0.0.1:' + server.address().port + '/');
    const result = await page.evaluate(async () => {
      const { browserDisplay } = await import('/core/ccbox-direct-display.js');
      const make = () => document.createElement('canvas');
      let failures = 0;
      const fail = () => failures++;
      const ordinary = browserDisplay(make(), fail, false);
      const denied = make();
      const get = denied.getContext.bind(denied);
      denied.getContext = (type, opts) => type === 'webgl2' ? null : get(type, opts);
      const fallback = browserDisplay(denied, fail, true);
      const compatible = [ordinary, fallback].every(d => d._backbuffer !== d._target);
      ordinary.dispose(); fallback.dispose();
      // Allow the browser's test software renderer only in this fixture.
      const target = make();
      const getContext = target.getContext.bind(target);
      let caveat;
      target.getContext = (kind, options) => {
        if (kind !== "webgl2") return getContext(kind, options);
        caveat = options.failIfMajorPerformanceCaveat;
        return getContext(kind, {...options, failIfMajorPerformanceCaveat:false});
      };
      document.body.append(target);
      const d = browserDisplay(target, fail, true);
      if (d._backbuffer !== target) throw Error('WebGL2 direct path not exercised');
      const validate = stage => {
        const code = getContext('webgl2').getError();
        if (code || d.failed) throw Error(stage + ' ' + code + ' ' + d.failed);
      };
      d.resize(8, 6);
      validate('init');
      d.fillRect(0, 0, 8, 6, [0, 0, 255]);
      const patch = make(); patch.width = 2; patch.height = 2;
      const ctx = patch.getContext('2d');
      ctx.fillStyle = 'rgba(255,0,0,0.5)'; ctx.fillRect(0,0,2,1);
      ctx.fillStyle = 'lime'; ctx.fillRect(0,1,2,1);
      const png = new Uint8Array(await (await new Promise(r => patch.toBlob(r))).arrayBuffer());
      d.imageRect(0, 0, 2, 2, 'image/png', png);
      const buffer = Uint8Array.of(8,7,6,5,4,3,2,1, 255,255,0,255, 255,0,255,255);
      d.blitImage(3,0,1,2,buffer.subarray(4),4);
      buffer.fill(0);
      d.copyImage(0,0,1,1,4,2);
      await d.flush();
      validate('after copy');
      d.flip();
      const pixels = () => {
        const frame = d.getImageData();
        return [[0,0],[0,1],[1,1],[1,2],[3,0],[4,2],[7,5]].map(([x,y]) =>
          Array.from(frame.data.slice(4*(frame.width*y+x), 4*(frame.width*y+x+1))));
      };
      const before = pixels();
      d.resize(12, 10);
      validate('resize');
      const after = pixels();
      target.style.width = '6px'; target.style.height = '5px';
      const coords = [d.absX(4.5), d.absY(2.5)];
      const frame = new VideoFrame(patch, {timestamp:1});
      d.videoFrame(6,3,1,2,{ready:true,frame});
      d.flip();
      const video = d.getImageData().data.slice((4*12+6)*4,(4*12+7)*4);
      const gl = getContext("webgl2");
      gl.getExtension('WEBGL_lose_context').loseContext();
      for (let i = 0; i < 100 && !failures; i++) await new Promise(r=>setTimeout(r,10));
      d.dispose(); d.dispose();
      const retry = browserDisplay(make(),fail,true);
      const buffered = retry._backbuffer !== retry._target;
      retry.dispose();
      return {compatible, caveat, before, after, coords, failures, buffered, video:Array.from(video), released:target.width===0};
    });
    assert.equal(result.compatible && result.caveat && result.buffered && result.released, true);
    assert.equal(result.failures, 1);
    assert.deepEqual(result.coords, [9,5]);
    assert.deepEqual(result.before, result.after);
    assert.deepEqual(result.video,[0,255,0,255]);
    const mix = result.before[0];
    assert.ok(Math.abs(mix[0]-128)<=1 && mix[1]===0 && Math.abs(mix[2]-127)<=1 && mix[3]===255);
    assert.deepEqual(result.before, [mix,[0,255,0,255],mix,[0,255,0,255],[255,255,0,255],[255,0,255,255],[0,0,255,255]]);
    await page.close();
  }
});
