import assert from 'node:assert/strict';
import {existsSync, readFileSync, readdirSync} from 'node:fs';
import test from 'node:test';

const folder = '.github/workflows/';
const read = name => readFileSync(folder + name, 'utf8').replaceAll('\r\n', '\n');
const automatic = {
  'checks.yml': ['pull_request', 'push'],
  'www.yml': ['pull_request', 'push'],
  'cage-core-review.yml': ['pull_request', 'schedule'],
  'search-submission.yml': ['deployment_status', 'schedule'],
  'seo-reports.yml': ['schedule'],
};

// Require the repository's two-space event mapping. Reject shorthand or unknown
// triggers for review. actionlint separately checks the full YAML and expressions.
test('package jobs have no automatic entry point', () => {
  const found = {};
  for (const file of readdirSync(folder).filter(name => /\.ya?ml$/.test(name))) {
    const text = read(file);
    const events = text.match(/^on:\n((?:[ \t].*\n|\n)+)/m)?.[1];
    assert.ok(events, file);
    const names = events.split('\n').filter(line => line.trim() && !line.startsWith('    '))
      .map(line => {
        assert.match(line, /^  \w+:$/, file);
        return line.trim().slice(0, -1);
      });
    assert.ok(names.length, file);
    const triggers = names.filter(name => !['workflow_dispatch', 'workflow_call'].includes(name));
    if (triggers.length) {
      found[file] = triggers.sort();
      assert.doesNotMatch(text, /uses:\s*\.\/\.github\/workflows\/|gh workflow run|gh release create/, file);
    }
    for (const [, path] of text.matchAll(/uses:\s*\.\/(\.github\/workflows\/[\w.-]+)/g)) {
      assert.ok(existsSync(path), path);
    }
  }
  assert.deepEqual(found, automatic);
});

test('source checks do not package or upload and website previews require dispatch', () => {
  const source = read('checks.yml');
  assert.doesNotMatch(source, /upload-artifact|run build|scripts\/(?:package|build)-|secrets\.|: write/);
  assert.match(source, /cancel-in-progress: true/);
  const web = read('www.yml').split(/^      - /m);
  for (const marker of ['npm run --prefix www build', 'actions/upload-artifact@']) {
    const steps = web.filter(step => step.includes(marker));
    assert.equal(steps.length, 1);
    assert.match(steps[0], /^        if: github.event_name == 'workflow_dispatch'$/m);
  }
  assert.match(read('cage-core-review.yml'), /report:\n    if: github\.event_name == 'workflow_dispatch' \|\| github\.event_name == 'schedule'\n/);
});

test('manual platform selection preserves media variants and Mac downloader names', () => {
  const ci = read('ci.yml');
  assert.match(ci, /options: \[all, windows, macos, linux, windows-update, acceptance\]/);
  assert.match(ci, /browser-soak:\n    if: inputs.platform == 'acceptance'/);
  assert.ok(ci.includes('node tests/gpu/browser-soak.mjs'));
  for (const platform of ['windows', 'macos', 'linux']) {
    assert.ok(ci.includes(platform + ":\n    if: inputs.platform == 'all' || inputs.platform == '" + platform + "'"));
  }
  assert.match(ci, /artifact_name: ccbox-macos-arm64-.*'update'.*'installer'.*-test/);
  const dmg = read('macos-test-dmg.yml');
  assert.match(dmg, /arm64\) job='macos \/ checks'; machine=arm64/);
  assert.match(dmg, /amd64\) job='macos-intel \/ checks'; machine=x86_64/);
  assert.ok(dmg.includes('^ccbox-macos-${ARCH}-(update|installer|lite)-test$'));
  assert.ok(dmg.includes('[[ "$(lipo -archs "$app/Contents/MacOS/Cage")" == "$CCBOX_DMG_MACHINE" ]]'));
  assert.ok(dmg.includes("grep -Fx success"));
  assert.ok(dmg.includes('codesign --verify --deep --strict "$mount/ccBox.app"'));
});

test('Windows Lite exercises fresh install and historical upgrade on separate hosted runners', () => {
  const win = read('windows-build.yml');
  assert.match(win, /CCBOX_TEST_LITE_UPGRADE: .*matrix\.os == 'windows-2025' && inputs\.offline_media == 'lite'.*runner\.environment == 'github-hosted'/);
  const build = readFileSync('scripts/ci-windows-build.ps1', 'utf8');
  assert.ok(build.includes('$installTests.PreviousLite = $true'));
  const transactions = read('ci.yml').split('  windows-update:\n')[1].split('  linux:\n')[0];
  assert.ok(transactions.includes("inputs.platform == 'windows-update'"));
  assert.ok(transactions.includes("!inputs.update_only"));
  assert.ok(transactions.includes('runs-on: windows-2025'));
  assert.ok(transactions.includes('./scripts/test-windows-update-flow.ps1'));
  assert.ok(build.includes("Enter-CiPhase 'Signed automatic update and rollback transactions'"));
});

test('manual Apple Silicon tests can use the alternate runner without switching Intel', () => {
  const ci = read('ci.yml');
  assert.match(ci, /macos_26:\n +description: .*\n +type: boolean\n +default: false/);
  assert.ok(ci.split('  macos:\n')[1].split('  macos-intel:\n')[0].includes('macos_26: ${{ inputs.macos_26 }}'));
  assert.ok(!ci.split('  macos-intel:\n')[1].includes('macos_26:'));
});

test('manual tests limit duplicate uploads without reducing runner coverage', () => {
  const win = read('windows-build.yml');
  assert.ok(win.includes('os: [windows-2022, windows-2025]'));
  assert.match(win, /if: matrix\.os == 'windows-2025'\s+with:\s+name: .*matrix\.os/);
  assert.match(read('macos-build.yml'), /!inputs\.release && inputs\.upload_macos_zip/);
  assert.match(read('ci.yml'), /upload_macos_zip:\n +description: .*\n +type: boolean\n +default: false/);
});
