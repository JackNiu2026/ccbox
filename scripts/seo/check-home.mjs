import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';

export function checkHome(before, after, read = readFileSync) {
  assert.ok(before && after && before !== after, '请指定不同的基准和候选构建目录');
  for (const file of ['index.html','en/index.html','zh-TW/index.html']) {
    const a = read(join(before,file)), b = read(join(after,file));
    assert.ok(a.length && a.equals(b), file+' 首页内容发生变化，请保留原文件');
  }
}
if (import.meta.main) {
  checkHome(process.argv[2], process.argv[3]);
  console.log('三个语言版本的首页 HTML 均逐字节一致');
}
