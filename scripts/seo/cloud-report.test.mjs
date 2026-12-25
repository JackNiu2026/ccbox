import {test} from 'node:test';
import assert from 'node:assert/strict';
import {report} from './cloud-report.mjs';

const env={SEO_GOOGLE_CLIENT_ID:'dummy-client',SEO_GOOGLE_CLIENT_SECRET:'dummy-secret',SEO_GOOGLE_REFRESH_TOKEN:'dummy-refresh'};
const scope='https://www.googleapis.com/auth/webmasters.readonly https://www.googleapis.com/auth/analytics.readonly';
const day='2026-12-26';
const login=()=>Response.json({access_token:'dummy-token',scope});
test('Only fixed destinations, two read-only scopes and aggregate metrics',async()=>{
  const calls=[];
  const result=await report(day,env,async(url,opt)=>{
    assert.equal(opt.redirect,'error');
    if (url==='https://oauth2.googleapis.com/token') return login();
    assert.equal(opt.headers.Authorization,'Bearer dummy-token');
    const data=JSON.parse(opt.body);
    calls.push(data);
    assert.equal(data.dimensions,undefined);
    if (url==='https://www.googleapis.com/webmasters/v3/sites/sc-domain%3Accbox.org/searchAnalytics/query')
      return Response.json({rows:[{clicks:1,impressions:5,position:4,keys:['private-text']}]});
    assert.equal(url,'https://analyticsdata.googleapis.com/v1beta/properties/571580154:runReport');
    const n=data.dimensionFilter?.andGroup ? 1 : 10;
    return Response.json({rows:[{metricValues:data.metrics.map(()=>({value:String(n)}))}]});
  });
  assert.deepEqual(result.errors,[]);
  assert.equal(result.recent.endDate,'2026-12-25');
  assert.equal(result.current.endDate,'2026-12-23');
  assert.equal(result.previous.endDate,'2026-11-25');
  assert.equal(result.current.ga4.organicDownloadRatePct,10);
  assert.equal(result.current.gsc.ctrPct,20);
  assert.deepEqual(calls.filter(c=>c.dataState).map(c=>c.dataState),['all','final','final']);
  assert.ok(calls.filter(c=>c.dimensionFilter?.andGroup).every(c=>JSON.stringify(c).includes('download_click') && JSON.stringify(c).includes('Organic Search')));
  assert.doesNotMatch(JSON.stringify(result),/dummy|private-text|@/);
});
test('No data is distinct from numeric zero and access denied',async()=>{
  const r=await report(day,env,async(url,o)=>{
    if (url.startsWith('https://oauth2.')) return login();
    if (url.startsWith('https://analyticsdata.')) return Response.json({});
    if (o.body.includes('"all"')) return Response.json({rows:[{clicks:0,impressions:1,position:2}]});
    return new Response('private error',{status:403});
  });
  assert.equal(r.recent.ga4,null);
  assert.equal(r.recent.gsc.clicks,0);
  assert.deepEqual(r.errors,[['current','gsc','HTTP 403'],['previous','gsc','HTTP 403']]);
  assert.doesNotMatch(JSON.stringify(r),/private error/);
});
test('Reject missing credentials or broader scopes before reading reports',async()=>{
  await assert.rejects(report(day,{},()=>assert.fail()),/credentials missing/);
  await assert.rejects(report(day,env,async()=>Response.json({scope:scope+' profile',access_token:'dummy'})),/scope mismatch/);
});
