import { verifyLinuxGuide } from './verify-linux-guide.mjs';
// Check the static pages that crawlers receive without running JavaScript.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {publicInstallerCatalog as installerCatalog} from '../src/lib/edition-routes.mjs';
import {readSiteRelease} from './stage-downloads.mjs';

const root=fileURLToPath(new URL('../',import.meta.url));
const dist=path.resolve(root,process.env.CCBOX_SITE_DIST || 'dist');
const read=file=>fs.readFileSync(path.join(dist,file),'utf8');
const origin=new URL(process.env.SITE_URL?.trim() || 'https://ccbox.org/').origin;
const release=await readSiteRelease(root);
const catalog=installerCatalog(release,JSON.parse(fs.readFileSync(path.join(root,'src/data/editions.json'))));
const version=catalog?.version ?? release.version;
const pages=new Map(fs.readdirSync(dist,{recursive:true}).filter(f=>f.endsWith('index.html'))
  .map(f=>['/'+f.replaceAll(path.sep,'/').slice(0,-10),read(f)]));
const urls=[...read('sitemap.xml').matchAll(/<loc>([^<]+)<\/loc>/g)].map(match=>match[1]);
assert.deepEqual(urls.sort(),Array.from(pages.keys(),p=>origin+p).sort(),'Sitemap must exactly match published routes');
assert.ok(read('robots.txt').includes('Sitemap: '+origin+'/sitemap.xml'));
assert.doesNotMatch(read('robots.txt'),/^Disallow:\s*\//mi);
assert.match(read('404.html'),/name="robots" content="noindex"/);
const languages={'zh-CN':'/','zh-TW':'/zh-TW/',en:'/en/','x-default':'/'};
const titles=new Set(),descriptions=new Set(),links=new Map();
for(const [route,html] of pages){
  const one=(re,label)=>{
    const matches=[...html.matchAll(re)];
    assert.equal(matches.length,1,route+' '+label);
    return matches[0][1];
  };
  const title=one(/<title>([^<]+)<\/title>/g,'title');
  const desc=one(/<meta name="description" content="([^"]+)"/g,'description');
  assert.ok(!titles.has(title) && !descriptions.has(desc),route+' duplicate title or description');
  titles.add(title);
  descriptions.add(desc);
  one(/<h1\b/g,'h1');
  assert.doesNotMatch(html,/<meta[^>]*noindex/i,route);
  assert.equal(one(/<link rel="canonical" href="([^"]+)"/g,'canonical'),origin+route);
  assert.equal(one(/<meta property="og:url" content="([^"]+)"/g,'share URL'),origin+route);
  const data=JSON.parse(one(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g,'structured data'));
  const graph=data['@graph'];
  const isHome=Object.values(languages).includes(route);
  if(isHome){
    const alternates=[...html.matchAll(/<link rel="alternate" hreflang="([^"]+)" href="([^"]+)"/g)];
    assert.equal(alternates.length,4,route);
    for(const [lang,href] of Object.entries(languages))
      assert.ok(alternates.some(m=>m[1]===lang && m[2]===origin+href),route+' '+lang);
  } else {
    assert.ok(graph.some(item=>item['@type']==='BreadcrumbList'),route);
  }
  if(isHome || route==='/installers/'){
    const app=graph.find(item=>item['@type']==='SoftwareApplication');
    assert.equal(app.softwareVersion,version,route+' wrong manual edition');
    assert.equal(app.url,origin+route);
    assert.equal(app.installUrl,origin+'/installers/');
  }
  const bottom=html.match(/<footer\b[^>]*>[\s\S]*?<small>([\s\S]*?)<\/small>\s*<\/div>\s*<\/footer>/)?.[1] ?? '';
  const contacts=[...bottom.matchAll(/<bdi[^>]*>([^<]+)<\/bdi>([^<]+)/g)].map(m=>[m[1],m[2].trim()]);
  assert.deepEqual(contacts.map(([email])=>email),['hello@ccbox.org','support@ccbox.org'],route+' footer contacts');
  assert.ok(!bottom.includes('mailto:'),route+' footer must use plain text');
  if (!/^\/(en|zh-TW)\//.test(route)) assert.deepEqual(contacts.map(([,label])=>label),['联系我们','售后及建议'],route);
  const targets=new Set();
  for(const [,href] of html.matchAll(/<a\b[^>]*\bhref="([^"]+)"/g)){
    const url=new URL(href,origin+route);
    if(url.origin!==origin || url.pathname.startsWith('/downloads/')) continue;
    if(url.pathname.endsWith('/')){
      assert.ok(pages.has(url.pathname),route+' broken '+href);
      targets.add(url.pathname);
      if(url.hash) assert.ok(pages.get(url.pathname).includes('id="'+decodeURIComponent(url.hash.slice(1))+'"'),route+' missing '+href);
    }else assert.ok(fs.existsSync(path.join(dist,decodeURIComponent(url.pathname))),route+' missing '+href);
  }
  for(const [tag] of html.matchAll(/<img\b[^>]*>/g)){
    assert.match(tag,/\balt="/,route+' image alt');
    const src=tag.match(/\bsrc="([^"]+)"/)?.[1];
    assert.ok(src && fs.existsSync(path.join(dist,src)),route+' missing '+src);
  }
  links.set(route,targets);
}
const found=new Set(['/']);
for(const route of found) for(const target of links.get(route)) found.add(target);
assert.deepEqual(found,new Set(pages.keys()),'Every page must be reachable by HTML links');
for(const [group,count] of Object.entries({features:8,learn:10,compare:3}))
  assert.ok([...pages.keys()].filter(path=>path.startsWith('/'+group+'/')).length>=count+1,group);
