import assert from 'node:assert/strict';

// Compare rendered content with the resolved release, independently of guide generation.
export function verifyLinuxGuide(catalog, downloads, guide, search) {
  const modes = ['lite', 'full'].filter(mode => catalog?.packages.Linux?.[mode]);
  const sections = [...guide.matchAll(/<section data-linux-install="([^"]+)">([\s\S]*?)<\/section>/g)];
  const cards = [...downloads.matchAll(/<article data-machine="Linux" data-edition="([^"]+)"[^>]*>([\s\S]*?)<\/article>/g)];
  assert.deepEqual(sections.map(m => m[1]), modes, 'Linux guide editions');
  assert.deepEqual(cards.map(m => m[1]).sort(), [...modes].sort(), 'Linux download editions');
  const commands = [];
  for (const mode of modes) {
    const media = catalog.packages.Linux[mode];
    const card = cards.find(m => m[1] === mode)[2];
    const url = card.match(/href="([^"]+\.deb)"/)?.[1];
    assert.equal(url, media.url, mode + ' Linux download URL');
    const cmd = 'sudo apt install ./' + url.split('/').at(-1);
    commands.push(cmd);
    const body = sections.find(m => m[1] === mode)[2];
    assert.ok(body.includes('<code>' + cmd + '</code>'), mode + ' Linux install command');
    const label = (mode === 'lite' ? '轻量版' : '完整版') + ' · ' +
      (media.unsigned ? '未签名' : '已签名（Ed25519）');
    assert.ok(body.includes(label) && search.includes(label), mode + ' Linux signature label');
    assert.equal(card.includes('未签名'), media.unsigned, mode + ' unsigned notice');
    assert.equal(card.includes('href="' + url + '.sig"'), !media.unsigned, mode + ' detached signature');
    assert.equal(card.includes('ccbox-linux.pem'), !media.unsigned, mode + ' public key');
  }
  for (const text of [guide, search]) {
    assert.deepEqual(text.match(/sudo apt install \.\/[^\s<]+/g) ?? [], commands, 'Linux guide and search must match downloads');
    if (modes.length) assert.ok(text.includes('CCBox ' + catalog.version + ' ·'), 'Linux guide release');
  }
}
