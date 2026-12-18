import { execFileSync } from 'node:child_process';
import { existsSync, lstatSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { parseArgs } from 'node:util';

const policy = JSON.parse(readFileSync(new URL('./ccbox-sync.json', import.meta.url), 'utf8'));
const files = new Set(policy.files);
const eligible = /^internal\/(?:vm|host|managedproxy|diagnostics|cage|workbench)\/[a-z0-9_]+\.go$/;
const manual = /^internal\/(?:vm|host|managedproxy|diagnostics|cage|containerenv|guestos|guestprofile|hostimage|hostproxy|mounts|netguard|proxyimport|durable|workbench)\//;
const protectedParts = /(?:^|\/)(?:server|api|routes?|auth|license|brand|update|identity|settings|storage|paths|defaults|account|claude_account|ui|embed)(?:[_.]|\/|$)/i;
const sensitive = /json\s*:\s*"|\/api\/|ccbox|claude[-_]cage|cage[_-]|(?:box|cage)data|go:(?:embed|linkname|generate)|\/license\b|\/appupdate\b|(?:HandleFunc|Handle)\s*\(/i;

function git(cwd, ...args) {
  // Pass a bare mirror explicitly, without relaxing Git's safe.bareRepository.
  const bare = !existsSync(resolve(cwd, '.git')) && existsSync(resolve(cwd, 'HEAD')) && existsSync(resolve(cwd, 'objects'));
  if (bare) args.unshift('--git-dir=' + cwd);
  return execFileSync('git', ['--no-pager', ...args], {
    cwd, encoding: 'utf8', maxBuffer: 32 * 1024 ** 2, stdio: ['ignore', 'pipe', 'pipe'],
  });
}
function commit(cwd, sha) {
  if (!/^[0-9a-f]{40}$/.test(sha) || git(cwd, 'rev-parse', '--verify', sha + '^{commit}').trim() !== sha) {
    throw new Error('Expected a full, existing commit SHA');
  }
  return sha;
}
function changes(cwd, refs) {
  const fields = git(cwd, 'diff', '--no-ext-diff', '--no-textconv', '--raw', '--no-renames', '-z', ...refs, '--').split('\0');
  const entries = [];
  for (let i = 0; i < fields.length - 1; i += 2) {
    const [oldMode, mode, , , status] = fields[i].slice(1).split(' ');
    entries.push({ status, path: fields[i+1], oldMode, mode });
  }
  return entries;
}
function report({ repo, from, to }) {
  if (!repo) throw new Error('Missing --repo');
  const cwd = resolve(repo);
  from = commit(cwd, from ?? policy.upstreamCommit);
  to = commit(cwd, to);
  const counts = { reviewed: 0, manual: 0, protected: 0 };
  const list = changes(cwd, [from, to]).map(({ path, status }) => {
    const target = policy.sourceMap[path] ?? path;
    const group = files.has(target) ? 'reviewed'
      : manual.test(path) && !protectedParts.test(path) ? 'manual' : 'protected';
    counts[group]++;
    return { path, status, group, ...(target !== path && { target }) };
  });
  console.log(JSON.stringify({ from, to, counts, changes: list }, null, 2));
}
function check({ base }) {
  const cwd = process.cwd();
  if (git(cwd, 'rev-parse', '--show-prefix').trim()) throw new Error('Run check from the CCBox root');
  commit(cwd, base);
  // Git exits non-zero for unrelated histories. execFileSync propagates it.
  git(cwd, 'merge-base', '--is-ancestor', base, 'HEAD');
  const failed = new Set();
  const seen = new Set();
  function inspect({ path, status, mode, oldMode }, refs) {
    seen.add(path);
    if (!files.has(path) || !eligible.test(path) || protectedParts.test(path)) {
      failed.add('Outside approved scope: ' + path);
      return;
    }
    if (!['A', 'M'].includes(status) || mode !== '100644' || !['100644','000000'].includes(oldMode)) {
      failed.add('Deletion, type or mode change: ' + path);
      return;
    }
    if (path.endsWith('_test.go')) return;
    let lines;
    if (refs) {
      const diff = git(cwd, 'diff', '--no-ext-diff', '--no-textconv', '--no-renames', '--unified=0', ...refs, '--', path);
      if (/^Binary files /m.test(diff)) failed.add('Binary: ' + path);
      lines = diff.split('\n').filter(l => /^[+-]/.test(l) && !/^(?:\+\+\+|---) [ab]\//.test(l));
    } else {
      lines = readFileSync(path, 'utf8').split('\n');
    }
    if (lines.some(line => sensitive.test(line) || line.includes('\0'))) failed.add('Contract or identity marker: ' + path);
  }
  for (const refs of [[base, 'HEAD'], ['--cached', base], [base]]) {
    for (const entry of changes(cwd, refs)) inspect(entry, refs);
  }
  for (const path of git(cwd, 'ls-files', '-o', '--exclude-standard', '-z').split('\0').filter(Boolean)) {
    const mode = lstatSync(path).isFile() ? '100644' : '120000';
    inspect({ path, status: 'A', mode, oldMode: '000000' });
  }
  if (failed.size) throw new Error([...failed].join('\n'));
  console.log('CCBox core scope OK (' + seen.size + ' paths against ' + base + ')');
}

try {
  const [command, ...args] = process.argv.slice(2);
  if (!['check','report'].includes(command)) throw new Error('Expected check --base SHA or report --repo PATH [--from SHA] --to SHA');
  const names = command === 'check' ? ['base'] : ['repo', 'from', 'to'];
  const { values } = parseArgs({ args, options: Object.fromEntries(names.map(n => [n, { type: 'string' }])) });
  if (command === 'check') check(values);
  else report(values);
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
