import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./ccbox-sync.mjs', import.meta.url));
function fixture(t) {
  const cwd = mkdtempSync(join(tmpdir(), 'ccbox-sync-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
  const write = (name, data = 'package vm\n') => {
    mkdirSync(dirname(join(cwd, name)), { recursive: true });
    writeFileSync(join(cwd, name), data);
  };
  const commit = () => {
    git('add', '-A');
    git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@localhost', '-c', 'commit.gpgsign=false', 'commit', '-qm', 'fixture');
    return git('rev-parse', 'HEAD');
  };
  const run = (...args) => spawnSync(process.execPath, [script, ...args], { cwd, encoding: 'utf8' });
  git('init', '-q');
  write('internal/vm/start_error.go');
  write('ui/src/main.ts', 'original');
  write('internal/workbench/server.go', 'package workbench');
  const base = commit();
  return { cwd, git, write, commit, base, run, check: () => run('check', '--base', base) };
}

test('allows reviewed backend files and catches staged, untracked and committed protected paths', t => {
  const { write, git, check, commit } = fixture(t);
  write('internal/vm/start_error.go', 'package vm\nfunc privateHelper() {}\n');
  assert.equal(check().status, 0);
  write('ui/src/main.ts', 'changed');
  git('add', 'ui');
  assert.match(check().stderr, /ui\/src/);
  commit();
  for (const p of ['www/index.html','internal/license/accounts.go','desktop/icon.png','packaging/setup.nsi','internal/workbench/server.go','cmd/cage/main.go','internal/vm/unreviewed.go','scripts/check-ccbox-brand.mjs']) write(p, 'changed');
  const result = check();
  assert.notEqual(result.status, 0);
  for (const p of ['ui/src','www/', 'internal/license/', 'desktop/', 'packaging/', 'server.go','cmd/cage/', 'unreviewed.go','check-ccbox-brand']) assert.ok(result.stderr.includes(p), result.stderr);
});

test('rejects interface and brand edits, deletion, and invalid bases', t => {
  const { write, run, check, git } = fixture(t);
  for (const line of ['type State struct { New string `json:"new"` }','const env = "CLAUDE_CAGE_CONFIG"', 'const api = "/api/login"', 'const host = "https://ccbox.org/"', 'const brand = "CCBox"', 'const id = "org.ccbox.desktop"']) {
    write('internal/vm/start_error.go', 'package vm\n' + line + '\n');
    assert.notEqual(check().status, 0, line);
  }
  git('rm','-f','internal/vm/start_error.go');
  assert.notEqual(check().status, 0);
  assert.notEqual(run('check', '--base', '--help').status, 0);
});

test('report compares immutable commits, flags new and removed files and never edits either checkout', t => {
  const { cwd, git, write, commit, base, run } = fixture(t);
  write('internal/vm/start_error.go', 'package vm\nfunc New() {}\n');
  write('internal/vm/unknown.go');
  write('internal/license/grant.go');
  write('ui/src/main.ts','upstream');
  git('rm','-f','internal/workbench/server.go');
  const target = commit();
  write('ui/src/main.ts','local edits');
  const before = git('status','--porcelain');
  const args = ['report','--repo',cwd,'--from',base,'--to'];
  const result = run(...args,target);
  assert.equal(result.status, 0, result.stderr);
  const report = JSON.parse(result.stdout);
  assert.equal(report.to,target);
  const groups = Object.fromEntries(report.changes.map(c => [c.path,c.group]));
  assert.equal(groups['internal/vm/start_error.go'],'reviewed');
  assert.equal(groups['internal/vm/unknown.go'],'manual');
  assert.equal(groups['internal/workbench/server.go'],'protected');
  assert.equal(groups['ui/src/main.ts'],'protected');
  assert.equal(groups['internal/license/grant.go'],'protected');
  assert.ok(report.changes.some(c => c.status === 'D'));
  assert.equal(git('status','--porcelain'),before);
  assert.equal(readFileSync(join(cwd,'ui/src/main.ts'),'utf8'),'local edits');
  assert.notEqual(run(...args,'main').status,0);
  assert.notEqual(run(...args,'0'.repeat(40)).status,0);
});

test('can read a bare mirror even with explicit-only bare repositories', t => {
  const { cwd, git, base, run } = fixture(t);
  const repo = join(cwd, 'upstream.git');
  git('clone', '-q', '--bare', '--no-local', cwd, repo);
  const result = run('report', '--repo', repo, '--from', base, '--to', base);
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(JSON.parse(result.stdout).changes, []);
});

test('a clean worktree cannot mask a staged API change or an untracked identity', t => {
  const { write, git, check } = fixture(t);
  write('internal/vm/start_error.go', 'package vm\nconst api = "/api/login"\n');
  git('add', 'internal/vm/start_error.go');
  write('internal/vm/start_error.go');
  assert.match(check().stderr, /Contract/);
  write('internal/managedproxy/config_cache.go', 'package managedproxy\nconst name = "CCBox"\n');
  assert.match(check().stderr, /config_cache/);
});

test('a separately reviewed port admits only the pinned change set on the policy base', t => {
  const { cwd, write, git, commit, base, check } = fixture(t);
  write('ui/src/main.ts', 'reviewed UI change');
  write('internal/workbench/server.go', 'reviewed server change');
  const tip = commit();
  assert.notEqual(check().status, 0);

  // In the fixture only, model a separate policy change on the original base.
  const dir = mkdtempSync(join(tmpdir(), 'ccbox-policy-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const tool = join(dir, 'ccbox-sync.mjs');
  const config = JSON.parse(readFileSync(join(dirname(script), 'ccbox-sync.json'), 'utf8'));
  config.reviewedPort = { from: base, tip };
  writeFileSync(tool, readFileSync(script));
  writeFileSync(join(dir, 'ccbox-sync.json'), JSON.stringify(config));
  const run = sha => spawnSync(process.execPath, [tool, 'check', '--base', sha], { cwd, encoding: 'utf8' });
  assert.notEqual(run(base).status, 0, 'unapproved local manifest');
  git('switch', '-q', '-c', 'policy-only', base);
  write('scripts/ccbox-sync.json', JSON.stringify(config));
  const trusted = commit();
  git('-c','user.name=Fixture','-c','user.email=fixture@localhost','-c','commit.gpgsign=false',
    'merge', '-q', '--no-ff', tip, '-m', 'fixture merge');
  const result = run(trusted);
  assert.equal(result.status, 0, result.stderr);
  write('ui/src/main.ts', 'different');
  assert.notEqual(run(trusted).status, 0, 'unstaged content');
  git('add', 'ui');
  write('ui/src/main.ts', 'reviewed UI change');
  assert.notEqual(run(trusted).status, 0, 'different staged content');
  git('add', 'ui');
  assert.equal(run(trusted).status, 0);
  write('ui/extra.txt', 'extra');
  assert.notEqual(run(trusted).status, 0, 'untracked content');
  commit();
  assert.notEqual(run(trusted).status, 0, 'additional committed path');
});
