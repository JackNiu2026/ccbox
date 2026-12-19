import {readFileSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
import assert from 'node:assert/strict';
const review = JSON.parse(readFileSync(process.argv[2],'utf8'));
const lines = [];
const line = text => lines.push(text);
if (review.to) {
  assert.match(review.from, /^[a-f0-9]{40}$/);
  assert.match(review.to, /^[a-f0-9]{40}$/);
}
line('# CCBox 核心同步审阅草稿\n');
if (review.to) line('上游范围 `'+review.from+'` → `'+review.to+'`\n');
const safe = value => value.replace(/[^a-zA-Z0-9_./-]/g,'?');
for (const [id,title] of [['reviewed','已审阅路径，需复核新代码'],['manual','新增或涉及兼容性，需人工审阅'],['protected','受保护文件，仅供参考']]) {
  const files = review.changes.filter(c=>c.group===id);
  line('## '+title+'（'+files.length+'）\n');
  for (const change of files) line('- [ ] `'+safe(change.path)+'`'+(change.target?' → `'+safe(change.target)+'`':''));
}
line('\n- [ ] 记录已移植与跳过的变更及原因\n- [ ] 验证存储、身份、网络隔离与三平台测试结果\n- [ ] 通过范围检查后再提交合并审阅');

const body = lines.join('\n');
if (process.argv.length === 3) {
  console.log(body);
} else {
  // This action is never scheduled. It requires a reviewed, published CCBox
  // branch and the exact matching SHA on GitHub. No automatic push or merge.
  assert.equal(process.argv[3], '--open-draft');
  assert.equal(process.argv.length, 4);
  assert.ok(review.to && review.changes.some(change => change.group === 'reviewed'));
  const repo = 'JackNiu2026/ccbox';
  const run = (cmd,...args) => execFileSync(cmd,args,{encoding:'utf8'}).trim();
  const branch = run('git','branch','--show-current');
  assert.match(branch,/^codex\/ccbox-sync-[A-Za-z0-9._-]+$/);
  assert.equal(run('git','status','--porcelain'),'');
  const remoteSHA = name => run('gh','api','repos/'+repo+'/git/ref/heads/'+name,'--jq','.object.sha');
  const main = remoteSHA('main');
  const tip = run('git','rev-parse','HEAD');
  assert.notEqual(tip,main);
  assert.equal(tip,remoteSHA(branch));
  run(process.execPath,'scripts/ccbox-sync.mjs','check','--base',main);
  const result = execFileSync('gh',['pr','create','--draft','--repo',repo,'--base','main','--head',branch,
    '--title','CCBox 核心同步审阅 '+review.to.slice(0,12),'--body-file','-'],{encoding:'utf8',input:body});
  console.log(result.trim());
}
