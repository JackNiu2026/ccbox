// The same resolved catalog drives the download cards, HTML guide and search.
const marker = '<div id="linux-install-commands"></div>';

/** @param {string} text
 * @param {ReturnType<typeof import('./edition-catalog').editionCatalog>} catalog
 * @param {boolean} html
 */
export function linuxGuide(text, catalog, html) {
  if (!text.includes(marker)) return text;
  const rows = [];
  for (const mode of /** @type {const} */ (['lite','full'])) {
    const media = catalog?.packages.Linux?.[mode];
    if (!media) continue;
    const file = media.path.split('/').at(-1);
    // Only literal package basenames may enter the shell example.
    if (!file || !/^CCBox-[a-zA-Z0-9.-]+\.deb$/.test(file)) throw Error('Invalid Linux package name');
    const command = 'sudo apt install ./' + file;
    const title = (mode === 'lite' ? '轻量版' : '完整版') + ' · ' +
      (media.unsigned ? '未签名' : '已签名（Ed25519）');
    const note = media.unsigned
      ? '核对 SHA-256。若需要验证发布者签名，请选择已签名的版本。'
      : '核对 SHA-256 和公钥指纹，再用下载页提供的公钥验证同名 .sig 签名。';
    rows.push(html
      ? '<section data-linux-install="' + mode + '"><p><strong>' + title + '</strong></p><p>' + note +
        '</p><pre><code>' + command + '</code></pre></section>'
      : [title,note,command].join('\n'));
  }
  const intro = rows.length
    ? 'CCBox ' + catalog?.version + ' · 在下载目录打开终端，核验安装包后，只执行与所下载版本对应的一条命令。'
    : '当前下载清单暂无 Linux 分版安装包，请查看下载中心的最新说明。';
  return text.replace(marker, (html ? '<p>' + intro + '</p>' : intro + '\n') + rows.join('\n'));
}
