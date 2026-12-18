import releaseData from '../data/release.json';
import type { CCBoxLocale } from '../i18n/languages';

type PlatformRelease = { version: string; releaseURL?: string; downloadURL?: string };
type UpdateAsset = {
  name: string; size: number; browser_download_url: string; state: string; manual?: boolean; digest?: string;
};
export type ReleaseMetadata = PlatformRelease & {
  updateAssets?: UpdateAsset[];
  macosIntelDownloadURL?: string; windowsDownloadURL?: string; linuxDownloadURL?: string; androidDownloadURL?: string;
  macosPreview?: PlatformRelease; macosIntelPreview?: PlatformRelease; windowsPreview?: PlatformRelease; linuxPreview?: PlatformRelease; androidPreview?: PlatformRelease;
};
export type Platform = {
  name: string; icon: string; requirements: string; guideURL: string;
  downloadName?: string;
  publicKeyURL?: string; size?: number; digest?: string;
  format?: string; url?: string; version?: string; notes?: string; preview?: string; localBuild?: boolean; mobile?: boolean;
};

const staged = import.meta.glob<ReleaseMetadata>('../data/local-release.json', { eager: true, import: 'default' });
export const published: ReleaseMetadata = staged['../data/local-release.json'] ?? releaseData;

const previews = [published.macosPreview, published.macosIntelPreview, published.windowsPreview, published.linuxPreview, published.androidPreview];
for (const url of [published.releaseURL, published.downloadURL, published.macosIntelDownloadURL, published.windowsDownloadURL, published.linuxDownloadURL, published.androidDownloadURL, ...previews.flatMap(preview => [preview?.downloadURL, preview?.releaseURL])]) {
  if (url && (!/^\/downloads\/[\w./-]+$/.test(url) || url.split('/').some(part => part === '.' || part === '..'))) {
    throw new Error('CCBox release links must point to local downloads.');
  }
}

function previewLabels(locale: CCBoxLocale) {
  if (locale === 'zh') return ['预览版 · 未经 Apple 公证', '预览版', '预览版 · 调试签名'];
  if (locale === 'zh-TW') return ['預覽版 · 未經 Apple 公證', '預覽版', '預覽版 · 偵錯簽章'];
  return ['Preview · not Apple-notarized', 'Preview', 'Preview · debug-signed'];
}

function platformRelease(download: string | undefined, preview: PlatformRelease | undefined, label: string) {
  if (download) return { url: download, version: published.version, notes: published.releaseURL };
  return { url: preview?.downloadURL, version: preview?.version, notes: preview?.releaseURL, preview: preview?.downloadURL ? label : undefined };
}

export function platformsFor(locale: CCBoxLocale, unsignedLabel: string, base: string): Platform[] {
  const [unnotarized, preview, debug] = previewLabels(locale);
  const install = `${base}docs/installation/`;
  const mobile = `${base}docs/mobile/`;
  const intel = platformRelease(published.macosIntelDownloadURL, published.macosIntelPreview, unnotarized);
  const platforms: Platform[] = [
    { name: 'macOS', icon: 'apple', requirements: 'Apple Silicon · macOS 14+', format: '.dmg', ...platformRelease(published.downloadURL, published.macosPreview, unnotarized), guideURL: install },
    { name: 'macOS Intel', icon: 'apple', requirements: 'Intel · macOS 14+', format: '.dmg', ...intel, guideURL: install },
    { name: 'Windows', icon: 'windows', requirements: 'Windows 10 22H2 / 11 · x64', format: '.exe', ...platformRelease(published.windowsDownloadURL, published.windowsPreview, unsignedLabel), guideURL: install },
    { name: 'Linux', icon: 'linux', requirements: 'Debian 12 / Ubuntu 22.04 / 24.04 · x86_64', format: '.deb', ...platformRelease(published.linuxDownloadURL, published.linuxPreview, preview), guideURL: install },
    { name: 'Android', icon: 'android', requirements: 'Android 8.0+ · arm64', mobile: true, format: '.apk', ...platformRelease(published.androidDownloadURL, published.androidPreview, debug), guideURL: mobile },
    { name: 'iOS', icon: 'apple', requirements: 'iOS 17+ · Secure Enclave', mobile: true, localBuild: true, guideURL: mobile },
  ];
  // A standalone website build links to the existing official packages.
  // Staged releases always own their full list, even when a platform is missing.
  if (published === releaseData) {
    const hosted: Record<string, string> = releaseData.hosted;
    const statuses: Record<string, string> = releaseData.hostedStatus;
    const [notarizedManual, previewManual] = {
      zh: ['已公证 · 手动安装', '预览版 · 手动安装'],
      'zh-TW': ['已公證 · 手動安裝', '預覽版 · 手動安裝'],
      en: ['Notarized · manual install', 'Preview · manual install'],
    }[locale];
    const labels: Record<string, string> = { notarizedManual, previewManual, unnotarized };
    const prefix = `https://ccbox.org/downloads/${published.version}/`;
    for (const platform of platforms) {
      const filename = hosted[platform.name];
      if (!filename) continue;
      platform.url = prefix + filename;
      platform.version = published.version;
      platform.notes = prefix + 'release-notes.txt';
      platform.preview = labels[statuses[platform.name]];
      if (platform.name === 'Linux' && releaseData.hostedLinuxPublicKey) {
        platform.publicKeyURL = prefix + 'ccbox-linux.pem';
      }
    }
  }
  // Keep published asset URLs stable for installed updaters.
  for (const platform of platforms) {
    const asset = published.updateAssets?.find(a => a.name === platform.url?.split('/').pop());
    platform.size = asset?.size;
    if (asset?.digest?.match(/^sha256:[a-f0-9]{64}$/)) platform.digest = asset.digest.slice(7);
    if (!platform.url || !platform.version || platform.format !== '.dmg') continue;
    const chip = platform.name === 'macOS Intel' ? 'Intel' : 'AppleSilicon';
    platform.downloadName = `CCBox-${platform.version}-macOS-${chip}.dmg`;
  }
  return platforms.filter(platform => platform.name !== 'macOS Intel' || platform.url);
}
