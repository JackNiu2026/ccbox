import type {APIRoute} from 'astro';
import { languages } from '../i18n/ccbox';
import { pathFor } from '../lib/home';
import { guidePages, guideURL } from '../lib/guide';
import { articles, sections } from '../lib/library';

export const GET: APIRoute = ({site}) => {
  const base = import.meta.env.BASE_URL;
  const pages = [
    ...languages.map(l=>pathFor(l.code)),
    ...languages.map(l=>pathFor(l.code)+'pricing/'),
    ...['installers','releases','about','support','privacy', ...Object.keys(sections)].map(p=>base+p+'/'),
    ...guidePages.map(page=>guideURL(page.slug)),
    ...articles.map(page=>page.href),
  ];
  // Omit lastmod where an editorial date cannot be established. Build time is not a page edit.
  const entries = pages.map(path=>{
    const url = new URL(path, site ?? 'https://ccbox.org/').href.replaceAll('&','&amp;');
    return '  <url><loc>'+url+'</loc></url>';
  });
  return new Response(['<?xml version="1.0" encoding="UTF-8"?>','<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',...entries,'</urlset>',''].join('\n'),{headers:{'Content-Type':'application/xml; charset=utf-8'}});
};
