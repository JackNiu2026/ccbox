// Stable updater assets stay in the version root. Manual editions are scoped
// by mode, including the Linux basename covered by the detached signature.
const machines = {
  windows: ['Windows', 'windows-amd64-setup.exe'],
  macos: ['macOS', 'macos-arm64.dmg', 'macOS-AppleSilicon-MacSign.zip'],
  'macos-intel': ['macOS Intel', 'macos-amd64.dmg', 'macOS-Intel-MacSign.zip'],
  linux: ['Linux', 'linux-amd64.deb'],
};

export function installerCatalog(release, hosted) {
  if (!release.editions && !release.hosted) return undefined;
  const staged = Boolean(release.editions);
  const version = staged ? release.version : hosted.version;
  if (!/^\d+\.\d+\.\d+$/.test(version)) throw Error('Invalid edition version');
  /** @type {Record<string, Record<'full' | 'lite', import('./edition-catalog').Media | null>>} */
  const packages = {};
  for (const [key, [machine, suffix, zip]] of Object.entries(machines)) {
    const pair = packages[machine] = { full: null, lite: null };
    for (const mode of ['full', 'lite']) {
      const entry = staged ? release.editions[mode]?.[key] : hosted.packages[machine]?.[mode];
      if (!entry) continue;
      const prefix = '/downloads/' + version + '/';
      const path = staged ? entry.downloadURL?.slice(prefix.length) : entry.path;
      const expected = mode + '/CCBox-' + version + '-';
      const intelPreview = !staged && key === 'macos-intel' && mode === 'lite' &&
        entry.unsigned === true && path === expected + 'macos-amd64-unsigned.dmg';
      const manualFull = !staged && mode === 'full' && entry.unsigned === true;
      const installer = expected + (manualFull ? 'full-unsigned-' : '') + suffix;
      if ((staged && entry.downloadURL !== prefix + path) ||
          (path !== installer && !intelPreview && !(zip && entry.unsigned === true && path === expected + zip)) ||
          !Number.isSafeInteger(entry.size) || entry.size <= 0 || !/^[a-f0-9]{64}$/.test(entry.sha256)) {
        throw Error('Invalid ' + mode + ' installer for ' + machine);
      }
      pair[mode] = { path, size: entry.size, sha256: entry.sha256, unsigned: entry.unsigned === true,
        url: (staged ? '' : 'https://ccbox.org') + prefix + path };
    }
  }
  return { version, packages };
}

// Keep old package paths valid for clients and historical checksums.
// Only the online installer is offered for each supported architecture.
export function publicInstallerCatalog(release, hosted) {
  const catalog = installerCatalog(release, hosted);
  if (catalog) for (const entry of Object.values(catalog.packages)) entry.full = null;
  return catalog;
}
