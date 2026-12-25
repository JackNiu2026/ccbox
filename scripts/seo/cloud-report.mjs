// No query text, user IDs, URLs or OAuth responses in the report or diagnostics.
import { appendFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const gscUrl = 'https://www.googleapis.com/webmasters/v3/sites/sc-domain%3Accbox.org/searchAnalytics/query';
const gaUrl = 'https://analyticsdata.googleapis.com/v1beta/properties/571580154:runReport';
const scopes = ['analytics.readonly','webmasters.readonly'].map(s => 'https://www.googleapis.com/auth/'+s);
const shift = (day, delta) => new Date(Date.parse(day+'T00:00:00Z') + delta*86400000).toISOString().slice(0,10);
const rate = (n,d) => d > 0 && n != null ? Math.round(n/d*10000)/100 : null;
const filter = (fieldName, value) => ({filter:{fieldName,stringFilter:{matchType:'EXACT',value}}});
const organic = filter('sessionDefaultChannelGroup','Organic Search');
const download = filter('eventName','download_click');

function count(n) {
  if (!/^\d+$/.test(String(n)) || !Number.isSafeInteger(Number(n))) throw Error();
  return Number(n);
}
async function post(fetcher,url,body,token) {
  const headers = token ? {Authorization:'Bearer '+token,'Content-Type':'application/json'} : {};
  const res = await fetcher(url,{method:'POST',redirect:'error',headers,
    signal:AbortSignal.timeout(18000),body:token?JSON.stringify(body):body});
  if (!res.ok) throw Error('HTTP '+res.status);
  return res.json();
}
async function refresh(env,fetcher) {
  const {SEO_GOOGLE_CLIENT_ID:client_id,SEO_GOOGLE_CLIENT_SECRET:client_secret,
    SEO_GOOGLE_REFRESH_TOKEN:refresh_token}=env;
  if (!client_id || !client_secret || !refresh_token) throw Error('credentials missing');
  const r = await post(fetcher,'https://oauth2.googleapis.com/token',
    new URLSearchParams({client_id,client_secret,refresh_token,grant_type:'refresh_token'}));
  const granted=new Set(String(r.scope).split(/\s+/));
  if (!r.access_token || granted.size!==2 || scopes.some(s=>!granted.has(s))) throw Error('scope mismatch');
  return r.access_token;
}
async function search(read,period,provisional) {
  const r=await read(gscUrl,{...period,type:'web',dataState:provisional?'all':'final'});
  const row=r.rows?.[0];
  if (!row) return null;
  const clicks=count(row.clicks), impressions=count(row.impressions);
  if (!Number.isFinite(row.position)) throw Error();
  return {clicks,impressions,ctrPct:rate(clicks,impressions),position:Math.round(row.position*100)/100};
}
async function traffic(read,period) {
  async function query(names,dimensionFilter) {
    const r=await read(gaUrl,{dateRanges:[period],metrics:names.map(name=>({name})),dimensionFilter});
    if (r.metadata?.subjectToThresholding || r.metadata?.dataLossFromOtherRow ||
        r.metadata?.samplingMetadatas?.length || r.rowCount>1) throw Error();
    if (!r.rows?.length && !r.rowCount) return names.map(()=>null);
    return names.map((_,i)=>count(r.rows[0].metricValues[i].value));
  }
  const [sessions,pageViews]=await query(['sessions','screenPageViews']);
  if (sessions===null) return null;
  const [organicSessions]=await query(['sessions'],organic);
  const [downloads]=await query(['eventCount'],download);
  const [clicked]=organicSessions ? await query(['sessions'],{andGroup:{expressions:[organic,download]}}) : [null];
  if (clicked>organicSessions || organicSessions>sessions) throw Error();
  return {sessions,pageViews,organicSessions,downloadClicks:downloads,organicDownloadSessions:clicked,
    organicDownloadRatePct:rate(clicked,organicSessions)};
}

// Only aggregate signals for existing public articles with sufficient volume.
// Never export search terms, user identifiers or arbitrary landing paths.
export async function priorities(read,current,previous){
  const article=/^\/(?:learn|features|compare)\/[a-z0-9-]+\/$/;
  const metrics=async(dates,clicked)=>{
    const {startDate,endDate}=dates;
    const r=await read(gaUrl,{dateRanges:[{startDate,endDate}],dimensions:[{name:'landingPage'}],
      metrics:[{name:'sessions'}],dimensionFilter:clicked?{andGroup:{expressions:[organic,download]}}:organic});
    if(r.metadata?.subjectToThresholding || r.metadata?.dataLossFromOtherRow ||
      r.metadata?.samplingMetadatas?.length || (r.rowCount??0)!==(r.rows?.length??0))throw Error();
    return new Map((r.rows??[]).map(x=>[x.dimensionValues[0].value,count(x.metricValues[0].value)]));
  };
  const targets=new Map();
  if(current.gsc?.impressions>=100){
    const {startDate,endDate}=current;
    const r=await read(gscUrl,{startDate,endDate,type:'web',dataState:'final',dimensions:['page'],rowLimit:1000});
    for(const row of r.rows??[]){
      const key=row.keys[0].replace(/^https:\/\/ccbox\.org/,'');
      if(article.test(key)&&row.impressions>=100&&row.position>=4&&row.position<=15&&row.clicks/row.impressions<0.02)
        targets.set(key,{page:key,impressions:count(row.impressions),ctrPct:rate(count(row.clicks),row.impressions),position:Math.round(row.position*10)/10});
    }
  }
  if(current.ga4?.organicSessions>=100 && previous.ga4?.organicSessions>=100){
    const now=await metrics(current,false), prior=await metrics(previous,false);
    const clicked=await metrics(current,true), oldClicks=await metrics(previous,true);
    for(const [page,n] of now){
      if(!article.test(page)||n<100||!(prior.get(page)>=100)||!clicked.has(page)||!oldClicks.has(page))continue;
      const after=rate(clicked.get(page),n), before=rate(oldClicks.get(page),prior.get(page));
      if(before<=100 && before-after>=3)targets.set(page,{...targets.get(page),page,before,after});
    }
  }
  return [...targets.values()].slice(0,12);
}

export async function report(day,env=process.env,fetcher=fetch) {
  const token=await refresh(env,fetcher);
  const read=(url,data)=>post(fetcher,url,data,token);
  const summary={day,errors:[]};
  for (const [key,from,to] of [['recent',-30,-1],['current',-30,-3],['previous',-58,-31]]) {
    const dates={startDate:shift(day,from),endDate:shift(day,to)};
    summary[key]={...dates,provisional:key==='recent'};
    for (const [source,reader] of [['gsc',search],['ga4',traffic]]) {
      try {summary[key][source]=await reader(read,dates,key==='recent');}
      catch (err) {
        const reason=/^HTTP \d{3}$/.test(err.message)?err.message:'incomplete';
        summary.errors.push([key,source,reason]);
        summary[key][source]=null;
      }
    }
  }
  if(new Date(day+'T00:00:00Z').getUTCDay()===6){
    try { summary.priority=await priorities(read,summary.current,summary.previous); }
    catch { summary.errors.push(['weekly','pages','incomplete']); }
  }
  return summary;
}
if (process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) {
  try {
    const day=new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai'}).format(new Date());
    const data=await report(day);
    console.log('CCBOX_SEO_REPORT '+JSON.stringify(data));
    if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT,'summary='+JSON.stringify(data)+'\n');
    if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY,
      '# CCBox SEO · '+day+'\n\n近期 30 天数据可能变化。对照窗口各 28 天，排除最近三天。空值表示没有可用记录。下载点击不代表安装。\n\n'+
      '~~~json\n'+JSON.stringify(data,null,2)+'\n~~~\n');
    if (data.errors.length) process.exitCode=1;
  } catch (err) {
    const reason=/^(HTTP \d{3}|credentials missing|scope mismatch)$/.test(err.message)?err.message:'unavailable';
    console.error('CCBOX_SEO_FAILURE '+reason);
    process.exitCode=1;
  }
}
