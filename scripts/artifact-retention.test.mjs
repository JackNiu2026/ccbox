import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';

import {inventory, summary} from './artifact-retention.mjs';

// Every active upload step must specify a lifetime. Keep release paths and
// diagnostic reports distinct even when they share a reusable workflow.
const linuxDays = '${{ inputs.release && 14 || 2 }}';
const policy = {
  'windows-build': [2, 1, 7, 14, 7],
  'macos-build': [2, 2, 14, 14, 14],
  'linux-build': [linuxDays, 7],
  'mobile-build': [2, 14, 2],
  'macos-test-dmg': [2],
  'www': [2],
  'website-release': [14],
  'release-platforms': [14],
  'macos-signing-inputs': [14],
  'windows-signing-check': [7],
  'cage-core-review': [7],
  'search-submission': [7],
  'ccbox-base-images': [90],
  'ccbox-chromium-test': [1],
  'ccbox-display-fixture': [2],
  'ccbox-gpu': [3, 2],
  '../actions/desktop-media/action': [1],
};

function uploads(file) {
  return readFileSync('.github/workflows/' + file, 'utf8')
    .split(/(?=^ +- )/m)
    .filter(step => /uses:\s*actions\/upload-artifact@/.test(step));
}

for (const [name, expected] of Object.entries(policy)) {
  test('retention for ' + name, () => {
    const steps = uploads(name + '.yml');
    const days = steps.map(step => step.match(/^ +retention-days:\s*(.+)$/m)?.[1]?.trim());
    assert.deepEqual(days, expected.map(String));
    for (const [i, step] of steps.entries()) {
      if (/-failed-candidate\s*$/m.test(step)) assert.equal(days[i], '1');
      if (/-reports\s*$/m.test(step)) assert.equal(days[i], '7');
    }
  });
}

test('new artifact uploads require a retention policy', () => {
  for (const folder of ['.', '../actions']) {
    for (const file of readdirSync('.github/workflows/' + folder, {recursive: true})) {
      if (!/\.ya?ml$/.test(file)) continue;
      const path = (folder === '.' ? '' : folder + '/') + file.replaceAll('\\', '/');
      if (uploads(path).length) assert.ok(Object.hasOwn(policy, path.replace(/\.ya?ml$/, '')), path);
    }
  }
});


test('protect two successful image pairs without mixing runs or using expired media', () => {
  const now = Date.parse('2026-01-01T00:00:00Z');
  const rows = [];
  function add(id, name, extra = {}) {
    rows.push({id: rows.length + 1, workflow_run: {id}, name, size_in_bytes: 100,
      expires_at: '2026-01-10T04:00:00Z', ...extra});
  }
  for (const id of [1, 3, 2, 4, 5, 6]) {
    add(id, 'ccbox-debian13-amd64');
    if (id !== 4) add(id, 'ccbox-debian13-arm64', {expired: id === 5});
  }
  add(7, 'ccbox-macos-signing-inputs', {expires_at: '2026-01-03T04:00:00Z'});
  add(8, 'CCBox-1.3.1-macOS-Intel-MacSign.zip');
  add(9, 'CCBox-1.3.0-macOS-Intel-MacSign.zip', {expires_at: '2025-12-31T12:00:00Z'});
  const data = inventory(rows, [1, 2, 3, 4, 5], now);
  assert.deepEqual(data.pairs.map(([id]) => id), [3, 2]);
  assert.equal(data.signing.length, 2);
  assert.equal(data.upcoming.length, 1);
  assert.match(summary(data), /2026-01-03 12:00/);
  assert.match(summary(inventory(rows, [1], now)), /不足两套/);
  assert.throws(() => inventory([...rows, rows[0]], [], now), /paging/);
});

test('the manual audit cannot write to Actions or create more artifacts', () => {
  const workflow = readFileSync('.github/workflows/artifact-retention.yml', 'utf8');
  assert.match(workflow, /actions: read/);
  assert.doesNotMatch(workflow, /: write|upload-artifact|--method|secrets\./);
});

test('audit distinguishes release, media and preview files and links expiring releases', () => {
  const now = Date.parse('2026-12-15T00:00:00Z');
  const rows = ['ccbox-website', 'ccbox-website-release', 'release-linux-full',
    'release-macos-sources', 'ccbox-windows-amd64-lite-test-windows-2025', 'local-media-arm64',
    'unknown | injected label', 'ccbox-debian13-arm64'].map((name, id) => ({
      id, name, workflow_run: {id: id + 1}, size_in_bytes: 2 ** 30, expires_at: '2026-12-16T23:00:00Z',
    }));
  const report = summary(inventory(rows, [], now));
  for (const label of ['网站预览', '网站发行文件', '桌面测试与诊断', '本次运行的镜像副本', '基础镜像', '其他（逐项复核）']) {
    assert.ok(report.includes('| ' + label + ' | 1 | 1.00 | 1 | 2026-12-17 07:00 |'));
  }
  assert.ok(report.includes('发行、候选、源码与报告 | 2 | 2.00 | 2 |'));
  assert.doesNotMatch(report, /injected|runs\/(1|5|6|7)\)/);
  for (const run of [2, 3, 4, 8]) assert.ok(report.includes('/runs/' + run + ')'));
});
