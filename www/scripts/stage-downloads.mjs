import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createHash, randomUUID } from 'node:crypto';
import { mkdir, readFile, rename, rmdir, stat, unlink, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';
import { prepareReleaseAssets } from '../../scripts/prepare-release-assets.mjs';
import { publishedWindowsBases, validateWindowsDeltas } from './windows-delta.mjs';

const site = fileURLToPath(new URL('../', import.meta.url));
const metadataFile = siteDirectory => join(siteDirectory, 'src', 'data', 'local-release.json');
export const upstreamReleaseURL = /(?:https?:)?\/\/(?:[\w-]+\.)*(?:github\.com|github\.io|github\.dev|githubusercontent\.com|githubassets\.com|git\.io|gh\.io|claude-cage\.com|fuck-claude\.vercel\.app)\b/i;

export async function readSiteRelease(siteDirectory = site, baseline) {
  try {
    return JSON.parse(await readFile(metadataFile(siteDirectory), 'utf8'));
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    return baseline ?? JSON.parse(await readFile(join(siteDirectory, 'src', 'data', 'release.json'), 'utf8'));
  }
}

// Platforms whose build-metadata.json marks an unsigned preview.
async function unsignedPlatforms(inputs) {
  const found = new Set();
  for (const input of inputs) {
    let record;
    try {
      record = JSON.parse(await readFile(join(resolve(input), 'build-metadata.json'), 'utf8'));
    } catch (error) {
      if (error.code === 'ENOENT') continue;
      throw error;
    }
    if (record.unsigned === true) {
      if (!['windows', 'macos', 'macos-intel'].includes(record.platform)) throw new Error(`Unsigned preview is not allowed for ${record.platform}`);
      found.add(record.platform);
    }
  }
  return found;
}

// Keep canonical filenames (notably Linux's signed basename) in distinct
// directories. Only the legacy/update directory supplies the updater feed.
async function groupInputs(inputs) {
  const groups = { update: [], lite: [], full: [] };
  for (const input of inputs) {
    let record = {};
    try {
      record = JSON.parse(await readFile(join(input, 'build-metadata.json'), 'utf8'));
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
    const mode = record.mode ?? 'update';
    if (!Object.hasOwn(groups, mode)) throw new Error('Unknown package mode');
    if (mode !== 'update' && groups[mode].some(p => p.platform === record.platform)) throw new Error('Duplicate manual package');
    groups[mode].push({ input, platform: record.platform });
  }
  return groups;
}

export async function stageDownloads({ inputs, notes, siteDirectory = site, requireLinuxSignature = true, windowsBase, windowsAutoBase = false, fetcher }) {
  if (windowsBase && windowsAutoBase) throw Error('Select either published or local Windows bases');
  const version = (await readFile(new URL('../../VERSION', import.meta.url), 'utf8')).trim();
  if (!/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(version)) throw new Error('Invalid repository VERSION');
  if (!notes) throw new Error('Provide the CCBox release notes with --notes');
  const releaseNotes = (await readFile(notes, 'utf8')).trim();
  if (!releaseNotes) throw new Error('Release notes must not be empty');
  if (upstreamReleaseURL.test(releaseNotes)) throw new Error('Release notes contain an upstream URL');

  const output = join(siteDirectory, 'public', 'downloads', version);
  const manifest = metadataFile(siteDirectory);
  await mkdir(dirname(manifest), { recursive: true });
  if (!inputs?.length) throw new Error('No packages');
  const groups = await groupInputs(inputs);
  const updates = groups.update.map(p => p.input);
  const result = updates.length
    ? await prepareReleaseAssets({ inputs: updates, output, requireLinuxSignature })
    : { version, directory: output, assets: [] };
  if (!updates.length) {
    await mkdir(dirname(output), { recursive: true });
    await mkdir(output);
  }
  const staged = [];
  const notesName = 'release-notes.txt';
  const temporaryManifest = join(dirname(manifest), `.local-release-${randomUUID()}.tmp`);
  const base = `/downloads/${version}/`;
  try {
    let sums = updates.length ? await readFile(join(output, 'SHA256SUMS'), 'utf8') : '';
    const metadata = { version, releaseURL: base + notesName };
    const installers = {
      downloadURL: `CCBox-${version}-macos-arm64.dmg`,
      macosIntelDownloadURL: `CCBox-${version}-macos-amd64.dmg`,
      windowsDownloadURL: `CCBox-${version}-windows-amd64-setup.exe`,
      linuxDownloadURL: `CCBox-${version}-linux-amd64.deb`,
      androidDownloadURL: `CCBox-${version}-android-arm64.apk`,
    };
    // Unsigned Windows and macOS packages are listed as labelled previews.
    const unsigned = await unsignedPlatforms(updates);
    const previewKeys = {
      downloadURL: ['macos', 'macosPreview'],
      macosIntelDownloadURL: ['macos-intel', 'macosIntelPreview'],
      windowsDownloadURL: ['windows', 'windowsPreview'],
    };
    const updateAssets = [];
    for (const [key, name] of Object.entries(installers)) {
      if (!result.assets.includes(name)) continue;
      const [platform, previewKey] = previewKeys[key] ?? [];
      const isPreview = unsigned.has(platform);
      if (isPreview) metadata[previewKey] = { version, downloadURL: base + name, releaseURL: base + notesName };
      else metadata[key] = base + name;
      updateAssets.push({
        name, size: (await stat(join(output, name))).size,
        browser_download_url: 'https://ccbox.org' + base + name,
        state: 'uploaded', ...(isPreview ? { manual: true } : {}),
      });
    }
    const setup = updateAssets.find(asset => asset.name === installers.windowsDownloadURL);
    if (windowsBase && (!setup || setup.manual)) throw new Error('Windows delta requires an automatic Windows release package');
    const bases = windowsBase ? [windowsBase] : windowsAutoBase && setup && !setup.manual
      ? publishedWindowsBases(version, fetcher) : [];
    for await (const previous of bases) {
      const {stdout} = await promisify(execFile)('go', [
        'run', './cmd/ccbox-delta', resolve(previous), resolve(output, setup.name),
      ], {cwd: fileURLToPath(new URL('../../', import.meta.url))});
      const patch = JSON.parse(stdout);
      // The builder omits patches that would save less than a fifth.
      if (patch.name) {
        result.assets.push(patch.name);
        sums = sums.trimEnd() + '\n' + patch.digest.slice('sha256:'.length) + '  ' + patch.name + '\n';
        if (Buffer.byteLength(sums) > 65536) throw new Error('Update checksum list too large');
        await writeFile(join(output, 'SHA256SUMS'), sums);
        updateAssets.push(patch);
      }
    }
    const patches = validateWindowsDeltas(version, updateAssets);
    if (windowsAutoBase && setup && !setup.manual) {
      console.log('Windows incremental updates:', patches.size ? [...patches.keys()].join(', ') : 'no eligible base or sufficient savings, retaining full host only');
    }
    if (updateAssets.length) {
      updateAssets.push({
        name: 'SHA256SUMS', size: Buffer.byteLength(sums),
        browser_download_url: 'https://ccbox.org' + base + 'SHA256SUMS', state: 'uploaded',
      });
      metadata.updateAssets = updateAssets;
    }
    const filenames = { windows: installers.windowsDownloadURL, linux: installers.linuxDownloadURL,
      macos: installers.downloadURL, 'macos-intel': installers.macosIntelDownloadURL };
    const links = result.assets.map(name => base + name);
    if (updates.length) links.push(base + 'SHA256SUMS');
    for (const mode of ['full', 'lite']) {
      if (!groups[mode].length) continue;
      const editionInputs = groups[mode].map(p => p.input);
      const previews = await unsignedPlatforms(editionInputs);
      const group = await prepareReleaseAssets({ inputs: editionInputs, output: join(output, mode), requireLinuxSignature: requireLinuxSignature && mode !== 'full', manualMode: mode });
      staged.push(group);
      const sumsPath = join(group.directory, 'SHA256SUMS');
      let manifestText = await readFile(sumsPath, 'utf8');
      if (group.assets.includes(filenames.linux + '.sig')) {
        const key = await readFile(new URL('../../internal/linuxsignature/ccbox-linux.pem', import.meta.url));
        await writeFile(join(group.directory, 'ccbox-linux.pem'), key, { flag: 'wx' });
        group.assets.push('ccbox-linux.pem');
        manifestText += createHash('sha256').update(key).digest('hex') + '  ccbox-linux.pem\n';
        await writeFile(sumsPath, manifestText);
      }
      const hashes = new Map(manifestText.trim().split('\n').map(line => [line.slice(66), line.slice(0, 64)]));
      const prefix = base + mode + '/';
      links.push(...group.assets.map(name => prefix + name), prefix + 'SHA256SUMS');
      metadata.editions ??= {};
      const edition = metadata.editions[mode] = {};
      for (const { platform } of groups[mode]) {
        let name = filenames[platform];
        if (!group.assets.includes(name)) {
          const chip = platform === 'macos' ? 'AppleSilicon' : 'Intel';
          name = 'CCBox-' + version + '-macOS-' + chip + '-MacSign.zip';
        }
        if (!group.assets.includes(name)) throw new Error('Missing installer for ' + platform);
        edition[platform] = { ...(mode === 'lite' ? { bundled: true } : {}), downloadURL: prefix + name, sha256: hashes.get(name), size: (await stat(join(group.directory, name))).size,
          ...(previews.has(platform) || (platform === 'linux' && !group.assets.includes(name + '.sig')) ? { unsigned: true } : {}) };
      }
    }
    const listing = links.join('\n');
    await writeFile(join(output, notesName), `${releaseNotes}\n\n${listing}\n\n${sums}`, { flag: 'wx' });
    await writeFile(temporaryManifest, `${JSON.stringify(metadata, null, 2)}\n`, { flag: 'wx' });
    await rename(temporaryManifest, manifest);
    return result;
  } catch (error) {
    for (const group of staged) {
      for (const name of [...group.assets, 'SHA256SUMS']) await unlink(join(group.directory, name)).catch(() => {});
      await rmdir(group.directory).catch(() => {});
    }
    await unlink(temporaryManifest).catch(() => {});
    await Promise.all([...result.assets, 'SHA256SUMS', notesName].map(name => unlink(join(output, name)).catch(() => {})));
    await rmdir(output).catch(() => {});
    throw error;
  }
}

async function main() {
  const { values, positionals } = parseArgs({ allowPositionals: true, options: {
    notes: { type: 'string' }, 'windows-base': {type:'string'}, 'windows-auto-base': {type:'boolean'}, help: { type: 'boolean', short: 'h' },
  } });
  if (values.help) {
    console.log('Usage: node www/scripts/stage-downloads.mjs --notes FILE [--windows-auto-base | --windows-base PREVIOUS_SETUP] PLATFORM_RELEASE_DIRECTORY [...]');
    return;
  }
  // Offline handoff only. Production requires a signature for Linux Lite and updater packages.
  const result = await stageDownloads({ inputs: positionals, notes: values.notes, windowsBase: values['windows-base'],
    windowsAutoBase: values['windows-auto-base'],
    requireLinuxSignature: !(process.env.CCBOX_UNSIGNED_HANDOFF === '1' && !process.env.GITHUB_ACTIONS) });
  console.log(`Staged CCBox ${result.version} downloads in ${result.directory}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
