import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { lstat, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { installerCatalog } from '../src/lib/edition-routes.mjs';
import { readSiteRelease, stageDownloads as stage } from './stage-downloads.mjs';
import { publishedWindowsBases, validateWindowsDeltas } from './windows-delta.mjs';
const stageDownloads = options => stage({ ...options, requireLinuxSignature: false });

const version = (await readFile(new URL('../../VERSION', import.meta.url), 'utf8')).trim();
const dependencies = JSON.parse(await readFile(new URL('../../packaging/linux/dependencies.json', import.meta.url), 'utf8'));
const installer = `CCBox-${version}-linux-amd64.deb`;
const source = dependencies.mihomoSource.file;
const digest = data => createHash('sha256').update(data).digest('hex');

function updateAsset(name, data, manual = false) {
  return {
    name, size: Buffer.byteLength(data), browser_download_url: `https://ccbox.org/downloads/${version}/${name}`,
    state: 'uploaded', ...(manual ? { manual: true } : {}),
  };
}

async function fixture(t) {
  const root = await mkdtemp(join(tmpdir(), 'ccbox-download-test-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const input = join(root, 'platform');
  const site = join(root, 'site');
  const notes = join(root, 'notes.md');
  await mkdir(input);
  await writeFile(notes, '# CCBox\n\nLinux release fixture.\n');
  const assets = { [installer]: 'installer fixture', [source]: 'source fixture' };
  for (const [name, data] of Object.entries(assets)) await writeFile(join(input, name), data);
  await writeFile(join(input, 'SHA256SUMS'), Object.entries(assets).map(([name, data]) => `${digest(data)}  ${name}\n`).join(''));
  return { input, site, notes, assets };
}

function previousRelease(v, bytes) {
  const origin = 'https://ccbox.org/downloads/' + v + '/';
  const setup = 'CCBox-' + v + '-windows-amd64-setup.exe';
  const sums = digest(bytes) + '  ' + setup + '\n';
  const asset = (name, data) => ({name, state:'uploaded', size:Buffer.byteLength(data),
    digest:'sha256:' + digest(data), browser_download_url:origin+name});
  return {release:{tag_name:'v'+v, assets:[asset(setup, bytes),asset('SHA256SUMS', sums)]},
    files:{[origin+setup]:bytes, [origin+'SHA256SUMS']:sums}};
}

test('automatic Windows bases refuse altered, duplicate, redirected and oversized assets', async () => {
  const feed = 'https://ccbox.org/downloads/updates.json';
  for (const fault of ['changed','duplicate','external','oversized','mismatched digest','short','duplicate sum']) {
    const {release,files} = previousRelease('0.1.0',Buffer.from('before'));
    const [setup,sums] = release.assets;
    if (fault==='changed') files[setup.browser_download_url] = Buffer.from('change');
    if (fault==='duplicate') release.assets.push(setup);
    if (fault==='external') setup.browser_download_url='https://example.com/file';
    if (fault==='oversized') setup.size = (512 << 20)+1;
    if (fault==='mismatched digest') setup.digest = 'sha256:'+digest('other');
    if (fault==='short') setup.size++;
    if (fault==='duplicate sum') {
      files[sums.browser_download_url] = files[sums.browser_download_url].repeat(2);
      sums.size *= 2;
      delete sums.digest;
    }
    const fetcher = async url => {
      if (url === feed) return new Response(JSON.stringify([release]));
      assert.ok(Object.hasOwn(files,url));
      return new Response(files[url]);
    };
    await assert.rejects(async () => {
      for await (const path of publishedWindowsBases(version,fetcher)) assert.fail('unexpected base '+path);
    }, /Windows base/,fault);
  }
});

test('no published automatic Windows setup means no base transfer', async () => {
  const {release} = previousRelease('0.1.0','old');
  release.assets[0].manual = true;
  const bases = publishedWindowsBases(version,async url=>{
    assert.equal(url,'https://ccbox.org/downloads/updates.json');
    return new Response(JSON.stringify([release]));
  });
  assert.equal((await bases.next()).done,true);
});

for (const automatic of [false, true]) test('staged Windows delta uses ' + (automatic ? 'approved releases' : 'an explicit archive'), async t => {
  const f = await fixture(t);
  const dep = JSON.parse(await readFile(new URL('../../packaging/windows/dependencies.json', import.meta.url), 'utf8'));
  const win = join(f.site, 'windows-input');
  await mkdir(win, {recursive:true});
  const name = `CCBox-${version}-windows-amd64-setup.exe`;
  const previous = join(f.site, 'CCBox-0.1.0-windows-amd64-setup.exe');
  const bytes = Buffer.alloc(1048576, 0x34);
  await writeFile(previous, bytes);
  const files = {
    [name]: Buffer.concat([bytes, Buffer.from('new footer')]),
    [`mihomo-${dep.mihomo.version}-source.tar.gz`]: 'source fixture',
    [`qemu-${dep.qemu.version}-windows-full-source.zip`]: 'source fixture',
  };
  for (const [file, data] of Object.entries(files)) await writeFile(join(win, file), data);
  await writeFile(join(win,'SHA256SUMS'),Object.entries(files).map(([k,v]) => `${digest(v)}  ${k}\n`).join(''));
  const old = previousRelease('0.1.0',bytes);
  const older = previousRelease('0.0.9',Buffer.concat([bytes,Buffer.from('older')]));
  const manual = previousRelease('0.2.0',bytes);
  manual.release.assets[0].manual = true;
  const urls = [];
  const feed = 'https://ccbox.org/downloads/updates.json';
  const fixtures = {...old.files, ...older.files, [feed]:JSON.stringify([
    older.release, manual.release, previousRelease(version,bytes).release, old.release])};
  const fetcher = async (url, options) => {
    assert.equal(options.redirect,'error');
    assert.ok(Object.hasOwn(fixtures,url));
    urls.push(url);
    return new Response(fixtures[url]);
  };
  const result = await stageDownloads({inputs:[win],notes:f.notes,siteDirectory:f.site,fetcher,
    ...(automatic ? {windowsAutoBase:true} : {windowsBase:previous})});
  const {updateAssets} = await readSiteRelease(f.site, {version});
  assert.equal(updateAssets.filter(a=>a.name.endsWith('.delta')).length, automatic ? 2 : 1);
  assert.equal(urls.length,automatic ? 5 : 0);
  assert.equal(updateAssets[0].name, name);
  const patch = updateAssets.find(a=>a.name.endsWith('.delta'));
  assert.ok(patch);
  assert.equal(validateWindowsDeltas(version,updateAssets).get(patch.name),patch);
  for (const change of [{manual:true}, {size:bytes.length}, {base_digest:''}, {browser_download_url:'https://example.com/patch'}]) {
    assert.throws(()=>validateWindowsDeltas(version,[updateAssets[0],{...patch,...change}]),/Invalid Windows delta/);
  }
  assert.throws(()=>validateWindowsDeltas(version,[...updateAssets,patch]),/Invalid Windows delta/);
  assert.equal(patch.base_digest,'sha256:'+digest(bytes));
  assert.equal(patch.browser_download_url,`https://ccbox.org/downloads/${version}/${patch.name}`);
  const file = await readFile(join(result.directory,patch.name));
  assert.equal(patch.digest,'sha256:'+digest(file));
  const sums = await readFile(join(result.directory,'SHA256SUMS'),'utf8');
  assert(sums.includes(digest(file)+'  '+patch.name));
  assert.equal(updateAssets.at(-1).size, Buffer.byteLength(sums));
});

test('production staging rejects missing and forged Linux signatures', async t => {
  const f = await fixture(t);
  const run = () => stage({ inputs: [f.input], siteDirectory: f.site, notes: f.notes });
  await assert.rejects(run, /Missing or malformed CCBox Linux signature/);
  await writeFile(join(f.input, installer + '.sig'), Buffer.alloc(64));
  await assert.rejects(run, /Invalid CCBox Linux signature/);
});

test('stages one platform with same-origin links, notes and verified source materials', async t => {
  const f = await fixture(t);
  assert.deepEqual(await readSiteRelease(f.site, { version }), { version });
  const result = await stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes });
  const base = `/downloads/${version}/`;
  const checksums = await readFile(join(result.directory, 'SHA256SUMS'), 'utf8');
  assert.deepEqual(await readSiteRelease(f.site, { version }), {
    version, linuxDownloadURL: base + installer, releaseURL: base + 'release-notes.txt',
    updateAssets: [updateAsset(installer, f.assets[installer]), updateAsset('SHA256SUMS', checksums)],
  });
  assert.equal(await readFile(join(result.directory, installer), 'utf8'), f.assets[installer]);
  assert.equal(await readFile(join(result.directory, source), 'utf8'), f.assets[source]);
  assert.match(checksums, new RegExp(digest(f.assets[installer])));
  assert.ok((await readFile(join(result.directory, 'release-notes.txt'), 'utf8')).includes(checksums));
  await assert.rejects(stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes }), /existing release assets are never overwritten/);
});

