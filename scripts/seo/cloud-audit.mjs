import assert from 'node:assert/strict';
import fs from 'node:fs';
import {resolve} from 'node:path';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {pathToFileURL} from 'node:url';
import {pack,savePublic} from './cloud-history.mjs';
import {audit} from './public-audit.mjs';
import {checkHome} from './check-home.mjs';

const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
const back=(date,n)=>new Date(Date.parse(date+'T00:00:00Z')-n*86400000).toISOString().slice(0,10);
const dir='_output/cloud-seo';
const read=p=>fs.readFileSync(p,'utf8');
const json=p=>JSON.parse(read(p));
const write=(p,data)=>fs.writeFileSync(p,JSON.stringify(data,null,2)+'\n');
const git=(...args)=>execFileSync('git',args,{encoding:'utf8'}).trimEnd();
const editionFile='www/src/data/editions.json';
const install='docs/guide/installation.md';
const rules=[
  ['first-project','folder-permissions', '核对共享目录权限'],
  ['connection-failure','claude-proxy','单独验证出口'],
  ['upgrade','lite-or-full','轻量版和完整版怎么选'],
];
const fileFor=slug=>'www/src/library/learn/'+slug+'.md';
const routeFor=slug=>'/learn/'+slug+'/';
const library=/^www\/src\/library\/(learn|features|compare)\/(?!index\.md$)[a-z0-9-]+\.md$/;
const articleFile=route=>'www/src/library'+route.slice(0,-1)+'.md';

