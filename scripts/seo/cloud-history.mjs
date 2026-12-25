import {deflateRawSync,inflateRawSync} from 'node:zlib';
import {execFileSync} from 'node:child_process';
import {existsSync,readFileSync,mkdirSync,writeFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';

const digest=b=>createHash('sha256').update(b).digest('hex');
// GitHub Actions logs belong to the private run. No separate artifact quota,
// write token, executable cache or checkout of earlier runs is required.
export function pack(entries) {
  const zipped=deflateRawSync(Buffer.from(JSON.stringify(entries)));
  const parts=zipped.toString('base64').match(/.{1,3072}/g);
  assert.ok(parts.length<=200);
  return ['CCBOX_HISTORY_V1 '+parts.length+' '+digest(zipped),
    ...parts.map((part,i)=>'CCBOX_HISTORY_PART '+i+' '+part)];
}
export function unpack(log){
  const header=log.match(/CCBOX_HISTORY_V1 (\d+) ([a-f0-9]{64})\s*$/m);
  if(!header)return null;
  const parts=[...log.matchAll(/CCBOX_HISTORY_PART (\d+) ([A-Za-z0-9+/=]+)\s*$/gm)];
  assert.ok(parts.length===Number(header[1]) && parts.every((m,i)=>Number(m[1])===i));
  const bytes=Buffer.from(parts.map(m=>m[2]).join(''),'base64');
  assert.equal(digest(bytes),header[2]);
  const days=JSON.parse(inflateRawSync(bytes,{maxOutputLength:6*1024*1024}));
  assert.ok(Array.isArray(days)&&days.length>0&&days.length<=36);
  assert.ok(days.every(d=>/^\d{4}-\d{2}-\d{2}$/.test(d.day)&&Array.isArray(d.events)&&d.site?.pages));
  return days;
}
const cachePath='_output/cloud-seo/public/site.txt';
export function publicArchive(days){
  return pack(days.map(({day,site,events,review,tracking,open})=>({day,site,events,review,tracking,open}))).join('\n');
}
export function savePublic(days) {
  mkdirSync('_output/cloud-seo/public',{recursive:true});
  writeFileSync(cachePath,publicArchive(days));
}
function persist(days,source){
  mkdirSync('_output/cloud-seo/previous',{recursive:true});
  writeFileSync('_output/cloud-seo/previous/history.json',JSON.stringify(days));
  console.log('CCBOX_HISTORY_RESTORED '+days.length+' days from '+source);
}
async function priorLog(id){
  assert.ok(Number.isSafeInteger(id));
  const res=await fetch('https://api.github.com/repos/JackNiu2026/ccbox/actions/jobs/'+id+'/logs',{
    redirect:'manual',signal:AbortSignal.timeout(15000),
    headers:{Authorization:'Bearer '+process.env.GH_TOKEN,'User-Agent':'CCBox-SEO-audit'}
  });
  if(res.status===200)return res.text();
  assert.equal(res.status,302);
  const url=new URL(res.headers.get('location'));
  assert.ok(url.protocol==='https:' && !url.username && !url.password);
  const log=await fetch(url,{redirect:'error',signal:AbortSignal.timeout(15000)});
  assert.equal(log.status,200);
  return log.text();
}
async function restore(){
  if(existsSync(cachePath)){
    try{
      const days=unpack(readFileSync(cachePath,'utf8'));
      if(days)return persist(days,'public-cache');
    }catch{console.log('::warning::Public cache rejected, checking prior run.');}
  }
  const api=path=>execFileSync('gh',['api','repos/JackNiu2026/ccbox/actions/'+path],
    {encoding:'utf8',timeout:20000,maxBuffer:8*1024*1024,stdio:['ignore','pipe','pipe']});
  const runs=JSON.parse(api('workflows/seo-reports.yml/runs?branch=main&per_page=20')).workflow_runs;
  for(const run of runs.filter(r=>r.status==='completed' && String(r.id)!==process.env.GITHUB_RUN_ID &&
      r.head_repository?.full_name==='JackNiu2026/ccbox' && ['workflow_dispatch','schedule'].includes(r.event)).slice(0,5)){
    const job=JSON.parse(api('runs/'+run.id+'/jobs')).jobs.find(j=>j.name==='audit'&&j.steps.some(
      s=>s.name==='Archive daily observation and weekly changes'&&s.conclusion==='success'));
    if(!job)continue;
    try{
      const days=unpack(await priorLog(job.id));
      if(!days)continue;
      return persist(days,run.id);
    }catch(err){console.log('::warning::Previous audit unavailable '+run.id+' '+err.name+(Number.isInteger(err.actual)?' status '+err.actual:''));}
  }
  console.log('CCBOX_HISTORY_BASELINE No verified earlier history available.');
}
if(process.argv[1]&&pathToFileURL(process.argv[1]).href===import.meta.url){
  try{await restore();}catch{console.log('::warning::Prior reports were unavailable. Today starts a new baseline.');}
}
