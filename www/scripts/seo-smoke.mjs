// Run against a local build with dummy public IDs only. No outbound traffic.
import {createRequire} from 'node:module';
import assert from 'node:assert/strict';

const require=createRequire(import.meta.url);
const {chromium}=require(process.env.CAGE_PLAYWRIGHT_MODULE || 'playwright');
const origin=new URL(process.env.CAGE_SITE_URL || 'http://127.0.0.1:4822/').origin;
assert.match(origin,/^http:\/\/(localhost|127\.0\.0\.1):\d+$/);
const browser=await chromium.launch({headless:true,executablePath:process.env.CAGE_TEST_BROWSER_PATH});
try{
  const page=await browser.newPage({viewport:{width:390,height:844}});
  page.setDefaultTimeout(6000);
  const errors=[];
  page.on('pageerror',error=>errors.push(error.message));
  await page.route('**/*',route=>new URL(route.request().url()).origin===origin ? route.continue() : route.abort());
  await page.addInitScript(()=>{
    document.addEventListener('click',event=>{
      if (event.target.closest('a[download],a[data-article-download]')) event.preventDefault();
    },true);
  });
  const events=()=>page.evaluate(()=>Array.from(window.dataLayer||[]).filter(e=>e[0]==='event').map(e=>[e[1],e[2]]));
  await page.goto(origin+'/?private=do-not-record#top');
  const config=await page.evaluate(()=>window.dataLayer?.find(e=>e[0]==='config')?.[2]);
  assert.equal(config?.page_location,origin+'/');
  assert.equal(config.allow_google_signals,false);
  assert.equal(config.allow_ad_personalization_signals,false);
  await page.locator('#menu').click();
  await page.locator('.explore summary').click();
  await page.locator('.explore [href="/learn/"]').waitFor();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await page.locator('.actions [data-download-open="Windows"]').click();
  const card=page.locator('.package-card[data-machine="Windows"][data-edition="full"]');
  await card.locator('.pick-package').click();
  await card.locator('a.button').click();
  const home=await events();
  assert.deepEqual(home.map(e=>e[0]),['download_open','platform_select','edition_select','download_click']);
  assert.deepEqual(home.at(-1)[1],{platform_name:'Windows',edition:'full'});
  assert.ok(!JSON.stringify(home).includes('do-not-record'));
  await page.goto(origin+'/learn/first-project/');
  await page.locator('[data-article-download]').click();
  assert.deepEqual((await events()).map(e=>e[0]),['guide_view','article_download_click']);
  await page.goto(origin+'/features/environment-check/');
  assert.deepEqual((await events()).map(e=>e[0]),['feature_view']);
  assert.equal(await page.locator('.guide-prose ol li').count(),11);
  await page.goto(origin+'/installers/');
  await page.locator('[data-machine="macOS Intel"][data-edition="lite"] a.button').click();
  assert.deepEqual(await events(),[['download_click',{platform_name:'macOS Intel',edition:'lite'}]]);
  await page.goto(origin+'/');
  await page.locator('#menu').click();
  await page.locator('.primary-links [data-purchase]').click();
  await page.waitForURL(origin+'/pricing/');
  assert.equal((await events()).filter(e=>e[0]==='purchase_guide_view').length,1);
  assert.equal(await page.locator('main [data-plan]:visible').count(),3);
  assert.equal(await page.locator('main button,main form').count(),0);
  await page.locator('main a[href="/support/#buy"]').click();
  await page.locator('#estimate').waitFor();
  assert.deepEqual(errors,[]);
  console.log('PASS: explore navigation, 11 checks, pricing, redemption help, analytics events and query-free page location. External requests blocked.');
}finally{await browser.close()}
