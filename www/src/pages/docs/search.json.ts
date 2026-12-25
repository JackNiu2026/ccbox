import {guidePages,guideURL} from '../../lib/guide';
export function GET(){
  const index = guidePages.map(page=>({
    title:page.title, description:page.description, url:guideURL(page.slug),
    text:[page.keywords,page.content.rawContent().replace(/<[^>]+>/g,'')].join(' '),
  }));
  return Response.json(index);
}
