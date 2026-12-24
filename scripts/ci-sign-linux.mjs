// Only run the signer from the dispatching main revision. Candidate files are data.
import { createHash, createPrivateKey, createPublicKey, sign } from 'node:crypto';
import { createReadStream } from 'node:fs';
import { readFile, readdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { signatureMessage, verifySignature } from './linux-signature.mjs';
import { readManifest } from './prepare-release-assets.mjs';
import { selectReleasePackages } from './release-version.mjs';

export async function signCandidate(dir, { version, ref, mode, publicKey, encodedKey }) {
  if (!/^[a-f0-9]{40}$/.test(ref) || !encodedKey) throw new Error('Missing signing key or invalid build ref');
  const name = 'CCBox-' + version + '-linux-amd64.deb';
  const files = await readdir(dir, { withFileTypes: true });
  if (files.length !== 4 || !files.every(file => file.isFile())) throw new Error('Unexpected Linux candidate files');
  const metadata = JSON.parse(await readFile(join(dir, 'build-metadata.json'), 'utf8'));
  selectReleasePackages('linux', [metadata], { version, ref });
  if ((metadata.mode ?? 'update') !== mode || metadata.unsigned) throw new Error('Unexpected Linux edition');
  const entries = await readManifest(dir);
  if (entries.size !== 2 || !entries.has(name) ||
      ![...entries.keys()].some(file => /^mihomo-v[0-9.]+-source\.tar\.gz$/.test(file))) {
    throw new Error('Expected one DEB and corresponding source');
  }
  for (const [file, expected] of entries) {
    const hash = createHash('sha256');
    for await (const data of createReadStream(join(dir, file))) hash.update(data);
    if (hash.digest('hex') !== expected) throw new Error('Linux candidate checksum mismatch');
  }
  const digest = entries.get(name);
  const message = signatureMessage(name, digest);
  const der = Buffer.from(encodedKey, 'base64');
  let key;
  try {
    key = createPrivateKey({ key: der, format: 'der', type: 'pkcs8' });
  } finally {
    der.fill(0);
  }
  if (key.asymmetricKeyType !== 'ed25519') throw new Error('Expected an Ed25519 key');
  const signature = sign(null, message, key);
  verifySignature(publicKey, name, digest, signature);
  await writeFile(join(dir, name + '.sig'), signature, { flag: 'wx' });
}

async function main() {
  const { GITHUB_REPOSITORY, GITHUB_REF, GITHUB_EVENT_NAME, BUILD_REF, PACKAGE_MODE, PACKAGE_VERSION } = process.env;
  if (GITHUB_REPOSITORY !== 'JackNiu2026/ccbox' || GITHUB_REF !== 'refs/heads/main' ||
      GITHUB_EVENT_NAME !== 'workflow_dispatch') throw new Error('Linux signing requires a main release dispatch');
  const publicKey = createPublicKey(await readFile(new URL('../internal/linuxsignature/ccbox-linux.pem', import.meta.url)));
  await signCandidate(process.argv[2], {
    version: PACKAGE_VERSION, ref: BUILD_REF, mode: PACKAGE_MODE, publicKey,
    encodedKey: process.env.CCBOX_LINUX_ED25519_PKCS8,
  });
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  main().catch(err => { console.error(err.message); process.exitCode = 1; });
}
