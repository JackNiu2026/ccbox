import { installerCatalog } from '../src/lib/edition-routes.mjs';
import { linuxGuide } from '../src/lib/linux-guide.mjs';
import { verifyLinuxGuide } from './verify-linux-guide.mjs';
import { readFileSync } from "node:fs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { assemble, checkReadmes } from "./hosted-release.mjs";
const source = JSON.parse(readFileSync(new URL("../src/data/release.json",import.meta.url),"utf8"));

test("published downloads and notifications advance independently",()=>{
  const {catalog,updates} = assemble(source);
  assert.equal(catalog[0].assets.length,5);
  for (const [platform,name] of Object.entries(source.hosted)) {
    const version = source.channelVersions[platform];
    const files = updates.flatMap(r=>r.assets).filter(a=>a.name.endsWith(name.split(source.version)[1]));
    assert.deepEqual(files.map(a=>a.name),[name.replace(source.version,version)]);
  }
  checkReadmes(source);
});
test("reject missing, duplicate or unsafe metadata before staging",()=>{
  for (const edit of [d=>d.updateAssets.pop(),d=>d.updateAssets.push(d.updateAssets[0]),
    d=>d.updateAssets[0].manual=false,d=>d.updateAssets[1].size=0,d=>d.updateAssets[2].digest="",
    d=>d.updateAssets[3].browser_download_url+="?untrusted",d=>d.channelVersions.Windows="0.0.0"]) {
    const data=structuredClone(source);
    edit(data);
    assert.throws(()=>assemble(data));
  }
});

test("manual links follow the advertised editions even when the updater version differs", () => {
  const editions = JSON.parse(readFileSync(new URL("../src/data/editions.json",import.meta.url),"utf8"));
  checkReadmes({...source,version:"0.0.1"},editions);
  for (const pair of Object.values(editions.packages)) {
    for (const file of Object.values(pair)) {
      if (file) file.path = file.path.replace(editions.version, "99.99.99");
    }
  }
  editions.version = "99.99.99";
  assert.throws(()=>checkReadmes(source,editions),/README.md missing/);
});

test('Linux guide follows upgraded filenames and signing changes, rejecting stale output', () => {
  const pkg = path => ({path, size: 123, sha256: 'a'.repeat(64), unsigned: path.includes('unsigned')});
  const linux = { lite: pkg('lite/CCBox-9.8.7-linux-amd64.deb'), full: pkg('full/CCBox-9.8.7-full-unsigned-linux-amd64.deb') };
  const marker = '<div id="linux-install-commands"></div>';
  const render = () => {
    const catalog = installerCatalog({hosted:{}}, {version:'9.8.7', packages:{Linux: linux}});
    const html = linuxGuide(marker,catalog,true);
    const search = linuxGuide(marker,catalog,false);
    const downloads = Object.entries(linux).filter(([mode]) => mode === 'lite').map(([mode,file])=>{
      const url = 'https://ccbox.org/downloads/9.8.7/' + file.path;
      return '<article data-machine="Linux" data-edition="'+mode+'"><a href="'+url+'"></a>' +
        (file.unsigned ? '未签名' : '<a href="'+url+'.sig"></a>ccbox-linux.pem') + '</article>';
    }).join('');
    verifyLinuxGuide(catalog,downloads,html,search);
    return {catalog,downloads,html,search};
  };
  const {catalog,downloads,html,search} = render();
  assert.doesNotMatch(html+search,/full-unsigned|轻量版|完整版/);
  assert.match(html,/CCBox-9\.8\.7-linux-amd64\.deb/);
  assert.throws(()=>verifyLinuxGuide(catalog,downloads,html.replace('9.8.7-linux','1.2.7-linux'),search));
  assert.throws(()=>verifyLinuxGuide(catalog,downloads.replace('9.8.7-linux','1.2.7-linux'),html,search));
  assert.throws(()=>verifyLinuxGuide(catalog,downloads,html,search.replace('9.8.7-linux','1.2.7-linux')));
  linux.full = pkg('full/CCBox-9.8.7-linux-amd64.deb');
  assert.doesNotMatch(render().html,/未签名|full-unsigned/);
  delete linux.full;
  assert.doesNotMatch(render().html,/完整版/);
  delete linux.lite;
  assert.doesNotMatch(render().html,/sudo apt install/);
});
