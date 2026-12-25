// Compare the published site, not CI output. Do not send preview, private or off-site URLs.
import {createHash} from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

const origin='https://ccbox.org';
export function sitemapURLs(xml){
  const urls=[...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map(m=>m[1]);
  if(!urls.length || urls.length>1000 || urls.length!==new Set(urls).size) throw Error('Invalid or duplicate sitemap entries');
  for(const href of urls){
    const u=new URL(href);
    if(u.origin!==origin || href!==origin+u.pathname ||
       !/^\/(?:[a-zA-Z0-9-]+\/)*$/.test(u.pathname) || u.pathname.startsWith('/downloads/'))
      throw Error('Unexpected public URL in sitemap');
  }
  return urls;
}
export function fingerprint(url,html){
  if(!html.includes('rel="canonical" href="'+url+'"') || /<meta[^>]*noindex/i.test(html))
    throw Error('Non-canonical or excluded page: '+url);
  const main=html.match(/<main\b[^>]*>([\s\S]*?)<\/main>/i)?.[1];
  if(!main)throw Error('Missing main content: '+url);
  const title=html.match(/<title>([^<]+)<\/title>/)?.[1];
  const description=html.match(/<meta name="description" content="([^"]+)"/)?.[1];
  if(!title || !description)throw Error('Missing title or description: '+url);
  const body=main.replace(/<(script|style|svg|nav)\b[^>]*>[\s\S]*?<\/\1>/gi,' ')
    .replace(/<[^>]*>/g,' ').replace(/\s+/g,' ').trim();
  return createHash('sha256').update([title,description,body].join('\n')).digest('hex');
}

export async function changes(get,state){
  const all=sitemapURLs(await get(origin+'/sitemap.xml'));
  const current={};
  for(const url of all)current[url]=fingerprint(url,await get(url));
  return {current,urls:all.filter(url=>current[url]!==state[url])};
}

export async function push(urls,token,request=fetch){
  if(!urls.length)return;
  if(!token)throw Error('Missing BAIDU_PUSH_TOKEN');
  const endpoint=new URL('https://data.zz.baidu.com/urls');
  endpoint.searchParams.set('site',origin);
  endpoint.searchParams.set('token',token);
  // Never follow redirects with a credential, use plain HTTP or log the request URL.
  let result;
  try{
    const response=await request(endpoint,{
      method:'POST',redirect:'error',signal:AbortSignal.timeout(20000),
      headers:{'Content-Type':'text/plain'},body:urls.join('\n'),
    });
    if(response.ok)result=await response.json();
  }catch{
    throw Error('Baidu HTTPS request failed. Keep the URL list for submission in Search Resource Platform.');
  }
  if(result?.success!==urls.length || result.not_valid?.length || result.not_same_site?.length)
    throw Error('Baidu did not confirm the entire batch. No success state written.');
}
async function get(url){
  const response=await fetch(url,{redirect:'error',signal:AbortSignal.timeout(15000)});
  if(response.status!==200)throw Error('HTTP '+response.status+' for '+url);
  return response.text();
}
if(import.meta.main){
  const dir=path.resolve(import.meta.dirname,'../../_output/seo-push');
  const file=path.join(dir,'sent.json');
  const state=fs.existsSync(file)?JSON.parse(fs.readFileSync(file,'utf8')):{};
  const dry=!process.argv.includes('--send');
  const {current,urls}=await changes(get,state);
  fs.mkdirSync(dir,{recursive:true});
  fs.writeFileSync(path.join(dir,'pending.txt'),urls.join('\n'));
  console.log(urls.length,'changed pages. Mode:',dry?'check only':'submit');
  if(!dry && urls.length){
    await push(urls,process.env.BAIDU_PUSH_TOKEN);
    fs.writeFileSync(file,JSON.stringify(current,null,2));
    fs.writeFileSync(path.join(dir,'pending.txt'),'');
    console.log('Submission accepted. This is not a guarantee of indexing.');
  }
}
