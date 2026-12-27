import {createHash} from 'node:crypto';
import {parse} from '../../www/node_modules/ultrahtml/dist/index.js';
import {querySelectorAll as select} from '../../www/node_modules/ultrahtml/dist/selector.js';

const origin = 'https://ccbox.org';
const binary = /^\/downloads\/[\w./-]+\.(exe|deb|dmg|zip|AppImage)$/i;
const pagePath = /^\/(?:[\w-]+\/)*$/;
const core = ['/', '/installers/', '/docs/installation/'];
const unique = list => [...new Set(list)];
const hash = text => createHash('sha256').update(text).digest('hex');

export function routes(xml) {
  return unique(Array.from(xml.matchAll(/<loc>\s*https:\/\/ccbox\.org(\/[\w/-]*)\s*<\/loc>/g), m => m[1])
    .filter(p => pagePath.test(p)));
}

export function inspect(path, html, paths, header = '') {
  const doc = parse(html);
  const attrs = tag => select(doc, tag).map(n => n.attributes);
  const links = attrs('link'), meta = attrs('meta');
  const items = [], outbound = [], packages = [];
  const issue = (code, detail, priority = 'P2') => items.push({path, code, detail, priority});
  if (/\b(noindex|none)\b/i.test([header, ...meta.filter(m => /^(robots|googlebot|baiduspider)$/i.test(m.name)).map(m => m.content)].join(' ')))
    issue('noindex', '发现索引限制', 'P0');
  const canon = links.filter(a => a.rel === 'canonical');
  if (canon.length !== 1 || canon[0].href !== origin + path) issue('canonical', '规范地址缺失、重复或不一致', 'P1');
  const title = select(doc,'title')[0]?.children[0]?.value?.trim();
  const desc = meta.find(a => a.name === 'description')?.content;
  if (!title || !desc?.trim() || select(doc, 'h1').length !== 1) issue('metadata', '核查标题、摘要和 H1');
  const base = path.replace(/^\/(en|zh-TW)\//, '/');
  const alts = links.filter(a => a.rel === 'alternate' && a.hreflang);
  if (alts.length || paths.has('/en'+base) || paths.has('/zh-TW'+base)) {
    const expected = {'zh-CN': base, en: '/en'+base, 'zh-TW': '/zh-TW'+base, 'x-default': base};
    const missing = Object.entries(expected).filter(([lang, target]) => !paths.has(target) ||
      !alts.some(a => a.hreflang === lang && a.href === origin+target));
    if (missing.length) issue('hreflang', '语言映射待检查 '+missing.map(([k]) => k).join(', '));
  }
  try {
    const scripts = select(doc,'script').filter(n => n.attributes.type === 'application/ld+json');
    if (!scripts.length || scripts.some(n => !JSON.parse(n.children[0].value)['@graph']?.length)) throw Error();
  } catch { issue('schema', '结构化数据缺少 @graph 或 JSON 无法解析'); }
  if (!html.includes('G-Z6SQ6B72E2')) issue('tracking', '未发现预期 GA4 衡量 ID', 'P1');
  if (path === '/' && !meta.some(a => a.name === 'baidu-site-verification' && a.content))
    issue('baidu', '缺少百度验证标签');
  for (const {href} of attrs('a')) {
    if (!href || href.startsWith('#')) continue;
    let url;
    try { url = new URL(href, origin+path); } catch { issue('invalid-link', '链接格式异常'); continue; }
    if (url.origin !== origin || url.search) continue;
    if (binary.test(url.pathname)) packages.push(url.pathname);
    if (pagePath.test(url.pathname)) outbound.push(url.pathname);
  }
  const versions = unique(Array.from(html.matchAll(/CCBox-(\d+\.\d+\.\d+)[\w.-]*\.(exe|deb|dmg|zip)\b/gi), m => m[1]));
  const body = html.match(/<article\b[^>]*>([\s\S]*?)<\/article>/i)?.[1] ?? '';
  const fingerprint = hash([title, desc, body.replace(/<[^>]+>/g,' ').replace(/\s+/g,' ')].join('\n'));
  return {items, outbound:unique(outbound), packages:unique(packages), versions, fingerprint};
}

// No script execution, cookie jar, external targets or redirect following.
const aliases = ['https://www.ccbox.org/', 'http://ccbox.org/'];
async function probe(path, method = 'GET') {
  if (!aliases.includes(path) && !pagePath.test(path) && !binary.test(path) && !['/robots.txt','/sitemap.xml'].includes(path)) throw Error('非巡检路径');
  try {
    const res = await fetch(aliases.includes(path) ? path : origin+path, {method, redirect:'manual', signal:AbortSignal.timeout(15000),
      headers:{'User-Agent':'CCBox-SEO-Monitor/1.0'}});
    const type = res.headers.get('content-type') || '';
    const header = res.headers.get('x-robots-tag') || '';
    if (method === 'HEAD' || res.status !== 200 || !/text\/|xml/i.test(type)) {
      await res.body?.cancel();
      return {status:res.status, type, header, location:res.headers.get('location'), html:''};
    }
    return {status:res.status, type, header, html:await res.text()};
  } catch { return {status:0,html:''}; }
}

async function batch(paths, fn) {
  const todo = [...paths];
  await Promise.all(Array.from({length:3}, async () => {
    while (todo.length) await fn(todo.shift());
  }));
}

export async function audit(localXml, get = probe) {
  const issues = [], pages = {}, downloads = {}, records = new Map();
  function flag(path,code,detail,priority='P1') { issues.push({path,code,detail,priority}); }
  const [robot, map] = await Promise.all([get('/robots.txt'), get('/sitemap.xml')]);
  if (robot.status !== 200 || !robot.html.includes('https://ccbox.org/sitemap.xml'))
    flag('/robots.txt','robots','无法确认站点地图声明');
  if (/^Disallow:\s*\/\s*$/mi.test(robot.html)) flag('/robots.txt','block','存在整站禁止规则，需核查适用爬虫','P0');
  const redirects = {};
  for (const alias of aliases) {
    const res = await get(alias,'HEAD');
    redirects[alias] = res.status;
    if (![301,308].includes(res.status) || res.location !== origin+'/')
      flag(alias,'redirect','主域跳转待复核，HTTP '+(res.status || '未响应'));
  }
  const listed = routes(map.html);
  const validMap = map.status === 200 && listed.length > 0 && listed.length <= 300 &&
    listed.length === (map.html.match(/<loc>/g)||[]).length;
  if (!validMap) flag('/sitemap.xml','sitemap','无法完整解析站点地图，限制为核心页抽查');
  const paths = new Set(validMap ? listed : []);
  if (validMap) for (const p of core) if (!paths.has(p)) flag(p,'missing','核心页面未列入站点地图');
  await batch(unique([...core,...paths]), async p => {
    const res = await get(p);
    pages[p] = {status:res.status};
    if (res.status !== 200 || !res.html) {
      flag(p,'http',res.status ? 'HTTP '+res.status+' 或正文不可读' : '探测失败，需换网络重试',res.status && core.includes(p) ? 'P0':'P1');
      return;
    }
    const data = inspect(p,res.html,paths,res.header);
    records.set(p,data);
    pages[p].fingerprint = data.fingerprint;
    issues.push(...data.items.filter(i => validMap || i.code !== 'hreflang'));
  });
  const catalog = records.get('/installers/');
  if (catalog) {
    const slots = new Set(catalog.packages.map(p => {
      const parts = p.match(/^\/downloads\/([\d.]+)\/(lite|full)\/CCBox-([\d.]+).*-(macos-arm64\.dmg|macos-amd64\.dmg|windows-amd64-setup\.exe|linux-amd64\.deb)$/);
      return parts && parts[1] === parts[3] ? parts[2]+'/'+parts[4] : null;
    }));
    if (slots.has(null) || slots.size !== 8 || catalog.packages.length !== 8 || catalog.versions.length !== 1)
      flag('/installers/','catalog','核对四种平台的轻量与完整安装包及版本');
    for (const [p,data] of records) {
      if ((p.endsWith('/docs/installation/') || core.includes(p)) && catalog.versions.length === 1 &&
        data.versions.some(v => v !== catalog.versions[0]))
        flag(p,'version','安装示例 '+data.versions.join(', ')+' 与下载中心 '+catalog.versions[0]+' 不一致');
    }
  }
  const assets = unique([...records.values()].flatMap(d => d.packages));
  const other = unique([...records.values()].flatMap(d => d.outbound)).filter(p => !pages[p]);
  if (assets.length > 24 || other.length > 40) flag('/','limit','抽查数量超过上限，需人工核对链接');
  await batch([...assets.slice(0,24),...other.slice(0,40)], async p => {
    const res = await get(p,'HEAD');
    const pkg = binary.test(p);
    if (pkg) downloads[p] = res.status;
    if (res.status !== 200 || (pkg && /text\/html/i.test(res.type)))
      flag(p, pkg ? 'download':'internal', 'HEAD '+(res.status||'未响应')+'，需复核跳转、响应类型或可达性',
        pkg && [404,410].includes(res.status) ? 'P0':'P1');
  });
  const pending = validMap && localXml ? routes(localXml).filter(p => !paths.has(p)) : null;
  const complete = validMap && robot.status === 200 && !issues.some(i=>i.code==='redirect') && records.size === Object.keys(pages).length &&
    !!catalog?.packages.length && assets.length <= 24 && other.length <= 40 && !issues.some(i => ['download','internal'].includes(i.code));
  return {complete, redirects, listed:validMap ? paths.size : null, pages, downloads, pending, versions:catalog?.versions ?? [],
    issues:issues.sort((a,b)=>(a.priority+a.path+a.code).localeCompare(b.priority+b.path+b.code))};
}
