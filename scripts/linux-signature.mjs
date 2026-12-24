// Offline signing and shared verification. The isolated Actions job uses ci-sign-linux.mjs.
import { createHash, createPrivateKey, createPublicKey, generateKeyPairSync, sign, verify } from 'node:crypto';
import { createReadStream } from 'node:fs';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { basename, join, resolve } from 'node:path';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

const pinned = new URL('../internal/linuxsignature/ccbox-linux.pem', import.meta.url);
const pkg = /^CCBox-(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)-linux-amd64\.deb$/;

function keyStore() {
  if (process.platform !== 'win32') throw new Error('Use the Windows release account for offline signing');
  return join(process.env.LOCALAPPDATA, 'CCBox', 'ReleaseSigning');
}

function protect(input, decrypt = false) {
  const shell = join(process.env.SystemRoot, 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe');
  const operation = decrypt ? 'Unprotect' : 'Protect';
  const script = `
    $ErrorActionPreference = 'Stop'
    Add-Type -AssemblyName System.Security
    $data = [Convert]::FromBase64String([Console]::In.ReadToEnd())
    $result = [Security.Cryptography.ProtectedData]::${operation}($data, $null, [Security.Cryptography.DataProtectionScope]::CurrentUser)
    [Console]::Write([Convert]::ToBase64String($result))
  `;
  return Buffer.from(execFileSync(shell, ['-NoProfile', '-NonInteractive', '-Command', script],
    { input: input.toString('base64'), encoding: 'ascii', windowsHide: true }), 'base64');
}

async function init() {
  const dir = keyStore();
  await readFile(pinned).then(() => { throw new Error('Public key already pinned'); },
    e => { if (e.code !== 'ENOENT') throw e; });
  await mkdir(dir, { recursive: true });
  const { privateKey, publicKey } = generateKeyPairSync('ed25519');
  const der = privateKey.export({ type: 'pkcs8', format: 'der' });
  const encrypted = protect(der);
  if (!protect(encrypted, true).equals(der)) throw new Error('DPAPI self-test failed');
  der.fill(0);
  await writeFile(join(dir, 'linux-ed25519.dpapi'), encrypted, { flag: 'wx' });
  await writeFile(pinned, publicKey.export({ type: 'spki', format: 'pem' }), { flag: 'wx' });
}

export function signatureMessage(name, digest) {
  if (!pkg.test(name) || !/^[0-9a-f]{64}$/.test(digest)) throw new Error('Invalid Linux release identity');
  return Buffer.from(`${digest}  ${name}\n`);
}

export function verifySignature(publicKey, name, digest, signature) {
  if (publicKey.asymmetricKeyType !== 'ed25519' || signature.length !== 64 ||
      !verify(null, signatureMessage(name, digest), publicKey, signature)) throw new Error('Invalid CCBox Linux signature');
}

async function main([operation, file, expected, ...extra]) {
  if (operation === 'init' && !file) return init();
  if (!file || extra.length || !((operation === 'sign' && expected) || (operation === 'verify' && !expected))) {
    throw new Error('Usage: linux-signature.mjs init | sign PACKAGE EXPECTED_SHA256 | verify PACKAGE');
  }
  const name = basename(file);
  const publicKey = createPublicKey(await readFile(pinned));
  const hash = createHash('sha256');
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  const digest = hash.digest('hex');
  if (operation === 'sign') {
    const version = (await readFile(new URL('../VERSION', import.meta.url), 'utf8')).trim();
    if (name !== `CCBox-${version}-linux-amd64.deb` || expected !== digest) throw new Error('Unexpected package version or SHA-256');
    const message = signatureMessage(name, digest);
    const der = protect(await readFile(join(keyStore(), 'linux-ed25519.dpapi')), true);
    const key = createPrivateKey({ key: der, format: 'der', type: 'pkcs8' });
    der.fill(0);
    const signature = sign(null, message, key);
    verifySignature(publicKey, name, digest, signature);
    await writeFile(file + '.sig', signature, { flag: 'wx' });
  }
  verifySignature(publicKey, name, digest, await readFile(file + '.sig'));
  console.log('Verified CCBox Linux Ed25519', name, digest);
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  main(process.argv.slice(2)).catch(err => { console.error(err.message); process.exitCode = 1; });
}
