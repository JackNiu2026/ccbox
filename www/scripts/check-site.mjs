import { publicInstallerCatalog as installerCatalog } from '../src/lib/edition-routes.mjs';
import { assessment } from '../../ui/src/control-center.mjs';
// Check emitted pages, not just the locale configuration: catch missing routes,
// broken project subpaths and languages drifting away from the README menu.
import assert from 'node:assert/strict';
import { createHash, createPublicKey } from 'node:crypto';
import { compareVersions } from '../../scripts/release-version.mjs';
import { verifySignature } from '../../scripts/linux-signature.mjs';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readSiteRelease, upstreamReleaseURL } from './stage-downloads.mjs';
const root = fileURLToPath(new URL('../../', import.meta.url));
const readme = fs.readFileSync(path.join(root,'README.md'),'utf8');
const menu = readme.split('\n').find(line => line.includes('(README.md)') && line.includes('(README.'));
assert.ok(menu, 'README language navigation is missing');
const codes = [...menu.matchAll(/\]\(README(?:\.([\w-]+))?\.md\)/g)].map(m => m[1] || 'zh');
// README.md has no dot before the base name's extension in the optional group.
assert.equal(codes[0], 'zh');
assert.deepEqual(codes, ['zh', 'zh-TW', 'en'], 'The site offers Simplified Chinese, Traditional Chinese and English');
const dist = path.join(root,'www/dist');
const site = new URL(process.env.SITE_URL?.trim() || 'https://ccbox.org/');
const measurementId = process.env.PUBLIC_GA_MEASUREMENT_ID?.trim();
const brandMark = fs.readFileSync(path.join(dist, 'ccbox-icon.svg'), 'utf8');
assert.match(brandMark, /<path\b/, 'Published logo must contain vector geometry');
assert.doesNotMatch(brandMark, /<image\b|data:image\//i, 'Published logo must not embed a raster image');
// Baidu expects the original challenge bytes without any page markup.
const challenge = 'baidu_verify_codeva-nCw7LA6tG9.html';
const original = fs.readFileSync(path.join(root, 'www/public', challenge));
assert.match(original.toString('utf8'), /^[a-f0-9]{32}$/);
assert.deepEqual(fs.readFileSync(path.join(dist, challenge)), original, 'Baidu verification file changed');
const htmlFiles = fs.readdirSync(dist, { recursive: true }).filter(file => file.endsWith('.html') && file !== challenge);
for (const file of htmlFiles) {
  const html = fs.readFileSync(path.join(dist, file), 'utf8');
  assert.match(html, /<link\b[^>]*\brel="icon"[^>]*\bhref="\/ccbox-icon\.svg"/, `${file}: vector favicon is missing`);
  assert.match(html, /<header class="site-header">[\s\S]*?<img\b[^>]*\bsrc="\/ccbox-icon\.svg"/, `${file}: header logo is missing`);
  assert.doesNotMatch(html, /<img\b[^>]*\bsrc="\/ccbox-icon\.png"/, `${file}: visible logo should use SVG`);
  assert.doesNotMatch(html, upstreamReleaseURL, file + ": public page links to an upstream service");
  for (const [, href] of html.matchAll(/<a\b[^>]*\bhref="((?:https?:)?\/\/[^"]+)"/gi)) {
    const destination = new URL(href, 'https://ccbox.org/');
    const disclosure = file === path.join('privacy','index.html') && measurementId && [
      'https://policies.google.com/technologies/partner-sites?hl=zh-CN',
      'https://policies.google.com/technologies/partner-sites?hl=en',
      'https://tools.google.com/dlpage/gaoptout/',
    ].includes(destination.href);
    if (disclosure) continue;
    assert.equal(destination.origin, 'https://ccbox.org', `${file}: public page links outside CCBox`);
  }
  assert.ok(!/\b(?:Claude Cage|Lee-xeo|GetToken)\b/i.test(html), `${file}: legacy brand appears in a public page`);
  const homepageLocale = codes.find(code => file === (code === 'zh' ? 'index.html' : path.join(code, 'index.html')));
  if (homepageLocale) {
    const docsTitle = { zh: '使用文档', 'zh-TW': '使用文件', en: 'User guide' }[homepageLocale];
    assert.ok(html.includes('href="/docs/">' + docsTitle + '</a>'), file + ': user guide link is missing');
    assert.doesNotMatch(html, /<section[^>]*aria-labelledby="license-title"/, file + ': source and license module is still present');
    assert.doesNotMatch(html, /href="\/LICENSE\.txt"|opensource\.org\/licenses\/MIT/i, file + ': homepage exposes a license link');
  }
  assert.ok(!/(?:src|href)="\/Claude-Cage(?:\/|")/.test(html), `${file}: old project base remains`);
  if (file !== '404.html') {
    const route = file.replaceAll(path.sep, '/').replace(/index\.html$/, '');
    assert.ok(html.includes(`rel="canonical" href="${new URL(route, site)}"`), file + ": incorrect canonical URL");
  }
  if (file !== path.join('privacy', 'index.html')) {
    assert.ok(html.includes('href="/privacy/"'), `${file}: analytics disclosure link is missing`);
  }
  const tags = [...html.matchAll(/<script\b[^>]*src="https:\/\/www\.googletagmanager\.com\/gtag\/js\?id=([^"]+)"[^>]*>/g)];
  assert.equal(tags.length, measurementId ? 1 : 0, `${file}: expected one analytics tag only when configured`);
  if (measurementId) {
    assert.equal(tags[0][1], measurementId, `${file}: incorrect analytics destination`);
    assert.ok(/\sasync(?:\s|>)/.test(tags[0][0]), `${file}: analytics must not block page rendering`);
  }
}
assert.equal(fs.readFileSync(path.join(dist, 'LICENSE.txt'), 'utf8'), fs.readFileSync(path.join(root, 'LICENSE'), 'utf8'), 'Public MIT license must preserve the original copyright notice');
const published = await readSiteRelease(path.join(root, 'www'));
const sourceVersion = fs.readFileSync(path.join(root, 'VERSION'), 'utf8').trim();
const version = published.version;
const editions = installerCatalog(published, JSON.parse(fs.readFileSync(path.join(root, 'www/src/data/editions.json'), 'utf8')));
const archive = fs.readFileSync(path.join(dist, 'releases/index.html'), 'utf8');
const installers = fs.readFileSync(path.join(dist, 'installers/index.html'), 'utf8');
if (published.hosted && !published.editions) {
  const previous = installerCatalog(published, JSON.parse(fs.readFileSync(path.join(root, 'www/src/data/previous-editions.json'), 'utf8')));
  const catalogs = [editions, previous];
  assert.ok(compareVersions(editions.version, previous.version) > 0);
  assert.deepEqual([...installers.matchAll(/<section data-version="([^"]+)"/g)].map(m => m[1]), catalogs.map(c => c.version));
  const urls = catalogs.flatMap(c => Object.values(c.packages).map(({ lite }) => {
    assert.equal(lite.unsigned, false);
    return lite.url;
  }));
  assert.equal(new Set(urls).size, 8);
  for (const file of htmlFiles) {
    const html = fs.readFileSync(path.join(dist, file), 'utf8');
    for (const [, href] of html.matchAll(/href="([^"]+\.(?:exe|dmg|deb|zip))(?:[?#][^"]*)?"/gi)) {
      assert.ok(urls.includes(href), file + ': unexpected installer ' + href);
    }
    assert.doesNotMatch(html, /href="[^"]*\/downloads\/[^"]*\/full\//i);
  }
  assert.deepEqual([...installers.matchAll(/href="([^"]+\.(?:exe|dmg|deb|zip))"/g)].map(m => m[1]).sort(), urls.sort());
  assert.doesNotMatch(installers, /\/full\/|完整版|轻量版/);
}
const historyIds = [...archive.matchAll(/\bid="v(\d+\.\d+\.\d+[^"]*)"/g)].map(m => m[1]);
assert.equal(new Set(historyIds).size, historyIds.length, 'Duplicate changelog anchors');
const versionMenu = archive.match(/<nav class="release-index"[^>]*>([\s\S]*?)<\/nav>/)?.[1] ?? '';
const menuIds = [...versionMenu.matchAll(/href="#v([\d.]+)"/g)].map(m => m[1]);
const [recentMenu, earlierMenu] = versionMenu.split('<details class="earlier-versions">');
assert.equal((recentMenu.match(/href="#v/g) ?? []).length, 10);
assert.equal((earlierMenu.match(/href="#v/g) ?? []).length, historyIds.length - 10);
assert.match(earlierMenu, /<summary>.*?展开全部版本.*?收起更早版本.*?<\/summary>/s);
assert.doesNotMatch(versionMenu, /aria-current=|<details[^>]+ open\b/);
assert.deepEqual(menuIds, historyIds, 'Each changelog entry needs its own navigation link');
assert.deepEqual(historyIds, [...historyIds].sort((a, b) => compareVersions(b, a)));
assert.ok(historyIds.includes('1.3.0') && historyIds.includes('1.2.8'));
assert.doesNotMatch(versionMenu, /系列|开发进展|最近版本/);
const dated = [...archive.matchAll(/<time datetime="(\d{4}-\d{2}-\d{2})"/g)].map(m => m[1]);
assert.equal(dated.length, historyIds.length);
for (const date of dated) assert.equal(new Date(date).toISOString().slice(0,10), date);
assert.deepEqual(dated, [...dated].sort().reverse());
for (const v of ['1.2.6', '1.2.7']) assert.equal(dated[historyIds.indexOf(v)], '2026-12-18');
const liveVersion = JSON.parse(fs.readFileSync(path.join(root, 'www/src/data/editions.json'), 'utf8')).version;
const currentEntry = archive.split('id="v' + liveVersion + '"')[1]?.split('</article>')[0];
assert.ok(currentEntry?.includes('class="current"'), 'Missing current version marker');
assert.doesNotMatch(archive, /6\s*小时试用|试用与激活/);
for (const [minor, end] of [[0, 9], [1, 9], [2, 7]]) {
  for (let patch = 0; patch <= end; patch++) assert.ok(historyIds.includes('1.' + minor + '.' + patch));
}
assert.match(archive, /datetime="2026-02/);
assert.doesNotMatch(archive, /<a [^>]*download|href="[^"]*(?:downloads|installers|#download)|class="installers"|SHA-256|下载应用/);
for (const [, fragment] of archive.matchAll(/href="#([^"]+)"/g)) {
  assert.ok(archive.includes('id="' + fragment + '"'), 'Broken release anchor ' + fragment);
}
const staged = fs.existsSync(path.join(root, 'www/src/data/local-release.json'));
if (staged || !published.hosted) {
  assert.equal(version, sourceVersion, 'Staged website release version must match VERSION');
} else {
  // Main may already contain the next candidate while hosted downloads remain on the published version.
  assert.ok(compareVersions(version, sourceVersion) <= 0, 'Hosted downloads cannot point to a future version');
}
const downloadNames = {
  downloadURL: `CCBox-${version}-macos-arm64.dmg`,
  macosIntelDownloadURL: `CCBox-${version}-macos-amd64.dmg`,
  windowsDownloadURL: `CCBox-${version}-windows-amd64-setup.exe`,
  linuxDownloadURL: `CCBox-${version}-linux-amd64.deb`,
  androidDownloadURL: `CCBox-${version}-android-arm64.apk`,
};
for (const [field, name] of Object.entries(downloadNames)) {
  if (published[field]) assert.equal(published[field], `/downloads/${version}/${name}`);
}
const expectedDownloads = Object.entries(downloadNames).filter(([field]) => published[field]).map(([, name]) => name);
const legacyPreviewNames = {
  macosPreview: `CCBox-${version}-macos-arm64-test.dmg`,
  macosIntelPreview: `CCBox-${version}-macos-amd64-test.dmg`,
  windowsPreview: `CCBox-${version}-windows-amd64-setup-unsigned.exe`,
  linuxPreview: `CCBox-${version}-linux-amd64.deb`,
  androidPreview: `CCBox-${version}-android-arm64-debug.apk`,
};
const previewReleaseFields = {
  macosPreview: 'downloadURL',
  macosIntelPreview: 'macosIntelDownloadURL',
  windowsPreview: 'windowsDownloadURL',
  linuxPreview: 'linuxDownloadURL',
  androidPreview: 'androidDownloadURL',
};
const releaseBase = `/downloads/${version}/`;
const previewLinks = Object.entries(legacyPreviewNames).filter(([field]) => published[field]);
for (const [field, legacyName] of previewLinks) {
  const preview = published[field];
  const releaseField = previewReleaseFields[field];
  const legacy = preview.releaseURL === releaseBase + 'preview-notes.txt';
  assert.equal(preview.version, version);
  assert.ok(!published[releaseField], `${field}: preview and official installer are both listed`);
  assert.ok(legacy || ['macosPreview', 'macosIntelPreview', 'windowsPreview'].includes(field), `${field}: unsupported release preview`);
  const name = legacy ? legacyName : downloadNames[releaseField];
  const notesName = legacy ? 'preview-notes.txt' : 'release-notes.txt';
  assert.equal(preview.downloadURL, releaseBase + name);
  assert.equal(preview.releaseURL, releaseBase + notesName);
  expectedDownloads.push(name);
}
const editionLinks = [];
const downloadGroups = [{ mode: '', names: expectedDownloads, linux: published.linuxDownloadURL }];
const desktopNames = { macos: 'macOS', 'macos-intel': 'macOS Intel', linux: 'Linux', windows: 'Windows' };
for (const [mode, edition] of Object.entries(published.editions ?? {})) {
  assert.ok(['full', 'lite'].includes(mode));
  const group = { mode, names: [], linux: edition.linux };
  for (const [platform, entry] of Object.entries(edition)) {
    const fields = { windows: 'windowsDownloadURL', linux: 'linuxDownloadURL', macos: 'downloadURL', 'macos-intel': 'macosIntelDownloadURL' };
    assert.ok(Object.hasOwn(fields, platform));
    let name = downloadNames[fields[platform]];
    if (entry.downloadURL.endsWith('.zip')) {
      assert.ok(entry.unsigned && ['macos', 'macos-intel'].includes(platform));
      name = 'CCBox-' + version + '-macOS-' + (platform === 'macos' ? 'AppleSilicon' : 'Intel') + '-MacSign.zip';
    }
    assert.equal(entry.downloadURL, releaseBase + mode + '/' + name);
    assert.equal(fs.statSync(path.join(dist, entry.downloadURL)).size, entry.size);
    group.names.push(name);
    editionLinks.push([desktopNames[platform], entry.downloadURL, entry.unsigned]);
  }
  downloadGroups.push(group);
}
if (editionLinks.length) {
  const catalog = JSON.parse(fs.readFileSync(path.join(dist, 'downloads', 'catalog.json'), 'utf8'));
  const feed = published.updateAssets?.length ? published : JSON.parse(fs.readFileSync(path.join(root, 'www/src/data/release.json'), 'utf8'));
  assert.deepEqual(catalog, feed.updateAssets?.length ? [{ tag_name: 'v' + feed.version, assets: feed.updateAssets }] : []);
  for (const asset of published.updateAssets ?? []) {
    assert.equal(asset.browser_download_url, 'https://ccbox.org' + releaseBase + asset.name);
    assert.ok(asset.name === 'SHA256SUMS' || expectedDownloads.includes(asset.name), 'Manual edition in updater feed');
  }
}
for (const { mode, names: expectedDownloads, linux } of downloadGroups) {
  if (!expectedDownloads.length) continue;
  const folder = path.join(dist, 'downloads', version, mode);
  const entries = new Set();
  let linuxDigest;
  for (const line of fs.readFileSync(path.join(folder, 'SHA256SUMS'), 'utf8').trim().split('\n')) {
    const match = /^([a-f0-9]{64})  ([A-Za-z0-9][A-Za-z0-9._-]*)$/.exec(line.trimEnd());
    assert.ok(match && !entries.has(match[2]), 'Malformed or duplicate website checksum entry');
    const [, expectedHash, name] = match;
    const hash = createHash('sha256');
    for await (const chunk of fs.createReadStream(path.join(folder, name))) hash.update(chunk);
    assert.equal(hash.digest('hex'), expectedHash, `Website download checksum mismatch: ${name}`);
    if (mode && expectedDownloads.includes(name)) {
      const asset = Object.values(published.editions[mode]).find(e => e.downloadURL === releaseBase + mode + '/' + name);
      assert.equal(asset?.sha256, expectedHash, 'Download card digest differs from installer');
    }
    if (name === downloadNames.linuxDownloadURL) linuxDigest = expectedHash;
    entries.add(name);
  }
  for (const name of expectedDownloads) assert.ok(entries.has(name), `Website checksum missing: ${name}`);
  if (linux?.unsigned) {
    assert.ok(mode === 'full' || (process.env.CCBOX_UNSIGNED_HANDOFF === '1' && !process.env.GITHUB_ACTIONS),
      'Linux Lite and updates require a signature outside local handoff');
    assert.ok(!entries.has(downloadNames.linuxDownloadURL + '.sig'), 'Unsigned package has a signature');
  } else if (linux && compareVersions(version, '1.2.7') >= 0) {
    const name = downloadNames.linuxDownloadURL;
    assert.ok(entries.has(name + '.sig'), 'Linux installer signature is missing from the website');
    const key = createPublicKey(fs.readFileSync(path.join(root, 'internal/linuxsignature/ccbox-linux.pem')));
    verifySignature(key, name, linuxDigest, fs.readFileSync(path.join(folder, name + '.sig')));
  }
  const availableInstallers = [...entries].filter(name => /(?:\.(dmg|exe|deb|apk)|-MacSign\.zip)$/i.test(name)).sort();
  assert.deepEqual(availableInstallers, expectedDownloads.sort(), 'Website contains an unmapped or unofficial installer');
}
for (const [field] of previewLinks) {
  const previewNotes = fs.readFileSync(path.join(dist, published[field].releaseURL.slice(1)), 'utf8');
  assert.doesNotMatch(previewNotes, upstreamReleaseURL, 'Published preview notes link to an upstream service');
}
if (published.releaseURL) {
  const releaseNotes = fs.readFileSync(path.join(dist, published.releaseURL.slice(1)), 'utf8');
  assert.doesNotMatch(releaseNotes, upstreamReleaseURL, 'Published release notes link to an upstream service');
}
for (const code of codes) {
  const html = fs.readFileSync(path.join(dist,code === 'zh' ? '' : code,'index.html'),'utf8');
  const picker = html.match(/<details\b[^>]*id="site-language"[^>]*>([\s\S]*?)<\/details>/)?.[1];
  assert.ok(picker, `${code}: missing language picker`);
  const options = [...picker.matchAll(/<a\b[^>]*href="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(options.length,codes.length, `${code}: language dropdown missing options`);
  assert.deepEqual(options, codes.map(locale => `/${locale === 'zh' ? '' : locale + '/'}`), `${code}: incorrect language destinations`);
  assert.equal([...picker.matchAll(/aria-current="page"/g)].length, 1, `${code}: current language must be marked once`);
  assert.ok(!html.includes('<select'), `${code}: system popup selector remains`);
  assert.ok(html.includes('id="site-language"'), `${code}: missing language selector`);
  assert.ok(html.includes(`dir="${['ar','fa','ps','prs'].includes(code)?'rtl':'ltr'}"`), `${code}: incorrect reading direction`);
  for (const match of html.matchAll(/(?:src|href)="(\/[^"#]+)"/g)) {
    const relative = decodeURIComponent(match[1].slice(1));
    const target = path.join(dist,relative.endsWith('/') ? relative+'index.html' : relative);
    assert.ok(fs.existsSync(target), `${code}: broken local asset or link ${match[1]}`);
  }
  assert.ok(!html.includes('/Users/'), `${code}: local developer path leaked`);
  if (!published.editions && published.downloadURL) assert.ok(html.includes(`href="${published.downloadURL}"`), code + ": macOS download is missing");
  assert.doesNotMatch(html, /#insurance|days-used|退款|退钱|退錢|refund|无需注册|無需註冊/i);
  const primary = html.match(/<nav class="primary-links"[^>]*>([\s\S]*?)<\/nav>/)?.[1] ?? '';
  assert.deepEqual([...primary.matchAll(/<a href="([^"]+)"/g)].map(match => match[1]),
    ['#isolation', '#how', '#features', (code==='zh'?'/':'/'+code+'/')+'pricing/', '/docs/', '/releases/'], code + ': primary navigation');
  const hero = html.match(/<section class="hero wrap"[^>]*>([\s\S]*?)<\/section>/)?.[1];
  assert.ok(hero?.includes('href="#isolation"'));
  assert.doesNotMatch(hero.replace(/<[^>]+>/g, ''), /[，,]|环境就绪后|環境就緒後/);
  const releaseLabel = { zh: '新版上线', 'zh-TW': '新版上線', en: 'New release' }[code];
  const prefix = (editions?.version ?? published.version) + (code === 'en' ? ' ' : '');
  assert.equal(hero.match(/<span class="badge"><strong>([^<]+)<\/strong><span>[^<]*6[^<]*<\/span><\/span>/)?.[1], prefix + releaseLabel);
  assert.doesNotMatch(hero, /href="#trial"|<a class="badge"/);
  assert.match(hero, /class="hero-title-line".*class="hero-emphasis"/s);
  for (const id of ['isolation', 'feedback', 'trial']) {
    assert.equal(html.split('id="' + id + '"').length, 2, code + ': missing or duplicate ' + id);
  }
  assert.equal((html.match(/class="byline"/g) ?? []).length, 3);
  assert.equal((html.match(/src="\/avatars\/[123]\.svg"/g) ?? []).length, 3);
  assert.doesNotMatch(html, /使用场景示例|使用情境範例|sample comments|查看网络与检测指南|查看全部检测项|出口 IP 由你提供的线路决定|统计与隐私|连接云端/);
  if (code === 'zh') {
    const title = html.match(/<h2 id="comparison-title">([\s\S]*?)<\/h2>/)?.[1];
    assert.equal(title?.replace(/<[^>]+>/g, ''), '使用Claude你是否也这么难？');
  }
  const comparison = html.match(/<div class="comparison">([\s\S]*?)<\/table>/)?.[1] ?? '';
  assert.equal((comparison.match(/scope="col"/g) ?? []).length, 4);
  assert.equal((comparison.match(/scope="row"/g) ?? []).length, 4);
  assert.equal((comparison.match(/role="cell"/g) ?? []).length, 12);
  assert.equal((comparison.match(/<strong>/g) ?? []).length, 4);
  if (code === 'zh') {
    assert.ok(comparison.includes('常见问题'));
    assert.deepEqual([...comparison.matchAll(/<th scope="row"[^>]*>([^<]+)<\/th>/g)].map(m => m[1]), [
      '无法更改时区和语言', '文件不允许传到外网', '全局模式无法使用国内软件', '需要用到 MCP 调用某些软件',
    ]);
  }
  assert.match(comparison, /VPS[\s\S]*CCBox[\s\S]*MCP/);
  const dialog = html.match(/<dialog class="download-dialog"[^>]*>([\s\S]*?)<\/dialog>/)?.[1];
  assert.ok(dialog);
  assert.doesNotMatch(dialog.replace(/<[^>]*>/g, ''), /轻量版|輕量版|完整版|\b(?:Lite|Full)\b/);
  assert.doesNotMatch(dialog,/data-edition="full"|\/full\//);
  assert.doesNotMatch(dialog, /<(?:select|details|nav)\b|data-os=|data-chip=|class="reason"|class="released"|setup-preview/);
  const groups = [...dialog.matchAll(/data-group="([^"]+)"/g)].map(m => m[1]);
  assert.equal(groups.filter(p => p === 'Windows').length, 1);
  assert.equal(groups.filter(p => p === 'Linux').length, 1);
  const listed = editions && !published.editions && Object.values(editions.packages).some(p => p.lite);
  const expectedCards = editions && Object.entries(editions.packages).flatMap(([machine, pair]) =>
    ['lite'].filter(mode => !listed || pair[mode]).map(mode => machine + ':' + mode));
  const macs = listed ? Object.entries(editions.packages).filter(([name, p]) => name.startsWith('macOS') && (p.lite)).length
    : (editions || published.macosIntelDownloadURL || published.macosIntelPreview ? 2 : 1);
  assert.equal(groups.filter(p => p === 'macOS').length, macs ? 1 : 0);
  assert.equal((dialog.match(/data-machine="macOS(?: Intel)?"/g) ?? []).length, macs);
  if (!listed) assert.equal(dialog.split('data-edition="lite"').length - 1, 2 + macs);
  assert.equal((html.match(/data-topic="/g) ?? []).length, 4);
  assert.ok(dialog.includes(`CCBox v${editions?.version ?? published.version}`), code + ': wrong version in download dialog');
  assert.doesNotMatch(html, /<section[^>]*id="download"|quick-flow|agent-prompt/);
  assert.equal([...html.matchAll(/<a\b[^>]*\bdata-download-open(?:=|\s|>)/g)].length, 4);
  const checks = html.match(/<ol class="inspection-list">([\s\S]*?)<\/ol>/)?.[1] ?? '';
  const titles = [...checks.matchAll(/<h3>([^<]+)<\/h3>\s*<p>[^<]+<\/p>/g)].map(m => m[1]);
  assert.equal(titles.length, 11, code + ': expected an explanation for every check');
  if (code === 'zh') assert.deepEqual(titles, assessment({}).rows.map(row => row.title));
  const sections = html.split('</main>')[0].split('<section ');
  assert.ok(sections.at(-1).includes('id="projects"'), code + ': project comparison must come last');
  assert.equal(sections.filter(section => section.includes('class="topics"')).length, 1);
  assert.ok(html.includes('href="/docs/accounts/"'));
  const heroActions = html.match(/<div class="actions">([\s\S]*?)<\/div>/)?.[1] ?? '';
  assert.deepEqual([...heroActions.matchAll(/data-download-open="([^"]+)"/g)].map(m => m[1]), ['macOS', 'Windows', 'Linux']);
  assert.doesNotMatch(heroActions, /data-tour|<video|观看介绍|觀看介紹|Take a tour/);
  assert.ok(html.includes('aria-labelledby="platform-title"'), `${code}: platform dialog has no accessible title`);
  for (const platform of ['macOS', 'Windows', 'Linux']) {
    assert.ok(html.includes(`data-platform="${platform}"`), `${code}: missing ${platform} choice`);
  }
  if (editions) {
    const cards = [...dialog.matchAll(/<article [^>]*data-edition="([^"]+)" data-machine="([^"]+)"[^>]*>([\s\S]*?)<\/article>/g)];
    assert.deepEqual(cards.map(([, edition, machine]) => machine + ':' + edition).sort(), expectedCards.sort());
    for (const [, edition, machine, card] of cards) {
      const media = editions.packages[machine][edition];
      if (media) {
        assert.ok(card.includes('href="' + media.url + '"'));
        assert.equal(card.includes('data-preview'), media.unsigned);
        if (machine === 'Linux' && !media.unsigned) {
          assert.ok(card.includes('href="' + media.url + '.sig"'));
          assert.ok(card.includes('href="' + media.url.slice(0, media.url.lastIndexOf('/')+1) + 'ccbox-linux.pem"'));
        }
        assert.ok(card.includes('data-copy-hash="' + media.sha256 + '"'));
      } else {
        assert.match(card, /<button class="button"[^>]*disabled/);
        assert.ok(card.includes('href="/installers/"'));
        assert.doesNotMatch(card, /<a class="button"/);
      }
    }
  }
  const manual = Object.values(editions?.packages ?? {}).flatMap(pair => Object.values(pair)).filter(Boolean);
  if (manual.length) {
    const fallback = html.match(/<noscript>([\s\S]*?)<\/noscript>/)?.[1];
    const expectedLinks = manual.map(media => media.url).sort();
    if (published.editions) assert.deepEqual(editionLinks.map(([, url]) => url).sort(), expectedLinks);
    const latestSection = installers.match(/<section data-version="[^"]+"[^>]*>([\s\S]*?)<\/section>/)?.[1];
    for (const markup of [dialog, fallback, latestSection]) {
      const actual = [...markup.matchAll(/href="([^"]+\.(?:dmg|zip|exe|deb))"/g)].map(m => m[1]).sort();
      assert.deepEqual(actual, expectedLinks, code + ': wrong edition or old installer link');
    }
    for (const { url } of manual) {
      assert.ok(fallback?.includes('href="' + url + '"'), 'Missing no-JavaScript download ' + url);
      assert.ok(installers.includes('href="' + url + '"'), 'Missing installer page download ' + url);
    }
    assert.doesNotMatch(html, /data-platform="(?:Android|iOS)"|mobile-platforms|href="[^"]*\.apk"/i);
    continue;
  }
  const downloadPages = editions ? installers + html.match(/<noscript>([\s\S]*?)<\/noscript>/)?.[1] : html;
  const platformURLs = [
    ['macOS', published.downloadURL || published.macosPreview?.downloadURL],
    ['macOS Intel', published.macosIntelDownloadURL || published.macosIntelPreview?.downloadURL],
    ['Windows', published.windowsDownloadURL || published.windowsPreview?.downloadURL],
    ['Linux', published.linuxDownloadURL || published.linuxPreview?.downloadURL],
  ];
  for (const [platform, name] of Object.entries(published.hosted ?? {})) {
    assert.ok(Object.values(downloadNames).includes(name), `Unexpected hosted package: ${name}`);
    platformURLs.push([platform, `https://ccbox.org/downloads/${version}/${name}`]);
  }
  for (const platform of ["macOS", "Windows", "Linux"]) {
    assert.ok(html.includes(`data-download-open="${platform}"`), `${code}: missing ${platform} shortcut`);
  }
  const linuxURL = platformURLs.find(([platform, url]) => platform === 'Linux' && url)?.[1];
  if (linuxURL && !published.linuxPreview && compareVersions(version, '1.2.7') >= 0) {
    assert.ok(downloadPages.includes(`href="${linuxURL}.sig"`), `${code}: Linux signature link missing`);
    if (published.hostedLinuxPublicKey) {
      const keyURL = new URL('ccbox-linux.pem', linuxURL).href;
      assert.ok(downloadPages.includes(`href="${keyURL}"`), `${code}: Linux public key missing`);
    }
  }
  if (published.hostedStatus?.Windows === 'previewManual') {
    const label = { zh: '预览版 · 手动安装', 'zh-TW': '預覽版 · 手動安裝', en: 'Preview · manual install' }[code];
    const windows = downloadPages.match(/<article\b[^>]*data-platform="Windows"[^>]*>([\s\S]*?)<\/article>/)?.[1];
    if (editions) assert.ok(html.includes(label), code + ': missing local Windows manual download label');
    assert.ok(windows?.includes(editions ? '预览版 · 手动安装' : label), `${code}: Windows manual preview label missing`);
  }
  const installerLinks = [...downloadPages.matchAll(/href="([^"]+\.(?:dmg|exe|deb|apk))"/g)].map(match => match[1]);
  for (const [platform, url] of platformURLs) {
    if (!url) continue;
    if (platform === 'macOS' || platform === 'macOS Intel') {
      const chip = platform === 'macOS Intel' ? 'Intel' : 'AppleSilicon';
      const name = `CCBox-${version}-macOS-${chip}.dmg`;
      const links = [...downloadPages.matchAll(/<a\b[^>]*>/g)].map(m => m[0]).filter(link => link.includes(`href="${url}"`));
      assert.equal(links.filter(link => link.includes(`download="${name}"`)).length, 2, `${code}: wrong filename for ${chip}`);
    }
    assert.equal(installerLinks.filter(link => link === url).length, 2, `${code}: ${platform} installer must appear in its download entry and fallback`);
  }
  assert.equal(installerLinks.length, 2 * platformURLs.filter(([, url]) => url).length, `${code}: unexpected installer link`);
  for (const [platform, field] of [['macOS', 'macosPreview'], ['macOS Intel', 'macosIntelPreview'], ['Windows', 'windowsPreview'], ['Linux', 'linuxPreview']]) {
    if (!published[field]) continue;
    const card = html.match(new RegExp(`<article\\b[^>]*data-platform="${platform}"[^>]*>([\\s\\S]*?)<\\/article>`))?.[1];
    assert.ok(card?.includes('data-preview'), `${code}: ${platform} preview status is missing`);
    assert.ok(card?.includes(`href="${published[field].downloadURL}"`), `${code}: ${platform} preview download is missing`);
    assert.ok(card?.includes(`href="${published[field].releaseURL}"`), `${code}: ${platform} preview notes are missing`);
  }
  assert.doesNotMatch(html, /data-platform="(?:Android|iOS)"|mobile-platforms|\/platforms\/android\.svg|href="[^"]*\.apk"|href="\/docs\/mobile\/"/i, code + ': mobile download entry remains');
}
for (const retired of ['ru', 'ar', 'fa', 'ko', 'es', 'my', 'be', 'ps', 'prs', 'am', 'so', 'ti', 'fr']) {
  assert.ok(!fs.existsSync(path.join(dist, retired, 'index.html')), `${retired}: retired language page still published`);
}
console.log(`Verified ${codes.length} README languages, dropdowns, directions and local assets.`);

// Check actual guide pages and every cross-page anchor, including project bases.
const guideDir = path.join(dist, 'docs');
const guideFiles = fs.readdirSync(guideDir, { recursive: true }).filter(file => file.endsWith('index.html'));
assert.ok(guideFiles.length >= 12, 'User guide chapters are missing');
const guideSourceFiles = fs.readdirSync(path.join(root, 'docs/guide')).filter(file => file.endsWith('.md'));
assert.equal(guideFiles.length, guideSourceFiles.length, 'Guide source and routes have drifted');
for (const relative of guideFiles) {
  const filename = path.join(guideDir, relative);
  const html = fs.readFileSync(filename, 'utf8');
  assert.ok(html.includes('id="guide-search"'), `${relative}: missing search`);
  assert.ok(html.includes('id="guide-article"'), `${relative}: missing article`);
  assert.ok(html.includes('aria-label="前后章节"'), `${relative}: missing chapter navigation`);
  assert.ok(!html.includes('/Users/'), `${relative}: local developer path leaked`);
  assert.ok(!html.includes('<select'), `${relative}: system popup selector remains`);
  assert.equal([...html.matchAll(/<h1\b/g)].length, 1, `${relative}: expected one page title`);
  const current = `/docs/${relative.replace(/index\.html$/, '').replaceAll(path.sep, '/')}`;
  const pageURL = new URL(current, site ?? 'https://example.test');
  for (const [, reference] of html.matchAll(/<a\b[^>]*\bhref="([^"]+)"/gi)) {
    const href = reference.replaceAll('&amp;', '&');
    const url = new URL(href, pageURL);
    if (url.origin !== pageURL.origin) continue;
    const local = decodeURIComponent(url.pathname.slice(1));
    const target = path.join(dist, !local || local.endsWith('/') ? local + 'index.html' : local);
    assert.ok(fs.existsSync(target), `${relative}: broken guide link ${href}`);
    if (url.hash) {
      const targetHTML = fs.readFileSync(target, 'utf8');
      const id = decodeURIComponent(url.hash.slice(1));
      assert.ok(targetHTML.includes(`id="${id}"`), `${relative}: missing anchor ${href}`);
    }
  }
}
for (const code of codes) {
  const html = fs.readFileSync(path.join(dist, code === 'zh' ? '' : code, 'index.html'), 'utf8');
  assert.ok(html.includes('href="/docs/"'), `${code}: homepage needs a guide entry`);
}
console.log(`Verified ${guideFiles.length} user guide pages, local links, anchors, search and homepage entries.`);

const agentGuide = fs.readFileSync(path.join(dist, 'agent.md'), 'utf8');
assert.equal(agentGuide, fs.readFileSync(path.join(dist, 'llms-full.txt'), 'utf8'), 'Agent text copies must share the same source');
assert.ok(agentGuide.includes('agent capabilities') && agentGuide.includes('job_not_found'), 'Agent guide lacks discovery or recovery contract');
assert.ok(!agentGuide.includes('title: 让 Agent'), 'Agent Markdown must omit frontmatter');
for (const name of ["agent.md", "llms.txt", "llms-full.txt"]) {
  const text = fs.readFileSync(path.join(dist, name), "utf8");
  assert.doesNotMatch(text, /github\.com|github\.io|claude-cage\.com/i, name + ": upstream service in published guide");
}
for (const name of ["install.sh", "cage-install.sh", "agent-bootstrap.mjs", "first-run-2026-11.jpg", "workbench-2026-11.jpg"]) {
  assert.ok(!fs.existsSync(path.join(dist, name)), name + ": retired upstream asset was published");
}
assert.ok(fs.readFileSync(path.join(dist, "docs/agent/index.html"), "utf8").includes("JSON 结果和异步任务"), "Rendered Agent guide missing");
const home = fs.readFileSync(path.join(dist, "index.html"), "utf8");
for (const name of ["workbench-1.3.1.png", "accounts-preview.jpg"]) {
  assert.ok(fs.existsSync(path.join(dist, name)), name + ": preview missing");
  assert.ok(home.includes(`src="/${name}"`), name + ": homepage preview missing");
}
assert.ok(home.includes('class="inspection-list"') && !home.includes('class="gallery-buttons"'), "Homepage preview sections missing");
assert.doesNotMatch(home, /data-frame=|data-slide=|data-tour|first-launch-preview\.jpg|lines-preview\.jpg|checks-preview\.jpg/);
assert.doesNotMatch(home, /(?:browser|network)-checks\.[\w-]+\.png/, "Obsolete client screenshots");
assert.doesNotMatch(home, /community-browser-check|FuckClaude/i, "Upstream browser-check material remains");
for (const [file, shots] of Object.entries({
  "docs/index.html": ["first-launch"],
  "docs/installation/index.html": ["first-launch"],
  "docs/workbench/index.html": ["workbench"],
  "docs/network/index.html": ["lines", "checks"],
})) {
  const html = fs.readFileSync(path.join(dist, file), "utf8");
  for (const shot of shots) assert.ok(html.includes(`src="/${shot}-preview.jpg"`), `${file}: missing ${shot} preview`);
}
console.log("Verified homepage preview sections, Agent guides, and absence of upstream routes.");
