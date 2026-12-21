import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { stageWebView2, verifyWebView2, verifyStagedWebView2 } from './stage-webview2.mjs';

test('stage only the exact pinned Microsoft file at the URL used by Lite', async t => {
  const root = await mkdtemp(join(tmpdir(), 'ccbox-mirror-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const { webview2 } = JSON.parse(await readFile(new URL('../../packaging/windows/dependencies.json', import.meta.url)));
  const data = Buffer.from('runtime');
  const hash = createHash('sha256').update(data).digest('hex');
  const pin = { ...webview2, size: data.length, hash };
  const target = join(root, 'downloads', 'webview2', hash, pin.file);
  for (const invalid of [new Response('', { status: 404 }), new Response('cut'), new Response('invalid'), new Response('too many')]) {
    await assert.rejects(stageWebView2(root, pin, async () => invalid));
    await assert.rejects(readFile(target), { code: 'ENOENT' });
  }
  await stageWebView2(root, pin, async url => {
    assert.equal(url, webview2.url);
    return new Response(data);
  });
  assert.deepEqual(await readFile(target), data);
  await verifyStagedWebView2(root, pin);
  await writeFile(target, 'changed');
  await assert.rejects(verifyStagedWebView2(root, pin), /integrity/);
  await verifyWebView2(pin, async url => {
    assert.equal(url, 'https://ccbox.org/downloads/webview2/' + hash + '/' + pin.file);
    return new Response(data);
  });
  await assert.rejects(verifyWebView2(pin, async () => new Response('', {status:404})), /404/);
  await assert.rejects(verifyWebView2(pin, async () => new Response('changed')), /integrity/);
  await assert.rejects(stageWebView2(root, { ...pin, file: '../bad.exe' }, async () => new Response(data)));
  await assert.rejects(stageWebView2(root, { ...pin, url: 'https://example.org/bad.exe' }, async () => new Response(data)));
});
