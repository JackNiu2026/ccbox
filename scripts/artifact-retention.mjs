import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';

const day = 86400000;
const beijingOffset = 8 * 3600000;
const sum = rows => rows.reduce((bytes, row) => bytes + row.size_in_bytes, 0);
const gib = rows => (sum(rows) / 2 ** 30).toFixed(2);
const expiry = rows => Math.min(...rows.map(row => Date.parse(row.expires_at)));
const runId = row => row.workflow_run?.id;
const link = id => `[#${id}](https://github.com/JackNiu2026/ccbox/actions/runs/${id})`;

export function inventory(artifacts, successfulImages, now = Date.now()) {
  const active = artifacts.filter(row => !row.expired && Date.parse(row.expires_at) > now);
  if (new Set(active.map(row => row.id)).size !== active.length) {
    throw Error('Inventory changed while paging. Retry the audit.');
  }
  const successful = new Set(successfulImages);
  const images = active.filter(row => successful.has(runId(row)) &&
    /^ccbox-debian13-(amd64|arm64)$/.test(row.name) && row.size_in_bytes > 0);
  // Never mix different run IDs to assemble a pair. A newer partial run is not a fallback.
  const pairs = [...Map.groupBy(images, runId)]
    .filter(([, rows]) => rows.length === 2 && rows[0].name !== rows[1].name)
    .sort(([a], [b]) => b - a).slice(0, 2);
  const signing = active.filter(row => Number.isSafeInteger(runId(row)) &&
    (row.name === 'ccbox-macos-signing-inputs' || /^CCBox-[\w.-]+-MacSign\.zip$/.test(row.name)));
  return {active, pairs, signing, upcoming: active.filter(row => Date.parse(row.expires_at) <= now + 7 * day)};
}

export function summary({active, pairs, signing, upcoming}) {
  const lines = [
    '## CCBox 附件清单',
    `共 ${active.length} 个有效附件，合计 ${gib(active)} GiB。未来 7 天将到期 ${upcoming.length} 个，合计 ${gib(upcoming)} GiB。`,
    '', '本次仅检查附件元数据。配额以 GitHub 账单为准。请在到期前独立归档所需材料。',
    '', '### 最近两套完整的 Debian 基础镜像',
    '仅列出 main 成功运行中的双架构组合。构建前仍需核验镜像 SHA-512。',
  ];
  if (pairs.length < 2) lines.push('', '**可用镜像组合不足两套，请核对备份。**');
  function table(groups) {
    lines.push('', '| 运行 | 件数 | GiB | 最早到期（北京时间） |', '|---|---:|---:|---|');
    for (const [id, rows] of groups) {
      const date = new Date(expiry(rows) + beijingOffset).toISOString().slice(0, 16).replace('T', ' ');
      lines.push(`| ${link(id)} | ${rows.length} | ${gib(rows)} | ${date} |`);
    }
  }
  if (pairs.length) table(pairs);
  lines.push('', '### Mac 签名输入与独立 ZIP', `共 ${signing.length} 个附件，合计 ${gib(signing)} GiB。`);
  if (new Set(signing.map(runId)).size > 100) lines.push('表格仅列出最早到期的 100 次运行。');
  if (signing.length) table([...Map.groupBy(signing, runId)].sort(([, a], [, b]) => expiry(a) - expiry(b)).slice(0, 100));
  return lines.join('\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const read = path => JSON.parse(readFileSync(path, 'utf8').replace(/^\uFEFF/, ''));
  const pages = read(process.argv[2]);
  const rows = pages.flatMap(page => page.artifacts);
  if (rows.length !== pages[0].total_count) throw Error('Incomplete inventory. Retry the audit.');
  const runs = read(process.argv[3]).flatMap(page => page.workflow_runs)
    .filter(run => run.conclusion === 'success' && run.head_branch === 'main').map(run => run.id);
  console.log(summary(inventory(rows, runs)));
}
