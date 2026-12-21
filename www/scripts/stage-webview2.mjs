import { createReadStream } from 'node:fs';
import { createHash } from 'node:crypto';
import { mkdir, open, readFile, rename, rm } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// Keep the mirror byte-for-byte identical to the installer pinned in the Windows build.
function validatePin(pin) {
  if (!/^[a-f0-9]{64}$/.test(pin.hash) || !Number.isSafeInteger(pin.size) || pin.size <= 0 ||
      pin.file !== 'MicrosoftEdgeWebView2RuntimeInstallerX64.exe' ||
      new URL(pin.url).origin !== 'https://msedge.sf.dl.delivery.mp.microsoft.com') {
    throw new Error('Invalid WebView2 dependency');
  }
}

async function verifyBytes(body, pin, output) {
  const sha = createHash('sha256');
  let size = 0;
  for await (const chunk of body) {
    size += chunk.byteLength;
    if (size > pin.size) throw new Error('WebView2 exceeds pinned size');
    sha.update(chunk);
    if (output) await output.writeFile(chunk);
  }
  if (size !== pin.size || sha.digest('hex') !== pin.hash) throw new Error('WebView2 integrity check failed');
}

export async function verifyStagedWebView2(root, pin) {
  validatePin(pin);
  const file = join(root, 'downloads', 'webview2', pin.hash, pin.file);
  await verifyBytes(createReadStream(file), pin);
}

export async function verifyWebView2(pin, request = fetch) {
  validatePin(pin);
  const url = 'https://ccbox.org/downloads/webview2/' + pin.hash + '/' + pin.file;
  const response = await request(url, { redirect: 'error', signal: AbortSignal.timeout(600_000) });
  if (response.status !== 200) throw new Error('CCBox WebView2 returned HTTP ' + response.status);
  await verifyBytes(response.body, pin);
  console.log('Verified CCBox WebView2 download at ' + url);
}

export async function stageWebView2(root, pin, request = fetch) {
  validatePin(pin);
  const dir = join(root, 'downloads', 'webview2', pin.hash);
  const target = join(dir, pin.file);
  const tmp = target + '.part';
  await mkdir(dir, { recursive: true });
  const response = await request(pin.url, { redirect: 'error', signal: AbortSignal.timeout(600_000) });
  if (response.status !== 200) throw new Error(`Microsoft WebView2 returned HTTP ${response.status}`);
  const output = await open(tmp, 'wx');
  try {
    try {
      await verifyBytes(response.body, pin, output);
    } finally {
      await output.close();
    }
    await rename(tmp, target);
    console.log(`Verified WebView2 mirror at ${target}`);
  } finally {
    await rm(tmp, { force: true });
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const { webview2 } = JSON.parse(await readFile(new URL('../../packaging/windows/dependencies.json', import.meta.url)));
  if (process.argv[2] === '--verify-live') await verifyWebView2(webview2);
  else if (process.argv[2] === '--verify-staged') await verifyStagedWebView2(resolve(process.argv[3] ?? 'www/dist'), webview2);
  else await stageWebView2(resolve(process.argv[2] ?? 'www/dist'), webview2);
}
