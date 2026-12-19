import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
export function classify(paths) {
  if (!paths.length) return 'all';
  if (paths.every(p => /^ui\/(src|public)\//.test(p))) return 'ui';
  for (const os of ['windows','linux','macos']) {
    if (paths.every(p => p.startsWith('packaging/'+os+'/') || p.startsWith('desktop/'+os+'/'))) return os;
  }
  return 'all';
}
if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url)
  console.log(classify(readFileSync(process.argv[2],'utf8').split('\0').filter(Boolean)));
