import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { constants, createReadStream, createWriteStream } from "node:fs";
import { pipeline } from "node:stream/promises";
import { chmod, copyFile, mkdir, mkdtemp, lstat, rename, rm } from "node:fs/promises";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const [destination, arch] = process.argv.slice(2);
let source = process.env.CCBOX_BASE_IMAGE_FILE;
let pin = process.env.CCBOX_BASE_IMAGE_SHA512;
const mode = process.env.CCBOX_PACKAGE_MODE || "legacy";
const dir = join(destination,"base-images");
const inspect = file => lstat(file).catch(e => { if (e.code !== "ENOENT") throw e; });
if (!["legacy","full","update","lite"].includes(mode)) throw Error("Unknown CCBox package mode");
if (mode === "update" && (source || pin || await inspect(dir)))
  throw Error("Updates must not contain a VM disk or download pin");
let url, cached;
if (mode === "lite") {
  if (source || pin) throw Error("First installation requires the bundled Debian template");
  if (await inspect(dir)) throw Error("First-install image directory already exists");
  if (!["amd64", "arm64"].includes(arch)) throw Error("Unsupported Debian architecture");
  const template = fileURLToPath(new URL("../third_party/lima/templates/_images/debian-13.yaml", import.meta.url));
  const env = { ...process.env };
  delete env.GOOS;
  delete env.GOARCH;
  const plan = JSON.parse(execFileSync("go", ["run", "./scripts/debian-image-pin.go", arch, template], { env }));
  url = plan.url;
  if (!/^https:\/\/cloud\.debian\.org\/images\/cloud\/trixie\/[\w.-]+\/debian-13-genericcloud-(amd64|arm64)-[\w.-]+\.qcow2$/.test(url) ||
      !basename(url).startsWith("debian-13-genericcloud-" + arch + "-") || !plan.digest.startsWith("sha512:"))
    throw Error("Unexpected Debian image for " + arch);
  pin = plan.digest.slice(7);
  cached = join(process.env.CCBOX_DEBIAN_CACHE || "_output/cache/debian", "sha512-" + pin + ".qcow2");
  source = process.env.CCBOX_DEBIAN_IMAGE || (await inspect(cached) ? cached : undefined);
}
const name = `ccbox-base-debian13-${arch}.qcow2`;
if (mode === "full" && (!source || basename(source) !== name)) throw Error(`Full install requires ${name}`);
if (source || pin) {
  if (!/^[a-f0-9]{128}$/.test(pin || "") || !["amd64","arm64"].includes(arch))
    throw Error("Expected an architecture-specific SHA-512 image pin");
  if (source || url) {
    if (source && !(await lstat(source)).isFile()) throw Error("Expected a regular disk image");
    await mkdir(destination,{recursive:true});
    const staging = await mkdtemp(join(destination, ".base-images-"));
    const stage = join(staging, name);
    try {
      if (source) await copyFile(source,stage);
      else {
        const response = await fetch(url, {signal: AbortSignal.timeout(600000)});
        if (!response.ok || !response.body) throw Error("Debian image fetch failed: " + response.status);
        await pipeline(response.body, createWriteStream(stage,{flags:"wx"}));
      }
      const hash = createHash("sha512");
      let header;
      for await (const data of createReadStream(stage)) {
        header ??= data;
        hash.update(data);
      }
      if (hash.digest("hex") !== pin) throw Error("CCBox base image digest mismatch");
      if ((mode === "full" || mode === "lite") && (!header || header.length < 104 || header.readUInt32BE() !== 0x514649fb ||
           ![2,3].includes(header.readUInt32BE(4)) || header.readBigUInt64BE(8) !== 0n))
        throw Error("Expected a standalone QCOW2 disk");
      if (cached && source !== cached) {
        await mkdir(dirname(cached),{recursive:true});
        await copyFile(stage,cached,constants.COPYFILE_EXCL).catch(e => { if (e.code !== "EEXIST") throw e; });
      }
      // mkdtemp is owner-only and copyFile inherits the source permissions.
      // The installed application may be used by a different account.
      if (process.platform !== "win32" && (mode === "lite" || mode === "full")) {
        await chmod(stage, 0o644);
        await chmod(staging, 0o755);
      }
      if (await inspect(dir)) throw Error("Image directory already exists");
      await rename(staging,dir);
    } finally { await rm(staging,{recursive:true,force:true}); }
  }
}
