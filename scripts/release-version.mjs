import { execFileSync } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const numeric = /^(?:0|[1-9][0-9]*)$/;
const syntax = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$/;
const releasePlatforms = ['macos', 'macos-intel', 'windows', 'linux', 'android'];

export function parseVersion(version) {
  if (typeof version !== 'string' || version !== version.trim()) throw new Error('Expected a canonical SemVer without build metadata');
  const match = syntax.exec(version);
  if (!match) throw new Error(`Invalid version: ${version}`);
  const prerelease = match[4] ? match[4].split('.') : [];
  if (prerelease.some(part => /^[0-9]+$/.test(part) && !numeric.test(part))) throw new Error(`Invalid numeric prerelease identifier: ${version}`);
  return { major: BigInt(match[1]), minor: BigInt(match[2]), patch: BigInt(match[3]), prerelease };
}

function compare(a, b) {
  return a === b ? 0 : a < b ? -1 : 1;
}

export function compareVersions(a, b) {
  const left = parseVersion(a);
  const right = parseVersion(b);
  for (const part of ['major', 'minor', 'patch']) {
    const order = compare(left[part], right[part]);
    if (order) return order;
  }
  if (!left.prerelease.length || !right.prerelease.length) {
    return compare(Number(!left.prerelease.length), Number(!right.prerelease.length));
  }
  for (let index = 0; index < Math.max(left.prerelease.length, right.prerelease.length); index++) {
    const x = left.prerelease[index];
    const y = right.prerelease[index];
    if (x === undefined || y === undefined) return compare(left.prerelease.length, right.prerelease.length);
    const xNumeric = numeric.test(x);
    const yNumeric = numeric.test(y);
    const order = xNumeric && yNumeric ? compare(BigInt(x), BigInt(y))
      : xNumeric !== yNumeric ? (xNumeric ? -1 : 1) : compare(x, y);
    if (order) return order;
  }
  return 0;
}

export function nextVersion(current, bump, existingTags = []) {
  parseVersion(current);
  if (!['prerelease', 'patch', 'minor', 'major'].includes(bump)) throw new Error(`Unsupported version bump: ${bump}`);
  if (!Array.isArray(existingTags)) throw new TypeError('existingTags must be an array');
  let highest = current;
  for (const tag of existingTags) {
    if (typeof tag !== 'string' || !tag.startsWith('v')) continue;
    const version = tag.slice(1);
    try { parseVersion(version); } catch { continue; }
    if (compareVersions(version, highest) > 0) highest = version;
  }
  let { major, minor, patch, prerelease } = parseVersion(highest);
  if (bump === 'major') {
    major++;
    minor = patch = 0n;
    prerelease = [];
  } else if (bump === 'minor') {
    minor++;
    patch = 0n;
    prerelease = [];
  } else if (bump === 'patch') {
    if (!prerelease.length) patch++;
    prerelease = [];
  } else if (!prerelease.length) {
    patch++;
    prerelease = ['alpha', '1'];
  } else {
    const last = prerelease.length - 1;
    if (numeric.test(prerelease[last])) prerelease[last] = String(BigInt(prerelease[last]) + 1n);
    else prerelease.push('1');
  }
  return `${major}.${minor}.${patch}${prerelease.length ? `-${prerelease.join('.')}` : ''}`;
}

// JSON.parse validates the document first. Locate only the requested string
// values so dependency data, escaped strings and all formatting stay intact.
function replaceVersions(text, paths, version) {
  const tokens = [...text.matchAll(/"(?:\\.|[^"\\])*"|[{}\[\]:,]|-?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?|true|false|null/g)];
  const changes = [];
  const counts = paths.map(() => 0);
  let index = 0;
  function value(path) {
    const token = tokens[index++];
    const target = paths.findIndex(candidate => candidate.length === path.length && candidate.every((part, i) => part === path[i]));
    if (target !== -1) {
      if (!token[0].startsWith('"')) throw new Error('Package version fields must be strings');
      counts[target]++;
      changes.push({ start: token.index, end: token.index + token[0].length });
    }
    if (token[0] === '{') {
      if (tokens[index][0] === '}') { index++; return; }
      do {
        const key = JSON.parse(tokens[index++][0]);
        index++; // Colon.
        value([...path, key]);
      } while (tokens[index++][0] !== '}');
    } else if (token[0] === '[') {
      if (tokens[index][0] === ']') { index++; return; }
      let item = 0;
      do { value([...path, item++]); } while (tokens[index++][0] !== ']');
    }
  }
  value([]);
  if (counts.some(count => count !== 1)) throw new Error('Expected exactly one value for each package version field');
  let result = text;
  for (const { start, end } of changes.sort((a, b) => b.start - a.start)) {
    result = result.slice(0, start) + JSON.stringify(version) + result.slice(end);
  }
  return result;
}

