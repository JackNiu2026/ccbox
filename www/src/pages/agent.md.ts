import {downloadVersion} from '../lib/search';
import guide from '../../../docs/guide/agent.md?raw';

export function GET() {
  const overview = ['# CCBox · '+downloadVersion, 'CCBox 提供本地虚拟机和可选的 Linux 云端工作台。Claude 账号与网络服务由用户准备。只共享已获授权的目录。', 'CCBox is an independent desktop workspace for Claude Code, Claude Desktop and the web. Shared projects may write back to host files. Online services may receive submitted content.', '[Desktop download catalog](https://ccbox.org/installers/) · [Features](https://ccbox.org/features/) · [Tutorials](https://ccbox.org/learn/) · [Comparisons](https://ccbox.org/compare/)'].join('\n\n');
  const text = overview+'\n\n'+guide.replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, '').replace(/\]\(([a-z-]+)\.md(#[^)]*)?\)/g, (_, slug: string, hash = '') => "](" + import.meta.env.BASE_URL + "docs/" + (slug === "index" ? "" : slug + "/") + hash + ")");
  return new Response(text, { headers: { 'Content-Type': 'text/markdown; charset=utf-8' } });
}
