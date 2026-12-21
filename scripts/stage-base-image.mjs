// Legacy builds may pin a CDN release. New full packages are local only.
import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import { copyFile, mkdir, lstat, rename, rm } from "node:fs/promises";
import { basename, join } from "node:path";

const [destination,arch] = process.argv.slice(2);
const source = process.env.CCBOX_BASE_IMAGE_FILE;
const pin = process.env.CCBOX_BASE_IMAGE_SHA512;
const mode = process.env.CCBOX_PACKAGE_MODE || "legacy";
const dir = join(destination,"base-images");
if (!["legacy","full","update","lite"].includes(mode)) throw Error("Unknown CCBox package mode");
if (mode === "update" || mode === "lite") {
  const stale = await lstat(dir).catch(e => { if (e.code !== "ENOENT") throw e; });
  if (source || pin || stale) throw Error("Updates must not contain a VM disk or download pin");
}
const name = `ccbox-base-debian13-${arch}.qcow2`;
if (mode === "full" && (!source || basename(source) !== name)) throw Error(`Full install requires ${name}`);
if (source || pin) {
  if (!/^[a-f0-9]{128}$/.test(pin || "") || !["amd64","arm64"].includes(arch))
    throw Error("Expected an architecture-specific SHA-512 image pin");
  if (source) {
    if (!(await lstat(source)).isFile()) throw Error("Expected a regular disk image");
    await mkdir(dir,{recursive:true});
    if (!(await lstat(dir)).isDirectory()) throw Error("Invalid image directory");
    const target = join(dir,name);
    const stage = target + "." + process.pid + ".part";
    try {
      await copyFile(source,stage);
      const hash = createHash("sha512");
      let header;
      for await (const data of createReadStream(stage)) {
        header ??= data;
        hash.update(data);
      }
      if (hash.digest("hex") !== pin) throw Error("CCBox base image digest mismatch");
      if (mode === "full" && (!header || header.length < 104 || header.readUInt32BE() !== 0x514649fb ||
           ![2,3].includes(header.readUInt32BE(4)) || header.readBigUInt64BE(8) !== 0n))
        throw Error("Expected a standalone QCOW2 disk");
      await rename(stage,target);
    } finally { await rm(stage,{force:true}); }
  }
}
