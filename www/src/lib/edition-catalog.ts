import catalog from '../data/editions.json';
import previous from '../data/previous-editions.json';
import { publicInstallerCatalog as installerCatalog } from './edition-routes.mjs';
import type { ReleaseMetadata } from './release';

const unsignedMacLabel = {
  zh: '未签名 · 未公证，macOS 可能阻止打开',
  'zh-TW': '未簽署 · 未公證，macOS 可能阻止開啟',
  en: 'Unsigned · not notarized. macOS may block this app.',
};

export function unsignedLabel(machine: string, locale: keyof typeof unsignedMacLabel) {
  if (machine.startsWith('macOS')) return unsignedMacLabel[locale];
  if (machine === 'Windows') return {
    zh: '未签名，Windows 可能显示安全提示',
    'zh-TW': '未簽署，Windows 可能顯示安全提示',
    en: 'Unsigned. Windows may show a security warning.',
  }[locale];
  return {zh: '未签名', 'zh-TW': '未簽署', en: 'Unsigned'}[locale];
}

export interface Media {
  bundled: boolean;
  version: string;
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

export function previousEditionCatalog(release: ReleaseMetadata): Catalog | undefined {
  if (!release.editions) return installerCatalog(release, previous);
}
