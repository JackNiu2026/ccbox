import type {APIRoute} from 'astro';
export const GET: APIRoute = ({site}) => {
  const url = new URL(import.meta.env.BASE_URL+'sitemap.xml', site ?? 'https://ccbox.org/');
  return new Response('User-agent: *\nAllow: /\n\nSitemap: '+url.href+'\n',{headers:{'Content-Type':'text/plain; charset=utf-8'}});
};
