import catalog from '../data/editions.json';

interface Media {
  // Relative to the versioned directory on ccbox.org, e.g. lite/<installer>.
  path: string;
  size: number;
  sha256: string;
}
interface Catalog {
  version: string;
  packages: Record<string, Record<'lite' | 'full', Media | null>>;
}

// The homepage catalog is independent of the updater feed. Staged single-package builds
// still serve their own verified downloads.
export function editionCatalog(): Catalog {
  const data: Catalog = catalog;
  const paths = new Set<string>();
  if (!/^\d+\.\d+\.\d+$/.test(data.version)) throw Error('Invalid package version');
  for (const [platform, pair] of Object.entries(data.packages)) {
    const extension = platform === 'Linux' ? '.deb' : platform === 'Windows' ? '.exe' : '.dmg';
    for (const item of Object.values(pair)) {
      if (!item) continue;
      if (!/^(?:[\w-]+\/)*[\w-][\w.-]+$/.test(item.path) || !item.path.endsWith(extension) ||
          paths.has(item.path) || !Number.isSafeInteger(item.size) || item.size <= 0 ||
          !/^[\da-f]{64}$/.test(item.sha256)) throw Error('Invalid installer for ' + platform);
      paths.add(item.path);
    }
  }
  return data;
}
