import test from 'node:test';
import assert from 'node:assert/strict';
import {changes,sitemapURLs,push} from './baidu-push.mjs';

const url='https://ccbox.org/';
const xml='<urlset><url><loc>'+url+'</loc></url></urlset>';
const site=(text,hash='1')=>async href=>href.endsWith('.xml')?xml:
  '<title>CCBox</title><meta name="description" content="Software"><link rel="canonical" href="'+url+'"><main><h1 data-id="'+hash+'">'+text+'</h1></main>';

test('only submit new or revised pages, ignoring markup changes',async()=>{
  const first=await changes(site('A'),{});
  assert.deepEqual(first.urls,[url]);
  assert.deepEqual((await changes(site('A','2'),first.current)).urls,[]);
  assert.deepEqual((await changes(site('B'),first.current)).urls,[url]);
});
test('invalid, external, noncanonical and excluded pages stop the entire batch',async()=>{
  for(const entry of ['https://elsewhere.test/',url+'downloads/',url+'?email=a',url+'..//',url+'#x'])
    assert.throws(()=>sitemapURLs(xml.replace(url,entry)));
  await assert.rejects(changes(async href=>href.endsWith('.xml')?xml:'<main>wrong page</main>',{}));
  await assert.rejects(changes(async href=>(await site('x')(href))+'<meta name="robots" content="noindex">',{}));
});
test('require HTTPS and full confirmation, do not leak tokens or follow redirects',async()=>{
  await push([url],'test-only',async (endpoint,options)=>{
    assert.equal(endpoint.origin,'https://data.zz.baidu.com');
    assert.equal(options.redirect,'error');
    assert.equal(options.body,url);
    return Response.json({success:1});
  });
  await assert.rejects(push([url],'test-only',async()=>Response.json({success:0})),/entire batch/);
  await assert.rejects(push([url],'test-only',async u=>{throw Error(u.href)}),err=>!err.message.includes('test-only'));
  await push([],undefined);
});