test('does not expose a corrupted package or create active metadata', async t => {
  const f = await fixture(t);
  await writeFile(join(f.input, installer), 'corrupt');
  await assert.rejects(stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes }), /SHA-256 mismatch/);
  assert.deepEqual(await readSiteRelease(f.site, { version }), { version });
  await assert.rejects(lstat(join(f.site, 'public', 'downloads', version)), { code: 'ENOENT' });
});

test('rejects release notes that direct users to the upstream project', async t => {
  const f = await fixture(t);
  await writeFile(f.notes, 'Download at https://github.com/Lee-xeo/Claude-Cage/releases\n');
  await assert.rejects(stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes }), /upstream URL/);
  assert.deepEqual(await readSiteRelease(f.site, { version }), { version });
  await assert.rejects(lstat(join(f.site, 'public', 'downloads', version)), { code: 'ENOENT' });
});

test('stages the current Android release APK as a same-origin download', async t => {
  const f = await fixture(t);
  const apk = `CCBox-${version}-android-arm64.apk`;
  const contents = 'verified release APK fixture';
  await writeFile(join(f.input, apk), contents);
  await writeFile(join(f.input, 'SHA256SUMS'), `${digest(contents)}  ${apk}\n`);
  const result = await stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes });
  const checksums = await readFile(join(result.directory, 'SHA256SUMS'), 'utf8');
  const base = `/downloads/${version}/`;
  assert.deepEqual(await readSiteRelease(f.site, { version }), {
    version, androidDownloadURL: base + apk, releaseURL: base + 'release-notes.txt',
    updateAssets: [updateAsset(apk, contents), updateAsset('SHA256SUMS', checksums)],
  });
});

