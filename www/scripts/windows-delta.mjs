import { createHash } from 'node:crypto';
import { createWriteStream } from 'node:fs';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pipeline } from 'node:stream/promises';
import { compareVersions } from '../../scripts/release-version.mjs';

const origin = 'https://ccbox.org/downloads/';
const maxSetup = 512 * 1024 * 1024;
const stable = /^\d+\.\d+\.\d+$/;
const sha = /^sha256:[a-f0-9]{64}$/;

// URLs are constructed from canonical versions, never followed from the feed.
async function* chunks(fetcher, url, limit, exact = true) {
  const response = await fetcher(url, {redirect:'error', signal:AbortSignal.timeout(300000)});
  if (response.status !== 200 || !response.body) throw Error('Unavailable Windows base asset: ' + url);
  let length = 0;
  for await (const chunk of response.body) {
    length += chunk.length;
    if (length > limit) throw Error('Oversized Windows base asset: ' + url);
    yield chunk;
  }
  if (!length || (exact && length !== limit)) throw Error('Incomplete Windows base asset: ' + url);
}

async function text(...args) {
  const parts = [];
  for await (const part of chunks(...args)) parts.push(part);
  return Buffer.concat(parts).toString('utf8');
}

// Only approved, automatic Windows host releases can seed an automatic patch.
// Process one archive at a time and never execute or unpack the previous setup.
export async function* publishedWindowsBases(target, fetcher = fetch) {
  const feed = JSON.parse(await text(fetcher, origin+'updates.json', 4 << 20, false));
  if (!Array.isArray(feed)) throw Error('Invalid CCBox update feed');
  const releases = new Map();
  for (const entry of feed) {
    if (entry.draft || entry.prerelease || !entry.tag_name?.startsWith('v')) continue;
    const version = entry.tag_name.slice(1);
    if (!stable.test(version) || version.length > 64 || compareVersions(version,target) >= 0) continue;
    const name = 'CCBox-'+version+'-windows-amd64-setup.exe';
    const assets = entry.assets.filter(a => a.name === name);
    if (!assets.length || assets.every(a => a.manual)) continue;
    const sums = entry.assets.filter(a => a.name === 'SHA256SUMS');
    const base = origin+version+'/';
    const valid = (a,max) => !a.manual && a.state === 'uploaded' && a.browser_download_url === base+a.name &&
      Number.isSafeInteger(a.size) && a.size > 0 && a.size <= max;
    if (releases.has(version) || assets.length !== 1 || sums.length !== 1 ||
        !valid(assets[0],maxSetup) || !valid(sums[0],65536)) throw Error('Invalid Windows base metadata for '+version);
    releases.set(version, {setup:assets[0], sums:sums[0]});
  }
  const versions = [...releases.keys()].sort((a,b)=>compareVersions(b,a)).slice(0,3);
  for (const version of versions) {
    const {setup, sums} = releases.get(version);
    const list = await text(fetcher, sums.browser_download_url, sums.size);
    const lines = list.trim().split(/\r?\n/).map(line=>line.trim().split(/\s+/)).filter(parts=>parts[1]===setup.name);
    if (lines.length !== 1 || lines[0].length !== 2 || !sha.test('sha256:'+lines[0][0]) ||
        (setup.digest && setup.digest !== 'sha256:'+lines[0][0]) ||
        (sums.digest && sums.digest !== 'sha256:'+createHash('sha256').update(list).digest('hex')))
      throw Error('Invalid Windows base checksums for '+version);
    const dir = await mkdtemp(join(tmpdir(),'ccbox-delta-'));
    try {
      const path = join(dir,setup.name);
      const hash = createHash('sha256');
      await pipeline(chunks(fetcher,setup.browser_download_url,setup.size), async function* (source) {
        for await (const part of source) { hash.update(part); yield part; }
      },createWriteStream(path,{flags:'wx',mode:0o600}));
      if (hash.digest('hex') !== lines[0][0]) throw Error('Windows base digest mismatch for '+version);
      yield path;
    } finally {
      await rm(dir,{recursive:true,force:true});
    }
  }
}

export function validateWindowsDeltas(version, assets) {
  const setup = assets.find(a=>a.name==='CCBox-'+version+'-windows-amd64-setup.exe');
  const patches = new Map();
  const prefix = 'CCBox-'+version+'-windows-amd64-from-';
  for (const patch of assets.filter(a=>a.name.endsWith('.delta'))) {
    const from = patch.name.slice(prefix.length,-6);
    if (!setup || setup.manual || setup.state !== 'uploaded' || setup.size > maxSetup ||
        !patch.name.startsWith(prefix) || !stable.test(from) || compareVersions(from,version) >= 0 ||
        patches.has(patch.name) || patch.manual || patch.state !== 'uploaded' ||
        patch.browser_download_url !== origin+version+'/'+patch.name || !sha.test(patch.digest) ||
        !sha.test(patch.base_digest) || !Number.isSafeInteger(patch.size) ||
        patch.size < 88 || patch.size > Math.floor(setup.size*4/5))
      throw Error('Invalid Windows delta asset: '+patch.name);
    patches.set(patch.name,patch);
  }
  return patches;
}
