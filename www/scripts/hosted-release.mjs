// Build reviewable files only. Publishing a package must not opt a platform
// into in-place installation or advance the notification service by itself.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { publicInstallerCatalog as installerCatalog } from "../src/lib/edition-routes.mjs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import assert from "node:assert/strict";

const root = new URL("../../", import.meta.url);
const platforms = { macOS:"macos-arm64.dmg", "macOS Intel":"macos-amd64.dmg", Windows:"windows-amd64-setup.exe", Linux:"linux-amd64.deb" };
const url = (version, name) => "https://ccbox.org/downloads/" + version + "/" + name;
const stable = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
export function assemble(data) {
  const { version, updateAssets, hosted, previousChannels = [], channelVersions } = data;
  assert.match(version, stable);
  const catalog = [{ tag_name:"v"+version, assets:updateAssets }];
  const releases = [...catalog, ...previousChannels];
  const versions = releases.map(r => r.tag_name.slice(1));
  assert.equal(new Set(versions).size, versions.length);
  const updates = [];
  for (const [platform, suffix] of Object.entries(platforms)) {
    assert.equal(hosted[platform], "CCBox-"+version+"-"+suffix);
    assert.ok(versions.includes(channelVersions[platform]), "Missing channel for "+platform);
  }
  for (const [i, release] of releases.entries()) {
    const v = versions[i];
    assert.match(v,stable);
    assert.equal(release.tag_name,"v"+v);
    if (i) assert.ok(versions[i-1].localeCompare(v,"en",{numeric:true})>0);
    const expected = (platform) => "CCBox-"+v+"-"+platforms[platform];
    const required = Object.keys(platforms).filter(p => channelVersions[p] === v);
    const names = release.assets.map(a => a.name);
    assert.deepEqual([...names].sort(), [...(i ? required : Object.keys(platforms)).map(expected),"SHA256SUMS"].sort());
    for (const a of release.assets) {
      assert.equal(a.browser_download_url,url(v,a.name));
      assert.equal(a.state,"uploaded");
      assert.ok(Number.isSafeInteger(a.size) && a.size>0 && a.size<=2**31);
      if (a.name !== "SHA256SUMS") {
        assert.equal(a.manual,true,"In-place updates require separate signing approval");
        assert.match(a.digest,/^sha256:[a-f0-9]{64}$/);
      }
    }
    const wanted = new Set(required.map(expected));
    if (wanted.size) updates.push({tag_name:"v"+v,assets:release.assets.filter(a => wanted.has(a.name) || a.name === "SHA256SUMS")});
  }
  return {catalog,updates};
}
// README links describe the manual installer editions, independently of
// the stable updater feed. Validate every advertised build and checksum.
export function checkReadmes(data, editions = JSON.parse(readFileSync(new URL("www/src/data/editions.json",root),"utf8"))) {
  const catalog = installerCatalog(data, editions);
  const links = new Set();
  for (const [platform, pair] of Object.entries(catalog.packages)) {
    assert.ok(pair.lite || pair.full, "Missing installer for " + platform);
    for (const [mode, file] of Object.entries(pair)) {
      if (!file) continue;
      links.add(url(catalog.version,file.path));
      links.add(url(catalog.version,mode+"/SHA256SUMS"));
    }
  }
  for (const path of ["README.md","README.en.md","README.zh-TW.md"]) {
    const text = readFileSync(new URL(path,root),"utf8");
    for (const link of links) {
      assert.ok(text.includes("("+link+")"),path+" missing "+link);
    }
  }
}
if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  const data = JSON.parse(readFileSync(new URL("www/src/data/release.json",root),"utf8"));
  const feeds = assemble(data);
  checkReadmes(data);
  if (process.argv.length>2) {
    assert.equal(process.argv[2],"--emit");
    const dir = process.argv[3];
    mkdirSync(dir); // Never replace a deployment directory or existing channel.
    for (const [name, feed] of Object.entries(feeds))
      writeFileSync(join(dir,name+".json"),JSON.stringify(feed)+"\n",{flag:"wx"});
  }
  console.log("Verified manual installer links and independent updater feed for",data.version);
}
