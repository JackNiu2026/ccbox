import catalog from '../data/editions.json';
import { installerCatalog } from './edition-routes.mjs';
import type { ReleaseMetadata } from './release';

export interface Media {
  path: string;
  size: number;
  sha256: string;
  unsigned: boolean;
  url: string;
}
interface Catalog {
  version: string;
  packages: Record<string, Record<'lite' | 'full', Media | null>>;
}

export function editionCatalog(release: ReleaseMetadata): Catalog | undefined {
  return installerCatalog(release, catalog);
}