for(const [key,name] of [['PUBLIC_GOOGLE_SITE_VERIFICATION','google-site-verification'],['PUBLIC_BAIDU_SITE_VERIFICATION','baidu-site-verification']]){
  const tag=pages.get('/').match(new RegExp('<meta name="'+name+'" content="([^"]+)"'))?.[1];
  assert.equal(tag,process.env[key]?.trim() || undefined,key);
}
const support=pages.get('/support/');
for (const route of ['/support/', '/docs/purchase/', '/docs/accounts/']) {
  assert.ok(pages.get(route).includes('产品订购 → 兑换激活码'), route + ' must explain code redemption');
}
for (const [route, html] of pages) {
  assert.doesNotMatch(html, /软件内购买待开放|在线支付尚未开放|軟體內購買尚未開放|In-app purchases coming soon/i, route);
}
assert.ok(support.includes('id="buy"') && support.includes('href="/pricing/"'));
for (const [route,html] of pages) {
  assert.ok(!/40369953|data-contact=|ccbox:contact-copied|contact_copy|QQ 客服/.test(html),route+' obsolete purchase channel');
}
for (const root of ['/','/en/','/zh-TW/']) {
  const path=root+'pricing/';
  const html=pages.get(path);
  assert.ok(pages.get(root).includes('href="'+path+'" data-purchase'),root+' price navigation');
  for(const [lang,prefix] of Object.entries(languages)) {
    assert.ok(html.includes('hreflang="'+lang+'" href="'+origin+prefix+'pricing/"'),path+' '+lang);
  }
  const body=html.split('<main')[1].split('</main>')[0];
  assert.deepEqual([...body.matchAll(/data-plan="(\d+)"/g)].map(m=>m[1]),['7','30','90']);
  for(const [days,price] of [[7,39],[30,99],[90,199]]){
    const plan=body.split('data-plan="'+days+'"')[1].split('</li>')[0].replace(/<[^>]+>/g,'');
    assert.ok(plan.includes('¥'+price) && plan.includes((price/days).toFixed(2)),path+' '+days+' days');
    if(root==='/')assert.ok(pages.get('/installers/').includes('¥'+price),'download price '+price);
  }
  assert.ok(!/<form|<button|checkout|下单|下單|data-contact|data-store-plans/.test(body),path+' display only');
}
assert.ok(pages.get('/docs/purchase/').includes('/pricing/'));
const index=JSON.parse(read('docs/search.json'));
verifyLinuxGuide(catalog,pages.get('/installers/'),pages.get('/docs/installation/'),
  index.find(item=>item.url==='/docs/installation/').text);
assert.equal(index.length,[...pages.keys()].filter(k=>k.startsWith('/docs/')).length);
for(const item of index) assert.ok(pages.has(item.url) && item.text.length>0);
assert.ok(read('llms-full.txt').includes('CCBox · '+version));
console.log('SEO verified',pages.size,'pages,',found.size,'reachable,',index.length,'guides. Manual catalog',version);
