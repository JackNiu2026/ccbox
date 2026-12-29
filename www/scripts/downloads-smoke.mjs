import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { mkdir } from 'node:fs/promises';
import { publicInstallerCatalog as installerCatalog } from '../src/lib/edition-routes.mjs';
import { readSiteRelease } from './stage-downloads.mjs';
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || 'playwright');
const origin = process.env.CAGE_SITE_URL || 'http://127.0.0.1:4833/';
const output = process.env.CAGE_SITE_REPORT || '_output/platform-publication/site';
const release = await readSiteRelease();
const editions = installerCatalog(release, require('../src/data/editions.json'));
const listed = editions && !release.editions && Object.values(editions.packages).some(p => p.lite);
const modesFor = machine => ['lite'].filter(mode => !listed || editions.packages[machine][mode]);
const expected = {
  macOS: release.downloadURL || release.macosPreview?.downloadURL || '/docs/installation/',
  Windows: release.windowsDownloadURL || release.windowsPreview?.downloadURL || '/docs/installation/',
  Linux: release.linuxDownloadURL || release.linuxPreview?.downloadURL || '/docs/installation/',
};
if (editions || release.macosIntelDownloadURL || release.macosIntelPreview) {
  expected['macOS Intel'] = release.macosIntelDownloadURL || release.macosIntelPreview?.downloadURL || '/docs/installation/';
}
for (const [platform, filename] of Object.entries(release.hosted ?? {})) {
  expected[platform] = `https://ccbox.org/downloads/${release.version}/${filename}`;
}
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
try {
  const manual = Object.values(editions?.packages ?? {}).flatMap(pair => Object.values(pair)).filter(Boolean);
  if (manual.length) {
    const listing = await browser.newPage();
    await listing.goto(new URL('installers/', origin).href);
    const urls = await listing.locator('main a.button').evaluateAll(items => items.map(el => el.getAttribute('href')));
    const previous = listed ? installerCatalog(release, require('../src/data/previous-editions.json')) : undefined;
    const older = Object.values(previous?.packages ?? {}).map(pair => pair.lite);
    assert.deepEqual(urls.sort(), [...manual, ...older].map(media => media.url).sort());
    await listing.close();
  } else if (release.hosted) {
    const archive = await browser.newPage();
    await archive.goto(new URL('installers/', origin).href);
    for (const [platform, url] of Object.entries(expected)) {
      const option = archive.locator('[data-platform="' + platform + '"]');
      assert.equal(await option.locator('a.button').getAttribute('href'), url);
      const asset = release.updateAssets.find(item => item.browser_download_url === url);
      assert.ok((await option.innerText()).includes((asset.size / 1048576).toFixed(1) + ' MiB'));
      if (!process.env.CCBOX_OFFLINE_PREVIEW) {
        const response = await archive.request.head(url);
        assert.equal(response.status(), 200);
        assert.equal(Number(response.headers()['content-length']), asset.size);
      }
    }
    assert.match(await archive.locator('[data-platform="Windows"]').innerText(), /预览版 · 手动安装/);
    await archive.close();
  }
  for (const { route, width, height } of [{ route: '', width: 1280, height: 900 }, { route: '', width: 390, height: 844 }, { route: 'en/', width: 1280, height: 900 }, { route: 'zh-TW/', width: 390, height: 844 }]) {
    const page = await browser.newPage({ viewport: { width, height } });
    page.setDefaultTimeout(7500);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(new URL(route, origin).href);
    await page.evaluate(() => document.fonts.ready);
    const menu = page.locator('#menu');
    if (await menu.isVisible()) {
      await menu.press('Enter');
      assert.equal(await page.locator('.primary-links a:focus').count(), 1);
      await page.keyboard.press('Escape');
      assert.equal(await menu.getAttribute('aria-expanded'), 'false');
      await menu.click();
    }
    assert.equal(await page.locator('.primary-links a:visible').count(), 6);
    await page.locator('.primary-links [href="#how"]').click();
    await page.locator('.primary-links [href="#how"][aria-current="location"]').waitFor({ state: 'attached' });
    assert.equal(await menu.getAttribute('aria-expanded'), 'false');
    await page.goto(new URL(route, origin).href);
    await page.evaluate(() => document.fonts.ready);
    assert.equal(await page.locator('.actions [data-tour]').count(), 0);
    assert.equal(await page.locator('.float[href="#preview"]').count(), 0);
    assert.equal(await page.locator('.points li').count(), 4);
    assert.match(await page.locator('.hero h1').innerText(), /Claude.*CCBox/);
    assert.doesNotMatch(await page.locator('.hero').innerText(), /[，,]|环境就绪后|環境就緒後/);
    assert.equal(await page.locator('#feedback .byline img').count(), 3);
    assert.equal(await page.locator('#isolation tbody tr').count(), 4);
    assert.equal(await page.locator('#isolation th[scope="col"]').count(), 4);
    assert.ok(await page.locator('#isolation thead th').evaluateAll(headers =>
      headers.every(th => getComputedStyle(th).textAlign === 'center' &&
        getComputedStyle(th).fontSize === getComputedStyle(headers[0]).fontSize &&
        getComputedStyle(th).fontWeight === getComputedStyle(headers[0]).fontWeight &&
        th.querySelector('span > svg') && getComputedStyle(th.firstElementChild).justifyContent === 'center')));
    assert.equal(await page.locator('#preview img').count(), 1);
    assert.equal(await page.locator('[data-tour], [data-frame], .gallery-buttons, .tour').count(), 0);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await page.screenshot({ path: `${output}/hero-${route.replaceAll('/', '') || 'zh'}-${width}.png`, animations: 'disabled' });
    const dialog = page.locator('dialog.download-dialog');
    for (const system of ['Linux', 'macOS', 'Windows']) {
      const opener = page.locator('.actions [data-download-open="' + system + '"]');
      await opener.click();
      await dialog.waitFor({ state:'visible' });
      const machines = Object.keys(expected).filter(platform => platform.startsWith(system));
      const cards = dialog.locator('.package-card:visible');
      assert.deepEqual(await cards.evaluateAll(nodes => nodes.map(n => n.dataset.machine + ':' + n.dataset.edition)),
        machines.flatMap(machine => modesFor(machine).map(mode => machine + ':' + mode)));
      assert.equal(await dialog.locator('nav,select,details,[data-os],[data-chip],.released').count(), 0);
      assert.equal(await dialog.locator('#platform-title').evaluate(el => el === document.activeElement), true);
      assert.equal(await dialog.locator('.selected').count(), 1);
      assert.equal(await cards.first().getAttribute('data-edition'), 'lite');
      assert.equal(await cards.first().locator('.pick-package').getAttribute('aria-pressed'), 'true');
      assert.equal(await dialog.locator('.package-pair:visible').count(), 1);
      if (system === 'macOS' && machines.length === 2) {
        const [apple, intel] = await cards.evaluateAll(nodes => nodes.map(n => n.getBoundingClientRect().toJSON()));
        assert.ok(apple.right < intel.left && Math.abs(apple.top - intel.top) < 1, 'Mac architectures should be side by side');
        assert.ok(await cards.evaluateAll(nodes => nodes.every(n => n.scrollWidth <= n.clientWidth + 1)));
      }
      assert.ok(await dialog.locator('.dialog-close').evaluate(button => {
        const b = button.getBoundingClientRect(), icon = button.querySelector('svg').getBoundingClientRect();
        return Math.abs(b.width - b.height) < 1 && Math.abs(b.left + b.right - icon.left - icon.right) < 1 &&
          Math.abs(b.top + b.bottom - icon.top - icon.bottom) < 1;
      }));
      for (const card of await cards.all()) {
        await card.locator('.pick-package').click();
        assert.equal(await dialog.locator('.selected').count(), 1);
        assert.equal(await card.locator('.pick-package').getAttribute('aria-pressed'), 'true');
        await dialog.evaluate(d => Promise.all(d.getAnimations({ subtree: true }).map(a => a.finished.catch(() => {}))));
        if (await cards.count() > 1) assert.notEqual(await card.evaluate(el => getComputedStyle(el).backgroundColor),
          await dialog.locator('.package-card:not(.selected):visible').first().evaluate(el => getComputedStyle(el).backgroundColor));
        const edition = await card.getAttribute('data-edition');
        const machine = await card.getAttribute('data-machine');
        const media = editions && editions.packages[machine][edition];
        if (editions) assert.ok((await card.innerText()).includes('v' + editions.version));
        if (media) {
          const link = card.locator('a.button');
          assert.equal(await link.getAttribute('href'), media.url);
          assert.equal(await card.locator('[data-preview]').count(), media.unsigned ? 1 : 0);
          if (!process.env.CCBOX_OFFLINE_PREVIEW && !route && width > 1000) {
            const response = await page.request.head(new URL(media.url, origin).href);
            assert.equal(response.status(), 200, media.url);
            assert.equal(Number(response.headers()['content-length']), media.size);
          }
          assert.equal(await card.locator('[data-copy-hash]').getAttribute('data-copy-hash'), media.sha256);
        } else if (editions || edition === 'full') {
          if (editions) assert.equal(await card.locator('a[href="/installers/"]').count(), 1);
          assert.equal(await card.locator('a.button').count(), 0);
          assert.equal(await card.locator('button.button:disabled').count(), 1);
        }
      }
      if (!editions) for (const machine of machines) {
        const card = dialog.locator('[data-platform="' + machine + '"]:visible');
        const url = expected[machine];
        assert.doesNotMatch(url, /github\.com|github\.io/i);
        if (!url.includes('/docs/')) {
          assert.equal(await card.locator('a.button').getAttribute('href'), url);
          assert.equal(await card.locator('a[href$="/SHA256SUMS"]').count(), 1);
          const asset = release.updateAssets?.find(a => a.name === url.split('/').pop());
          if (asset?.size) assert.ok((await card.innerText()).includes((asset.size / 1048576).toFixed(1) + ' MiB'));
          if (asset?.digest) assert.equal(await card.locator('[data-copy-hash]').getAttribute('data-copy-hash'), asset.digest.slice(7));
        }
        if (!process.env.CCBOX_OFFLINE_PREVIEW && !route && width > 1000) {
          const response = await page.request.head(new URL(url, origin).href);
          assert.equal(response.status(), 200, machine + ' destination is unavailable');
        }
      }
      const bounds = await dialog.boundingBox();
      assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= width + 1);
      assert.ok(await dialog.evaluate(d => d.scrollWidth <= d.clientWidth + 1));
      await page.screenshot({ path: `${output}/${route.replaceAll('/', '') || 'zh'}-${width}-${system}.png` });
      await page.keyboard.press('Escape');
      await dialog.waitFor({ state:'hidden' });
      assert.equal(await opener.evaluate(el => el === document.activeElement), true);
    }
    if (!editions && release.hostedStatus?.Windows === 'previewManual') {
      const status = await dialog.locator('[data-platform="Windows"] .platform-status').textContent();
      const label = { '': '预览版 · 手动安装', 'zh-TW/': '預覽版 · 手動安裝', 'en/': 'Preview · manual install' }[route];
      assert.equal(status.trim(), label);
    } else if (!release.windowsDownloadURL && release.windowsPreview?.downloadURL) {
      const status = await dialog.locator('[data-platform="Windows"] .platform-status').textContent();
      assert.ok(status.trim() && !status.trim().startsWith('.exe'), 'unsigned Windows requires an explicit label');
      if (!route) assert.match(status, /未签名/);
    }
    await page.goto(new URL(`${route}#download`, origin).href);
    await dialog.waitFor({ state: 'visible' });
    assert.equal(await dialog.locator('.selected:visible').count(), 1);
    await dialog.locator('.dialog-close').click();
    await dialog.waitFor({ state: 'hidden' });
    await page.waitForURL(new URL(route, origin).href);
    await page.locator('#preview img').evaluate(img => img.decode());
    const preview = await page.locator('#preview img').evaluate(img => ({
      path: new URL(img.currentSrc).pathname, width: img.naturalWidth, height: img.naturalHeight,
      deviation: Math.abs(img.clientHeight - img.clientWidth * img.naturalHeight / img.naturalWidth),
    }));
    assert.equal(preview.path, '/workbench-1.3.1.png');
    assert.deepEqual([preview.width, preview.height], [1266, 843]);
    assert.ok(preview.deviation < 2, 'Homepage screenshot is stretched');
    await page.locator('.badge').click();
    assert.equal(page.url(), new URL(route, origin).href);
    assert.equal(await page.locator('dialog[open]').count(), 0);
    await page.goto(new URL(route + '#trial', origin).href);
    await page.locator('dialog#trial').waitFor({ state: 'visible' });
    await page.keyboard.press('Escape');
    await page.locator('dialog#trial').waitFor({ state: 'hidden' });
    assert.equal(await page.locator('#how li').count(), 11);
    if (!route && width > 1000) {
      await page.locator('.replay').click();
      await page.locator('[data-scan]:not(.ready)').waitFor();
      await page.locator('[data-scan].ready').waitFor();
      assert.equal(await page.locator('[data-total]').innerText(), '11');
    }
    for (const i of [0, 1, 2, 3]) {
      await page.locator('[data-topic="' + i + '"]').click();
      assert.ok(await page.locator('[data-example="' + i + '"]').isVisible());
      assert.equal(await page.locator('[data-example]:visible').count(), 1);
    }
    assert.equal(await page.locator('main > section').last().getAttribute('id'), 'projects');
    assert.equal(await page.locator('section#download').count(), 0);
    await page.locator('#feedback').scrollIntoViewIfNeeded();
    await page.locator('#feedback img').evaluateAll(images => Promise.all(images.map(img => img.decode())));
    assert.deepEqual(errors, []);
    await page.close();
  }
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage(); await page.goto(origin);
  const fallback = Object.entries(expected).flatMap(([machine, url]) => {
    const links = Object.values(editions?.packages[machine] ?? {}).filter(Boolean).map(item => item.url);
    return listed || links.length ? links : [url];
  });
  assert.equal(await page.locator('noscript a').count(), fallback.length);
  for (const url of new Set(fallback)) await page.locator(`noscript a[href="${url}"]`).first().waitFor({ state: 'visible' });
  await context.close();
  console.log('PASS: configured packages or local installation guides, desktop/mobile/localized layout, modal open/close, deep link and no-JavaScript downloads');
} finally { await browser.close(); }