test('rejects an Android development APK even if the same directory includes a valid release', async t => {
  const f = await fixture(t);
  await writeFile(join(f.input, `CCBox-${version}-android-arm64-debug.apk`), 'development APK');
  await assert.rejects(stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes }), /Android development build/);
  assert.deepEqual(await readSiteRelease(f.site, { version }), { version });
});

test('an unsigned macOS package is listed only as a labelled preview', async t => {
  const root = await mkdtemp(join(tmpdir(), 'ccbox-preview-test-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const core = (await readFile(new URL('../../scripts/fetch-proxy-core.sh', import.meta.url), 'utf8')).match(/^version=(v[\d.]+)$/m)[1];
  const dmg = `CCBox-${version}-macos-arm64.dmg`;
  const assets = { [dmg]: 'dmg fixture', [`mihomo-${core}-source.tar.gz`]: 'core source', [`cage-macos-guest-${version}-source.tar.gz`]: 'guest source' };
  const input = join(root, 'macos');
  const site = join(root, 'site');
  const notes = join(root, 'notes.md');
  await mkdir(input);
  await writeFile(notes, '# CCBox\n\nmacOS preview fixture.\n');
  for (const [name, data] of Object.entries(assets)) await writeFile(join(input, name), data);
  await writeFile(join(input, 'SHA256SUMS'), Object.entries(assets).map(([name, data]) => `${digest(data)}  ${name}\n`).join(''));
  await writeFile(join(input, 'build-metadata.json'), JSON.stringify({ schema: 1, platform: 'macos', version, commitSha: 'a'.repeat(40), unsigned: true }));
  const result = await stageDownloads({ inputs: [input], siteDirectory: site, notes });
  const checksums = await readFile(join(result.directory, 'SHA256SUMS'), 'utf8');
  const base = `/downloads/${version}/`;
  assert.deepEqual(await readSiteRelease(site, { version }), {
    version, releaseURL: base + 'release-notes.txt',
    macosPreview: { version, downloadURL: base + dmg, releaseURL: base + 'release-notes.txt' },
    updateAssets: [updateAsset(dmg, assets[dmg], true), updateAsset('SHA256SUMS', checksums)],
  });
});

test('Linux packages cannot be marked unsigned', async t => {
  const f = await fixture(t);
  await writeFile(join(f.input, 'build-metadata.json'), JSON.stringify({ schema: 1, platform: 'linux', version, commitSha: 'a'.repeat(40), unsigned: true }));
  await assert.rejects(stageDownloads({ inputs: [f.input], siteDirectory: f.site, notes: f.notes }), /not allowed for linux/);
});

test('stages Apple Silicon and Intel Mac installers with distinct architecture and signing state', async t => {
  const f = await fixture(t);
  const core = (await readFile(new URL('../../scripts/fetch-proxy-core.sh', import.meta.url), 'utf8')).match(/^version=(v[\d.]+)$/m)[1];
  const base = `/downloads/${version}/`;
  const archive = {};
  const inputs = [];
  for (const [platform, architecture, unsigned] of [['macos', 'arm64', false], ['macos-intel', 'amd64', true]]) {
    const input = join(f.input, platform);
    await mkdir(input);
    inputs.push(input);
    const dmg = `CCBox-${version}-macos-${architecture}.dmg`;
    archive[platform] = dmg;
    const guest = `cage-macos-guest-${version}${unsigned ? '-amd64' : ''}-source.tar.gz`;
    const assets = { [dmg]: architecture, [`mihomo-${core}-source.tar.gz`]: 'core', [guest]: architecture };
    for (const [name, data] of Object.entries(assets)) await writeFile(join(input, name), data);
    await writeFile(join(input, 'SHA256SUMS'), Object.entries(assets).map(([name, data]) => `${digest(data)}  ${name}\n`).join(''));
    await writeFile(join(input, 'build-metadata.json'), JSON.stringify({ schema: 1, platform, version, commitSha: 'a'.repeat(40), unsigned }));
  }
  const result = await stageDownloads({ inputs, siteDirectory: f.site, notes: f.notes });
  const metadata = await readSiteRelease(f.site, { version });
  assert.equal(metadata.downloadURL, base + archive.macos);
  assert.equal(metadata.macosIntelDownloadURL, undefined);
  assert.equal(metadata.macosIntelPreview.downloadURL, base + archive['macos-intel']);
  assert.equal(metadata.updateAssets.find(asset => asset.name === archive.macos).manual, undefined);
  assert.equal(metadata.updateAssets.find(asset => asset.name === archive['macos-intel']).manual, true);
  assert.equal(await readFile(join(result.directory, `cage-macos-guest-${version}-amd64-source.tar.gz`), 'utf8'), 'amd64');
});

test('full and lite have isolated manifests and never replace the upgrade asset', async (t) => {
  const f = await fixture(t);
  const inputs = [f.input];
  for (const mode of ['lite', 'full']) {
    const dir = join(f.input, '..', mode);
    await mkdir(dir);
    await writeFile(join(dir, 'build-metadata.json'), JSON.stringify({ platform: 'linux', mode }));
    await writeFile(join(dir, installer), mode);
    await writeFile(join(dir, source), f.assets[source]);
    await writeFile(
      join(dir, 'SHA256SUMS'),
      digest(mode) + '  ' + installer + '\n' + digest(f.assets[source]) + '  ' + source + '\n',
    );
    inputs.push(dir);
  }
  const result = await stageDownloads({ inputs, siteDirectory: f.site, notes: f.notes });
  const release = await readSiteRelease(f.site);
  assert.equal(release.updateAssets.filter((a) => a.name === installer).length, 1);
  assert.equal(release.updateAssets[0].size, Buffer.byteLength(f.assets[installer]));
  for (const mode of ['lite', 'full']) {
    assert.equal(release.editions[mode].linux.sha256, digest(mode));
    assert.equal(release.editions[mode].linux.downloadURL, '/downloads/' + version + '/' + mode + '/' + installer);
    assert.equal(await readFile(join(result.directory, mode, installer), 'utf8'), mode);
    assert.ok((await readFile(join(result.directory, mode, 'SHA256SUMS'), 'utf8')).includes(digest(mode)));
  }
});

test('manual Mac previews keep both architectures separate and out of the feed', async (t) => {
  const f = await fixture(t);
  const core = (await readFile(new URL('../../scripts/fetch-proxy-core.sh', import.meta.url), 'utf8')).match(
    /^version=(v[\d.]+)$/m,
  )[1];
  const inputs = [];
  for (const mode of ['lite', 'full']) {
    for (const intel of [false, true]) {
      const platform = intel ? 'macos-intel' : 'macos';
      const name = `CCBox-${version}-macOS-${intel ? 'Intel' : 'AppleSilicon'}-MacSign.zip`;
      const dir = join(f.input, mode + '-' + platform);
      await mkdir(dir);
      inputs.push(dir);
      const files = {
        [name]: mode,
        [`mihomo-${core}-source.tar.gz`]: 'core',
        [`cage-macos-guest-${version}${intel ? '-amd64' : ''}-source.tar.gz`]: 'guest',
      };
      for (const [file, data] of Object.entries(files)) await writeFile(join(dir, file), data);
      await writeFile(
        join(dir, 'SHA256SUMS'),
        Object.entries(files)
          .map(([file, data]) => digest(data) + '  ' + file + '\n')
          .join(''),
      );
      await writeFile(join(dir, 'build-metadata.json'), JSON.stringify({ platform, mode, unsigned: true }));
    }
  }
  await stageDownloads({ inputs, siteDirectory: f.site, notes: f.notes });
  const release = await readSiteRelease(f.site);
  assert.equal(release.updateAssets, undefined);
  for (const mode of ['lite', 'full']) {
    assert.equal(release.editions[mode].macos.unsigned, true);
    assert.match(release.editions[mode].macos.downloadURL, /-AppleSilicon-MacSign\.zip$/);
    assert.match(release.editions[mode]['macos-intel'].downloadURL, /-Intel-MacSign\.zip$/);
  }
});

test('manual staging rolls back when another edition fails validation', async (t) => {
  const f = await fixture(t);
  const lite = join(f.input, 'lite');
  await mkdir(lite);
  await writeFile(join(lite, 'build-metadata.json'), JSON.stringify({ platform: 'linux', mode: 'lite' }));
  await writeFile(join(lite, 'SHA256SUMS'), await readFile(join(f.input, 'SHA256SUMS')));
  await writeFile(join(lite, installer), 'broken package');
  await assert.rejects(
    stageDownloads({ inputs: [f.input, lite], siteDirectory: f.site, notes: f.notes }),
    /SHA-256 mismatch/,
  );
  await assert.rejects(lstat(join(f.site, 'public', 'downloads', version)), { code: 'ENOENT' });
  assert.deepEqual(await readSiteRelease(f.site, { version }), { version });
});

test('hosted Intel preview DMG requires its explicit unsigned label and correct architecture', () => {
  const lite = { path: 'lite/CCBox-' + version + '-macos-amd64-unsigned.dmg', size: 42, sha256: digest('intel'), unsigned: true };
  const catalog = { version, packages: { 'macOS Intel': { lite } } };
  const cards = () => installerCatalog({ hosted: {} }, catalog).packages;
  assert.equal(cards()['macOS Intel'].lite.url, 'https://ccbox.org/downloads/' + version + '/' + lite.path);
  assert.equal(cards()['macOS Intel'].lite.unsigned, true);
  assert.equal(cards().macOS.lite, null);
  lite.unsigned = false;
  assert.throws(cards, /Invalid lite installer/);
  lite.unsigned = true;
  catalog.packages = { macOS: { lite } };
  assert.throws(cards, /Invalid lite installer/);
});

test('manual Full installers require matching architecture, edition and explicit unsigned state', () => {
  for (const [machine,suffix] of Object.entries({
    Windows: 'windows-amd64-setup.exe', Linux: 'linux-amd64.deb',
    macOS: 'macos-arm64.dmg', 'macOS Intel': 'macos-amd64.dmg'
  })) {
    const full = {path: 'full/CCBox-' + version + '-full-unsigned-' + suffix, size: 1700000000,
      sha256: digest(suffix), unsigned: true};
    const catalog = {version, packages: {[machine]: {full}}};
    const card = () => installerCatalog({hosted:{}},catalog).packages[machine];
    assert.equal(card().full.url, 'https://ccbox.org/downloads/' + version + '/' + full.path);
    assert.equal(card().lite, null);
    full.unsigned = false;
    assert.throws(card, /Invalid full installer/);
    full.unsigned = true;
    full.path = full.path.replace('full-unsigned-','');
    assert.throws(card, /Invalid full installer/);
    full.path = full.path.replace('full/', 'lite/');
    assert.throws(card, /Invalid full installer/);
  }
});

test('download cards enforce the mode, platform, origin and digest of each staged file', () => {
  const url = '/downloads/' + version + '/lite/' + installer;
  const linux = { downloadURL: url, size: 42, sha256: digest('lite') };
  const release = { version, editions: { lite: { linux } } };
  const cards = installerCatalog(release).packages;
  assert.equal(cards.Linux.lite.url, url);
  assert.equal(cards.Linux.full, null);
  assert.equal(cards.Windows.lite, null);
  for (const downloadURL of [url.replace('/lite/', '/full/'), 'https://example.org' + url, url.replace('linux-amd64.deb', 'windows-amd64-setup.exe')]) {
    linux.downloadURL = downloadURL;
    assert.throws(() => installerCatalog(release), /Invalid lite installer/);
  }
  linux.downloadURL = url;
  linux.sha256 = '';
  assert.throws(() => installerCatalog(release), /Invalid lite installer/);
});

test('only manual Full Linux may omit its signature, and never ignore a supplied invalid one', async t => {
  for (const mode of ['full', 'lite']) {
    const f = await fixture(t);
    await writeFile(join(f.input, 'build-metadata.json'), JSON.stringify({ platform: 'linux', mode }));
    const run = () => stage({ inputs: [f.input], siteDirectory: f.site, notes: f.notes });
    await writeFile(join(f.input, installer + '.sig'), Buffer.alloc(64));
    await assert.rejects(run, /Invalid CCBox Linux signature/);
    await rm(join(f.input, installer + '.sig'));
    if (mode === 'lite') {
      await assert.rejects(run, /Missing or malformed CCBox Linux signature/);
    } else {
      await run();
      const release = await readSiteRelease(f.site);
      assert.equal(release.editions.full.linux.unsigned, true);
      assert.equal(release.updateAssets, undefined);
    }
  }
});

test('manual host updates require matching uploaded assets and their checksums', async () => {
  const {hasHostUpdate} = await import('../src/lib/edition-routes.mjs');
  const linux = {name:'Linux', version, url:'/downloads/'+version+'/'+installer};
  const updateAssets = [updateAsset(installer, 'deb'), updateAsset('SHA256SUMS', 'hash')];
  assert.equal(hasHostUpdate({version, updateAssets}, linux), true);
  assert.ok(!hasHostUpdate({version, updateAssets}, {...linux, name:'Windows'}));
  assert.ok(!hasHostUpdate({version, updateAssets}, {...linux, version:'1.0.0'}));
  assert.ok(!hasHostUpdate({version, updateAssets:[updateAssets[0]]}, linux));
  updateAssets[0].browser_download_url = 'https://example.org'+linux.url;
  assert.ok(!hasHostUpdate({version, updateAssets}, linux));
});

test('updates keep approved first installs and partial releases replace just one platform', async () => {
  const { publicInstallerCatalog } = await import('../src/lib/edition-routes.mjs');
  const hosted = JSON.parse(await readFile(new URL('../src/data/editions.json', import.meta.url)));
  const updates = { version, updateAssets: [] };
  const initial = publicInstallerCatalog(updates, hosted);
  assert.equal(initial.version, hosted.version);
  assert.equal(initial.packages.Windows.lite.version, hosted.version);
  for (const pair of Object.values(initial.packages)) assert.equal(pair.lite.bundled, true);
  const previous = JSON.parse(await readFile(new URL('../src/data/previous-editions.json', import.meta.url)));
  assert.equal(publicInstallerCatalog(updates, previous).packages.Windows.lite.bundled, false);
  const editions = {lite:{linux:{downloadURL:'/downloads/'+version+'/lite/'+installer, size:42, sha256:digest('lite'), bundled:true}}};
  for (const release of [{version,editions},{...updates, editions}]) {
    const merged = publicInstallerCatalog(release, hosted);
    assert.equal(merged.packages.Linux.lite.bundled, true);
    assert.equal(merged.packages.Linux.lite.version, version);
    for (const key of ['Windows','macOS','macOS Intel']) assert.deepEqual(merged.packages[key],initial.packages[key]);
    assert.equal(merged.packages.Linux.full,null);
  }
});
