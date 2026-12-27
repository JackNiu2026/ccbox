import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';

export function touchesImageInputs(paths) {
  return paths.some(p => p.startsWith('scripts/base-image/') || [
    'agent-vm.setup.sh', 'internal/cage/tool-versions.env',
    'third_party/lima/templates/_images/debian-13.yaml', '.github/workflows/ccbox-base-images.yml',
  ].includes(p));
}

// Select fast checks only. Unknown/shared changes need both suites.
export function classify(paths) {
  const code = paths.filter(p => !/^(docs\/|www\/|README(?:\.[\w-]+)?\.md$)/.test(p));
  const shared = !paths.length || code.some(p => !/^(ui|internal|cmd)\//.test(p));
  return {
    ui: shared || code.some(p => p.startsWith('ui/')),
    go: shared || code.some(p => /^(internal|cmd)\//.test(p)),
  };
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  const paths = readFileSync(process.argv[2], 'utf8').split('\0').filter(Boolean);
  const {ui, go} = classify(paths);
  console.log(`ui=${ui}\ngo=${go}\nimage=${touchesImageInputs(paths)}`);
}