// Only exact, curated replacements in article bodies. Never render text from
// remote pages, report data or repository issues as Markdown or commands.
export function proposals(site,editions,source,priority=[]) {
  const candidates=[];
  const add=(file,before,after,reason,expect,route)=>{
    if(before!==after) candidates.push({file,before,after,reason,expect,route});
  };
  const ver=editions.version, name='CCBox-'+ver+'-linux-amd64.deb';
  const path='lite/'+name;
  const existing=source(install);
  if(existing && /^\d+\.\d+\.\d+$/.test(ver) && editions.packages.Linux?.lite?.path===path &&
    site.versions.length===1 && site.versions[0]===ver && site.downloads['/downloads/'+ver+'/'+path]===200 &&
    !site.issues.some(i=>i.code==='catalog'||i.code==='download') &&
    site.issues.some(i=>i.path==='/docs/installation/'&&i.code==='version')) {
    const example=/以 Linux (?:轻量)?版 (\d+\.\d+\.\d+) 为例，安装其他版本时请换成实际下载的文件名。(\r?\n\r?\n\x60\x60\x60bash\r?\nsudo apt install \.\/)CCBox-\1-linux-amd64\.deb/;
    const next=existing.replace(example,(_,old,middle)=>'以 Linux 轻量版 '+ver+' 为例，安装其他版本时请换成实际下载的文件名。'+middle+name);
    add(install,existing,next,'安装示例落后于已核对的 Linux 轻量包 '+ver,name,'/docs/installation/');
  }
  // Link relevant phrases only on pages with a measured drop in download sessions.
  for (const signal of priority){
    const route=signal.page;
    if(candidates.length>=3)break;
    if(!(signal.before-signal.after>=3) || !site.pages[route]?.fingerprint)continue;
    const file=articleFile(route);
    if(!library.test(file)||candidates.some(c=>c.file===file))continue;
    const text=source(file);
    if(!text)continue;
    const related=text.match(/^related: \[([a-z0-9/, -]+)\]/m)?.[1]?.split(',').map(s=>s.trim())||[];
    for(const [phrase,key] of [['轻量版和完整版','learn/lite-or-full'],['设置时区','learn/timezone-language'],['共享目录','learn/folder-permissions'],['导入订阅','learn/claude-proxy'],['环境检测','features/environment-check'],['升级客户端','learn/upgrade']]){
      const href='/'+key+'/';
      if(!related.includes(key)||href===route||!site.pages[href]?.fingerprint||!source(articleFile(href))||text.includes(']('+href+')'))continue;
      const lines=text.split('\n');
      let fences=false;
      for(let n=lines.findIndex((l,i)=>i>0&&l.trim()==='---')+1;n<lines.length;n++){
        if(/^\s*(\x60{3}|~~~)/.test(lines[n]))fences=!fences;
        if(fences||!lines[n].includes(phrase)||/^\s*([#>|*-]|\d+\.)|[\x60\[\]<>]/.test(lines[n]))continue;
        lines[n]=lines[n].replace(phrase,'['+phrase+']('+href+')');
        add(file,text,lines.join('\n'),'自然搜索下载点击会话率 '+signal.before+'% → '+signal.after+'%，补充相关操作入口',href,route);
        break;
      }
      if(candidates.some(c=>c.file===file))break;
    }
  }
  for(const [slug,target,label] of rules){
    if(candidates.length===3) break;
    const file=fileFor(slug), text=source(file), href=routeFor(target);
    if(candidates.some(c=>c.file===file)||!text || !source(fileFor(target)) || !site.pages[routeFor(slug)]?.fingerprint ||
      !site.pages[href]?.fingerprint || text.includes(']('+href+')')) continue;
    const link='['+label+']('+href+')';
    let next=text;
    if(slug==='first-project') next=text.replace('先排除打开副本或共享为只读的情况。','先确认打开的是同一份文件，再'+link+'。');
    if(slug==='connection-failure') next=text.replace('单独验证出口。',link+'。');
    if(slug==='upgrade') next=text.replace(/(## 选择对应平台的安装包\r?\n\r?\n)(Windows 使用安装器)/,
      (_,heading,body)=>heading+'不确定要下载哪个版本？先看'+link+'。\n\n'+body);
    add(file,text,next,'在排查或选择步骤补充直达相关操作说明的正文链接',href,routeFor(slug));
  }
  return candidates;
}

export function guard(edits,paths) {
  assert.ok(edits.length<=3);
  assert.deepEqual([...paths].sort(),edits.map(e=>e.file).sort());
  for(const {file,before,after} of edits){
    assert.ok((file===install || library.test(file)),'Non-editorial file blocked');
    const front=s=>s.match(/^---\r?\n[\s\S]*?\r?\n---\r?\n/)?.[0];
    assert.ok(front(before) && front(before)===front(after),'Frontmatter change blocked');
  }
}

export function history(prev,item) {
  const days=[...prev.filter(p=>p.day<item.day && p.day>=back(item.day,35)),item];
  const last=days.at(-2);
  const key=i=>i.path+'#'+i.code;
  const open=new Map((last?.open||[]).map(i=>[key(i),i]));
  const current=new Set(item.site.issues.map(key));
  const events=[];
  for(const i of item.site.issues){
    events.push({...i,state:open.has(key(i))?'持续':'新增'});
    open.set(key(i),i);
  }
  for(const [id,i] of open){
    if(current.has(id)) continue;
    const fixed=item.site.complete && (item.site.pages[i.path]?.fingerprint || item.site.downloads[i.path]===200 ||
      item.site.redirects[i.path] || ['/robots.txt','/sitemap.xml'].includes(i.path));
    events.push({...i,state:fixed?'恢复':'待复核'});
    if(fixed)open.delete(id);
  }
  item.open=[...open.values()];
  item.events=events;
  item.tracking={};
  item.review=[];
  for(const [url,info] of Object.entries(item.site.pages)){
    if(!/^\/(?:learn|features|compare|docs)\/[\w-]+\/$/.test(url) || !info.fingerprint)continue;
    const t=last?.tracking?.[url];
    const entry=t?.fingerprint===info.fingerprint?{...t,done:[...t.done]}:
      {fingerprint:info.fingerprint,since:t||last?.site.complete?item.day:null,done:[]};
    for(const n of [7,14,28])if(entry.since && entry.since<=back(item.day,n) && !entry.done.includes(n)){
      item.review.push({url,days:n});entry.done.push(n);
    }
    item.tracking[url]=entry;
  }
  for(const [url,t] of Object.entries(last?.tracking||{}))if(!item.tracking[url]&&!item.site.complete)item.tracking[url]=t;
  return days;
}

function summary(line){
  console.log(line);
  if(process.env.GITHUB_STEP_SUMMARY) fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY,line+'\n\n');
}
const trackedChanges=()=>git('diff','HEAD','--name-only').split('\n').filter(Boolean);
function snapshot(){
  const state={};
  for(const file of fs.readdirSync('www/dist',{recursive:true}).sort()){
    if(!file.endsWith('.html') && !file.startsWith('_astro/') && !file.startsWith('_astro\\'))continue;
    const path='www/dist/'+file;
    if(fs.statSync(path).isFile())state[file]=createHash('sha256').update(fs.readFileSync(path)).digest('hex');
  }
  return state;
}
async function collect(){
  const previous=dir+'/previous/history.json';
  const prev=fs.existsSync(previous)?json(previous):[];
  const site=await audit(read('www/dist/sitemap.xml'));
  const stats=process.env.SEO_SUMMARY?JSON.parse(process.env.SEO_SUMMARY):null;
  const item={day,site,stats,sha:process.env.GITHUB_SHA||git('rev-parse','HEAD')};
  const days=history(prev,item);
  const week=days.filter(p=>p.day>=back(day,6));
  const out={day,days:week.length,complete:site.complete,pages:site.listed,
    packages:Object.values(site.downloads).filter(code=>code===200).length,
    api:stats?.day===day && stats.errors.length===0,alerts:item.events.slice(0,12),review:item.review.slice(0,10),
    newThisWeek:week.flatMap(p=>p.events).filter(i=>i.state==='新增').length,
    fixedThisWeek:week.flatMap(p=>p.events).filter(i=>i.state==='恢复').length};
  fs.mkdirSync(dir+'/daily',{recursive:true});
  write(dir+'/daily/history.json',days);
  savePublic(days);
  for(const line of pack(days))console.log(line);
  summary('CCBOX_SEO_AUDIT '+JSON.stringify(out));
  if(!out.complete)console.log('::warning::Some production requests were inconclusive. Do not assume an outage.');
}

function plan(){
  assert.equal(process.env.GITHUB_ACTIONS,'true','Only in disposable Actions checkout');
  assert.equal(process.env.GITHUB_REF,'refs/heads/main');
  assert.equal(process.env.GITHUB_REPOSITORY,'JackNiu2026/ccbox');
  assert.deepEqual(trackedChanges(),[]);
  const {site,sha,stats}=json(dir+'/daily/history.json').at(-1);
  assert.equal(sha,git('rev-parse','HEAD'));
  const readArticle=f=>fs.existsSync(f)&&fs.lstatSync(f).isFile()&&fs.realpathSync(f)===resolve(f)?read(f):null;
  const edits=proposals(site,json(editionFile),readArticle,stats?.priority||[]);
  guard(edits,edits.map(e=>e.file));
  write(dir+'/baseline.json',snapshot());
  fs.cpSync('www/dist',dir+'/before',{recursive:true});
  write(dir+'/plan.json',edits);
  for(const e of edits)fs.writeFileSync(e.file,e.after);
  guard(edits,trackedChanges());
  git('diff','--check','HEAD');
}

function accept(){
  const edits=json(dir+'/plan.json');
  guard(edits,trackedChanges());
  checkHome(dir+'/before','www/dist');
  const prev=json(dir+'/baseline.json'), next=snapshot();
  assert.deepEqual(Object.keys(prev),Object.keys(next),'Route or shared asset set changed');
  for(const file in prev)if(file.startsWith('_astro/'))assert.equal(next[file],prev[file],file);
  for(const e of edits){
    assert.equal(read(e.file),e.after);
    const file=e.route.slice(1)+'index.html';
    assert.notEqual(next[file],prev[file],file);
    assert.ok(read('www/dist/'+file).includes(e.expect),'Missing candidate text or link');
  }
  const patch=execFileSync('git',['diff','--no-ext-diff','--binary','HEAD'],{encoding:'utf8'});
  const result={day,base:git('rev-parse','HEAD'),home:'3/3 identical',pages:Object.keys(next).filter(f=>f.endsWith('index.html')).length,
    files:edits.map(({file,reason,expect})=>({file,reason,expect})),patch:!!patch};
  const target=dir+'/weekly';
  fs.mkdirSync(target,{recursive:true});
  const notes=['# CCBox 周六 SEO 验收 · '+day,'','基准提交 '+result.base,
    '','三语首页与共享构建资源一致。品牌、类型、SEO、站点和浏览器检查通过。仅供审核，未提交或部署。','',
    ...result.files.map(e=>'- '+e.file+'　'+e.reason+'　'+e.expect)];
  if(patch){
    const f=target+'/candidate.patch';
    fs.writeFileSync(f,patch);
    git('apply','--reverse','--check',f);
  }else notes.push('本周未发现满足条件的安全修改。');
  fs.writeFileSync(target+'/review.md',notes.join('\n')+'\n');
  if(process.env.GITHUB_STEP_SUMMARY) {
    const blocks=notes.join('\n')+(patch?'\n\n~~~~diff\n'+patch+'~~~~\n':'');
    fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY,blocks+'\n\n');
  }
  if(patch){
    result.patchSha256=createHash('sha256').update(patch).digest('hex');
    for(const chunk of Buffer.from(patch).toString('base64').match(/.{1,3072}/g))console.log('CCBOX_PATCH_PART '+chunk);
  }
  summary('CCBOX_SEO_WEEKLY '+JSON.stringify(result));
}
if(process.argv[1] && pathToFileURL(process.argv[1]).href===import.meta.url){
  const task={collect,plan,accept}[process.argv[2]];
  assert.ok(task);
  await task();
}