export function versionFiles(root, version) {
  parseVersion(version);
  const versionPath = resolve(root, 'VERSION');
  const original = readFileSync(versionPath, 'utf8');
  const current = original.trim();
  parseVersion(current);
  const result = new Map([[versionPath, original.replace(current, version)]]);
  for (const directory of ['ui', 'www']) {
    for (const filename of ['package.json', 'package-lock.json']) {
      const path = resolve(root, directory, filename);
      const text = readFileSync(path, 'utf8');
      const document = JSON.parse(text);
      const lock = filename === 'package-lock.json';
      if (document?.version !== current || (lock && document?.packages?.['']?.version !== current)) {
        throw new Error(`${directory}/${filename}: version fields must match VERSION (${current})`);
      }
      const paths = lock ? [['version'], ['packages', '', 'version']] : [['version']];
      result.set(path, replaceVersions(text, paths, version));
    }
  }
  return result;
}

function sourceVersion(root) {
  const version = readFileSync(resolve(root, 'VERSION'), 'utf8').trim();
  parseVersion(version);
  return version;
}

function resolveCommit(root, revision) {
  return execFileSync('git', ['-C', root, 'rev-parse', '--verify', `${revision}^{commit}`], {
    encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'],
  }).trim();
}

export function verifyReleaseSource(root, ref) {
  if (!/^[a-f0-9]{40}$/.test(ref)) throw new Error('Release ref must be a complete lowercase commit SHA');
  if (resolveCommit(root, 'HEAD') !== ref) throw new Error('Release checkout does not match the requested commit');
  const version = sourceVersion(root);
  const tag = `ccbox-v${version}`;
  const tags = execFileSync('git', ['-C', root, 'tag', '--points-at', ref], { encoding: 'utf8' }).trim().split(/\r?\n/);
  if (!tags.some(name => name === tag || (name.startsWith(`${tag}-build.`) && /^[1-9][0-9]*$/.test(name.slice(tag.length + 7))))) {
    throw new Error(`Release tag ${tag} (or its numbered build tag) does not match the requested commit`);
  }
  return { version, ref };
}

export function selectReleasePackages(platforms, packages, { version, ref }) {
  const expected = new Set();
  for (const platform of platforms.trim().split(/\s+/)) {
    if (!releasePlatforms.includes(platform)) throw new Error(`Invalid release platform: ${platform}`);
    if (expected.has(platform)) throw new Error(`Duplicate selected platform: ${platform}`);
    expected.add(platform);
  }
  const found = new Set();
  const channels = new Set();
  for (const { schema, platform, version: packageVersion, commitSha, mode = 'update' } of packages) {
    if (!expected.has(platform)) throw new Error(`Unexpected package for ${platform}`);
    if (!['full', 'lite', 'update'].includes(mode) || (platform === 'android' && mode !== 'update')) throw new Error('Invalid package mode');
    const key = platform + '/' + mode;
    if (channels.has(key)) throw new Error('Duplicate package for ' + key);
    channels.add(key);
    if (schema !== 1 || packageVersion !== version || commitSha !== ref) throw new Error(`Release metadata mismatch for ${platform}`);
    found.add(platform);
  }
  for (const platform of expected) {
    if (!found.has(platform)) throw new Error(`Missing package for ${platform}`);
  }
}

function main([command, ...args]) {
  const root = fileURLToPath(new URL('../', import.meta.url));
  if (command === 'source' && args.length === 1) {
    const { version, ref } = verifyReleaseSource(root, args[0]);
    console.log(`CCBox ${version}: ${ref}`);
    return;
  }
  if (command === 'verify-packages' && args.length >= 3) {
    const [ref, platforms, ...paths] = args;
    const source = verifyReleaseSource(root, ref);
    selectReleasePackages(platforms, paths.map(path => JSON.parse(readFileSync(path, 'utf8'))), source);
    console.log(`Verified CCBox ${source.version} packages (${platforms}) at ${ref}`);
    return;
  }
  const [platform, output] = args;
  if (command !== 'metadata' || args.length !== 2 || !releasePlatforms.includes(platform)) {
    throw new Error('Usage: release-version.mjs source SHA | verify-packages SHA PLATFORMS METADATA... | metadata PLATFORM OUTPUT');
  }
  const version = sourceVersion(root);
  const commitSha = resolveCommit(root, 'HEAD');
  if (!/^[0-9a-f]{40}$/.test(commitSha)) throw new Error('Release metadata requires a 40-character Git commit SHA');
  const destination = resolve(output);
  mkdirSync(dirname(destination), { recursive: true });
  const record = { schema: 1, platform, version, commitSha };
  const mode = process.env.CCBOX_PACKAGE_MODE;
  if (process.env.CCBOX_UNSIGNED_FULL === '1') {
    if (platform !== 'linux' || mode !== 'full') throw new Error('Expected a manual Linux Full installer');
    record.unsigned = true;
  }
  if (mode && platform !== 'android') {
    if (!['full', 'lite', 'update'].includes(mode)) throw new Error('Invalid package mode');
    record.mode = mode;
  }
  // An explicitly requested unsigned preview is labelled as such on the site.
  if (process.env.CCBOX_UNSIGNED_PREVIEW === '1') {
    if (!['windows', 'macos', 'macos-intel'].includes(platform)) throw new Error('Only Windows and macOS have unsigned previews');
    record.unsigned = true;
  }
  writeFileSync(destination, `${JSON.stringify(record, null, 2)}\n`);
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  try { main(process.argv.slice(2)); } catch (error) { console.error(error.message); process.exitCode = 1; }
}
