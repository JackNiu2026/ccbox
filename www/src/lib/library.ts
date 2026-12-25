import type {MarkdownInstance} from 'astro';
import { guidePages,guideURL } from './guide';

export const sections = {
  features: {title:'产品功能',description:'了解 CCBox 如何为 Claude Code、Claude Desktop 和网页版提供独立工作环境，以及共享项目、账号和网络的使用边界。'},
  learn: {title:'技术教程',description:'从选择安装包到在工作台打开第一个项目，按步骤配置 Claude Code、检查网络并处理常见问题。'},
  compare: {title:'方案对比',description:'按项目位置、工具链和任务时长，比较 Claude Code 在本机、虚拟机、容器和 VPS 上的运行方式。'},
};
export type Section = keyof typeof sections;
type Entry = {title:string; description:string; guide:string; related:string[]; order:number; image?: string; caption?: string};
const pages = import.meta.glob<MarkdownInstance<Entry>>('../library/*/*.md',{eager:true});
const base = import.meta.env.BASE_URL;
export const articles=Object.entries(pages).map(([file,content])=>{
  const [,section,slug] = file.match(/\/library\/(\w+)\/([a-z0-9-]+)\.md$/)!;
  const guide = guidePages.find(g=>g.slug===content.frontmatter.guide);
  if(!guide || !Object.hasOwn(sections,section)) throw Error('Unknown guide or section: '+file);
  const key=section+'/'+slug;
  return {...content.frontmatter, key, section:section as Section, href:base+key+'/', content, guideTitle:guide.title,guideHref:guideURL(guide.slug)};
}).sort((a,b)=>a.order-b.order);
export function relatedPages(keys:string[]){
  return keys.map(key=>{
    const article=articles.find(a=>a.key===key);
    if(!article) throw Error('Unknown related article: '+key);
    return article;
  });
}
