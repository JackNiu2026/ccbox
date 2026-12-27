import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync as read} from 'node:fs';
import {join} from 'node:path';
import {guard,history,proposals} from './cloud-audit.mjs';
import {checkHome} from './check-home.mjs';
import {routes,inspect} from './public-audit.mjs';

const old='---\ntitle: 安装\n---\n以 Linux 版 1.2.7 为例，安装其他版本时请换成实际下载的文件名。\n\n\x60\x60\x60bash\nsudo apt install ./CCBox-1.2.7-linux-amd64.deb\n\x60\x60\x60\n';
const route='/docs/installation/', install='docs/guide/installation.md';
const editions={version:'1.3.1',packages:{Linux:{lite:{path:'lite/CCBox-1.3.1-linux-amd64.deb'}}}};
const issue={path:route,code:'version'};
const site={issues:[issue],pages:{[route]:{fingerprint:'a'}},redirects:{},complete:true,versions:['1.3.1'],
  downloads:{'/downloads/1.3.1/lite/CCBox-1.3.1-linux-amd64.deb':200}};

test('Installation example requires matching package and online evidence',()=>{
  const source=f=>f===install?old:null;
  const edits=proposals(site,editions,source);
  assert.equal(edits.length,1);
  guard(edits,[install]);
  assert.ok(edits[0].after.includes('apt install ./CCBox-1.3.1-linux-amd64.deb'));
  for(const override of [{issues:[]},{downloads:{}},{versions:['2.0.0']},{issues:[issue,{code:'download'}]}])
    assert.deepEqual(proposals({...site,...override},editions,source),[]);
  assert.deepEqual(proposals(site,editions,f=>f===install?edits[0].after:null),[]);
});
test('Reject index, shared components, arbitrary pages, extra files and metadata changes',()=>{
  const edit={file:install,before:old,after:old+'article'};
  for(const file of ['www/src/pages/index.astro','www/src/components/CCBoxHome.astro','docs/guide/index.md','www/public/logo.png'])
    assert.throws(()=>guard([{...edit,file}],[file]));
  assert.throws(()=>guard([edit],[install,'LICENSE']));
  assert.throws(()=>guard([{...edit,after:old.replace('安装','下载')}],[install]));
  assert.throws(()=>guard(Array(4).fill(edit),Array(4).fill(install)));
});
test('All homepages reject a single changed byte',()=>{
  for(const lang of ['','en','zh-TW'])
    assert.throws(()=>checkHome('a','b',file=>Buffer.from(file===join('b',lang,'index.html')?'A':'a')));
});
test('Recovery requires fresh coverage. Only published changes trigger reviews',()=>{
  let archive=[];
  const add=(day,opts)=>{
    archive=history(archive,{day,site:{...site,...opts}});
    return archive.at(-1);
  };
  assert.equal(add('2026-12-01',{}).events[0].state,'新增');
  assert.equal(add('2026-12-02',{complete:false,pages:{},issues:[]}).events[0].state,'待复核');
  assert.equal(add('2026-12-03',{issues:[]}).events[0].state,'恢复');
  const updated={pages:{[route]:{fingerprint:'b'}},issues:[]};
  add('2026-12-04',updated);
  assert.deepEqual(add('2026-12-11',updated).review,[{url:route,days:7}]);
  assert.deepEqual(add('2026-12-11',updated).review,[{url:route,days:7}]);
  assert.equal(archive.length,5);
  assert.deepEqual(add('2026-12-19',updated).review,[{url:route,days:14}]);
  assert.deepEqual(add('2027-01-01',updated).review,[{url:route,days:28}]);
});
test('No external download checks or arbitrary sitemap URLs',()=>{
  assert.deepEqual(routes('<loc>https://ccbox.org/</loc><loc>https://other.com/</loc>'),['/']);
  assert.deepEqual(inspect(route,'<a href="https://other.com/downloads/x.exe">x</a>',new Set()).packages,[]);
});
test('Runner cannot deploy, write the repository or use OAuth secrets in the audit job',()=>{
  const workflow=read('.github/workflows/seo-reports.yml','utf8');
  const job=workflow.split('\n  audit:')[1];
  assert.ok(job);
  assert.doesNotMatch(job,/secrets\.|environment:|git push|baidu-push\.mjs|deploy|: write/);
  assert.match(job,/persist-credentials: false/);
  assert.doesNotMatch(workflow,/contents: write|pull.request/);
});

test('Use only high-volume page-level signals and never expose queries',async()=>{
  const {priorities}=await import('./cloud-report.mjs');
  const prev={startDate:'2026-10-28',ga4:{organicSessions:200}};
  const now={startDate:'2026-11-25',ga4:{organicSessions:201},gsc:{impressions:300}};
  const path='/features/shared-folders/';
  const signals=await priorities(async(url,b)=>{
    if(b.dimensions[0]==='page')return {rows:['/','/learn/low/','/learn/performance/','/learn/private/?email=private'].map((p,i)=>({keys:['https://ccbox.org'+p],impressions:i===1?50:120,clicks:1,position:8}))};
    const value=b.dimensionFilter.andGroup?(b.dateRanges[0].startDate===now.startDate?'3':'9'):'100';
    return {rowCount:1,rows:[{dimensionValues:[{value:path}],metricValues:[{value}]}]};
  },now,prev);
  assert.deepEqual(signals.map(x=>x.page),['/learn/performance/',path]);
  const src={'www/src/library/features/shared-folders.md':'---\nrelated: [learn/folder-permissions]\n---\n在共享目录中编辑。\n',
    'www/src/library/learn/folder-permissions.md':'正文'};
  const source=f=>src[f];
  const pages={[path]:{fingerprint:'1'},'/learn/folder-permissions/':{fingerprint:'2'}};
  const edits=proposals({...site,pages},editions,source,signals);
  assert.equal(edits.length,1);
  assert.ok(edits[0].after.includes('[共享目录](/learn/folder-permissions/)'));
  guard(edits,[edits[0].file]);
  assert.equal(proposals({...site,pages},editions,source,[]).length,0);
});
test('Private history round-trips in timestamped logs and rejects corrupted archives',async()=>{
  const {pack,unpack}=await import('./cloud-history.mjs');
  const d=[{day:'2026-12-26',events:[],site}];
  const log=pack(d).map(s=>'2026-12-26T01:00:00Z '+s).join('\r\n');
  assert.deepEqual(unpack(log),d);
  assert.throws(()=>unpack(log.slice(0,-7)));
  assert.equal(unpack('no earlier baseline'),null);
});
test('Recovery cache excludes all analytics, OAuth data, and non-public fields',async()=>{
  const {publicArchive,unpack}=await import('./cloud-history.mjs');
  const entry={day:'2026-12-26',site,events:[],stats:{ga4:'private'},credentials:'private'};
  assert.deepEqual(unpack(publicArchive([entry])),[{day:entry.day,site,events:[]}]);
});
