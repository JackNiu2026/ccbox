import test from 'node:test';
import assert from 'node:assert/strict';
import {classify, touchesImageInputs} from './ci-scope.mjs';

test('separate documentation, UI and Go sources without dropping mixed changes', () => {
  assert.deepEqual(classify(['docs/README.md', 'README.zh-TW.md', 'www/src/a']), {ui: false, go: false});
  assert.deepEqual(classify(['ui/package-lock.json', 'docs/a']), {ui: true, go: false});
  assert.deepEqual(classify(['cmd/cage/main.go', 'internal/payment/order.go']), {ui: false, go: true});
  for (const paths of [[], ['ui/src/a', 'internal/workbench/a.go'], ['VERSION'], ['go.mod'],
    ['desktop/windows/App.cs'], ['.github/workflows/ci.yml'], ['README.md\ngo=false']]) {
    assert.deepEqual(classify(paths), {ui: true, go: true});
  }
});

test('flag base image inputs for manual review without requesting a build', () => {
  for (const file of ['scripts/base-image/provision.sh', 'agent-vm.setup.sh', 'internal/cage/tool-versions.env',
    'third_party/lima/templates/_images/debian-13.yaml', '.github/workflows/ccbox-base-images.yml']) {
    assert.ok(touchesImageInputs(['docs/a.md', file]));
  }
  assert.equal(touchesImageInputs(['ui/src/index.ts', 'docs/first-run.md']), false);
});
