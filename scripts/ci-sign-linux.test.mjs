import assert from 'node:assert/strict';
import { createHash, generateKeyPairSync } from 'node:crypto';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { signCandidate } from './ci-sign-linux.mjs';
import { verifySignature } from './linux-signature.mjs';

const deb = 'CCBox-1.3.1-linux-amd64.deb';
const source = 'mihomo-v1.19.33-source.tar.gz';
const sha = data => createHash('sha256').update(data).digest('hex');
const { privateKey, publicKey } = generateKeyPairSync('ed25519');
const encodedKey = privateKey.export({ type: 'pkcs8', format: 'der' }).toString('base64');
const options = { version: '1.3.1', ref: 'f'.repeat(40), mode: 'lite', publicKey, encodedKey };

async function fixture(t, mode = 'lite') {
  const dir = await mkdtemp(join(tmpdir(), 'ccbox-sign-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const put = (name, data) => writeFile(join(dir, name), data);
  await put(deb, 'package');
  await put(source, 'source');
  await put('SHA256SUMS', sha('package') + '  ' + deb + '\n' + sha('source') + '  ' + source + '\n');
  await put('build-metadata.json', JSON.stringify({
    schema: 1, platform: 'linux', version: options.version, commitSha: options.ref,
    mode: mode === 'update' ? undefined : mode,
  }));
  return { dir, put, signature: join(dir, deb + '.sig') };
}

for (const mode of ['lite', 'full', 'update']) {
  test('signs and verifies ' + mode + ' without changing the package or manifest', async t => {
    const { dir, signature } = await fixture(t, mode);
    const sums = await readFile(join(dir, 'SHA256SUMS'));
    await signCandidate(dir, { ...options, mode });
    const sig = await readFile(signature);
    verifySignature(publicKey, deb, sha('package'), sig);
    assert.throws(() => verifySignature(publicKey, deb, sha('different'), sig));
    assert.deepEqual(await readFile(join(dir, 'SHA256SUMS')), sums);
    assert.equal(await readFile(join(dir, deb), 'utf8'), 'package');
    await assert.rejects(signCandidate(dir, { ...options, mode }));
    assert.deepEqual(await readFile(signature), sig);
  });
}

test('rejects wrong identity, missing key or wrong signing key before emitting any signature', async t => {
  const { dir, signature } = await fixture(t);
  for (const bad of [{ version: '1.3.2' }, { ref: 'a'.repeat(40) }, { mode: 'full' },
    { encodedKey: '' }, { encodedKey: 'invalid' }, { publicKey: generateKeyPairSync('ed25519').publicKey }]) {
    await assert.rejects(signCandidate(dir, { ...options, ...bad }));
    await assert.rejects(readFile(signature), { code: 'ENOENT' });
  }
});

for (const name of [deb, source, 'SHA256SUMS', 'unexpected.deb']) {
  test('refuses modified candidate file ' + name, async t => {
    const { dir, signature, put } = await fixture(t);
    await put(name, 'invalid');
    await assert.rejects(signCandidate(dir, options));
    await assert.rejects(readFile(signature), { code: 'ENOENT' });
  });
}
