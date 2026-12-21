import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { mkdir } from 'node:fs/promises';
import { readSiteRelease } from './stage-downloads.mjs';
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.CAGE_PLAYWRIGHT_MODULE || 'playwright');
const origin = process.env.CAGE_SITE_URL || 'http://127.0.0.1:4833/';
const output = process.env.CAGE_SITE_REPORT || '_output/platform-publication/site';
const release = await readSiteRelease();
const expected = {
  macOS: release.downloadURL || release.macosPreview?.downloadURL || '/docs/installation/',
  Windows: release.windowsDownloadURL || release.windowsPreview?.downloadURL || '/docs/installation/',
  Linux: release.linuxDownloadURL || release.linuxPreview?.downloadURL || '/docs/installation/',
};
if (release.macosIntelDownloadURL || release.macosIntelPreview) {
  expected['macOS Intel'] = release.macosIntelDownloadURL || release.macosIntelPreview.downloadURL;
}
for (const [platform, filename] of Object.entries(release.hosted ?? {})) {
  expected[platform] = `https://ccbox.org/downloads/${release.version}/${filename}`;
}
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ headless: true, executablePath: process.env.CAGE_TEST_BROWSER_PATH });
try {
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
    assert.equal(await page.locator('#isolation article').count(), 3);
    assert.equal(await page.locator('#trial .editions article').count(), 2);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await page.screenshot({ path: `${output}/hero-${route.replaceAll('/', '') || 'zh'}-${width}.png`, animations: 'disabled' });
    await page.locator('.actions [data-download-open="Linux"]').click();
    const dialog = page.getByRole('dialog');
    await dialog.waitFor({ state: 'visible' });
    const visiblePlatforms = () => dialog.locator('[data-platform]:visible').evaluateAll(cards => cards.map(card => card.dataset.platform));
    assert.deepEqual(await visiblePlatforms(), ['Linux']);
    assert.equal(await dialog.locator('select, details').count(), 0);
    assert.equal(await dialog.locator('.editions .reason:visible').count(), 2);
    assert.equal(await dialog.locator('#platform-title').evaluate(el => el === document.activeElement), true);
    for (const index of [0, 1]) {
      await dialog.locator('[data-edition="' + index + '"]').click();
      assert.ok(await dialog.locator('[data-steps="' + index + '"]').isVisible());
      assert.equal(await dialog.locator('[data-steps]:visible').count(), 1);
    }
    for (const [platform, target] of Object.entries(expected)) {
      const isMac = platform.startsWith('macOS');
      await dialog.locator('[data-os="' + (isMac ? 'macOS' : platform) + '"]').click();
      if (isMac) {
        if (expected['macOS Intel']) {
          assert.deepEqual(await visiblePlatforms(), []);
          assert.ok(await dialog.locator('[data-select-chip]').isVisible());
        }
        await dialog.locator('[data-chip="' + platform + '"]').click();
      }
      assert.deepEqual(await visiblePlatforms(), [platform]);
      const option = dialog.locator('[data-platform="' + platform + '"]');
      assert.ok((await option.locator('h3').innerText()).endsWith(platform === 'macOS' ? 'macOS Apple Silicon' : platform));
      assert.equal(await option.locator('a.button').getAttribute('href'), target);
      assert.doesNotMatch(target, /github\.com|github\.io/i);
      if (!process.env.CCBOX_OFFLINE_PREVIEW) {
        const response = await page.request.head(new URL(target, origin).href);
        assert.equal(response.status(), 200, platform + ' destination is unavailable');
      }
    }
    if (release.hostedStatus?.Windows === 'previewManual') {
      const status = await dialog.locator('[data-platform="Windows"] .platform-status').textContent();
      const label = { '': '预览版 · 手动安装', 'zh-TW/': '預覽版 · 手動安裝', 'en/': 'Preview · manual install' }[route];
      assert.equal(status.trim(), label);
    } else if (!release.windowsDownloadURL && release.windowsPreview?.downloadURL) {
      const status = await dialog.locator('[data-platform="Windows"] .platform-status').textContent();
      assert.ok(status.trim() && !status.trim().startsWith('.exe'), 'unsigned Windows requires an explicit label');
      if (!route) assert.match(status, /未签名/);
    }
    const bounds = await dialog.boundingBox();
    assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= width + 1, 'download chooser overflows viewport');
    await page.screenshot({ path: `${output}/${route.replaceAll('/', '') || 'zh'}-${width}.png` });
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'hidden' });
    for (const platform of ['macOS', 'Windows']) {
      await page.locator(`.actions [data-download-open="${platform}"]`).click();
      await dialog.waitFor({ state: 'visible' });
      const selected = platform === 'macOS' && 'macOS Intel' in expected ? [] : [platform];
      assert.deepEqual(await visiblePlatforms(), selected);
      await page.keyboard.press('Escape');
      await dialog.waitFor({ state: 'hidden' });
      assert.equal(await page.locator(`.actions [data-download-open="${platform}"]`).evaluate(el => el === document.activeElement), true);
    }
    await page.goto(new URL(`${route}#download`, origin).href);
    await dialog.waitFor({ state: 'visible' });
    assert.equal(await dialog.locator('[data-os][aria-pressed=true]').count(), 1);
    await dialog.locator('.dialog-close').click();
    await dialog.waitFor({ state: 'hidden' });
    await page.waitForURL(new URL(route, origin).href);
    await page.locator('#preview [data-tour]').click();
    const gallery = page.locator('dialog.tour');
    await gallery.waitFor({ state: 'visible' });
    for (const name of ['workbench', 'first-launch', 'lines', 'checks', 'accounts']) {
      const photo = gallery.locator('figure:not([hidden]) img');
      assert.equal(await photo.getAttribute('src'), `/${name}-preview.jpg`);
      await photo.evaluate(img => img.decode());
      await page.keyboard.press('ArrowRight');
    }
    await page.keyboard.press('Escape');
    await gallery.waitFor({ state: 'hidden' });
    await page.locator('.badge').click();
    await page.waitForURL(new URL(route + '#trial', origin).href);
    await dialog.locator('#trial .trial-terms').waitFor({ state: 'visible' });
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'hidden' });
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
      await page.locator('[data-frame="' + i + '"]').click();
      assert.equal(await page.locator('#preview img').getAttribute('alt'), await gallery.locator('figure img').nth(i).getAttribute('alt'));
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
  assert.equal(await page.locator('noscript a').count(), Object.keys(expected).length);
  for (const url of new Set(Object.values(expected))) await page.locator(`noscript a[href="${url}"]`).first().waitFor({ state: 'visible' });
  await context.close();
  console.log('PASS: configured packages or local installation guides, desktop/mobile/localized layout, modal open/close, deep link and no-JavaScript downloads');
} finally { await browser.close(); }
