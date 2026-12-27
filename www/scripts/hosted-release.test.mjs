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
