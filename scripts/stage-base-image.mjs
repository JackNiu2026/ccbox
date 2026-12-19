// Optional local payload. A build can also pin a CDN-only release.
import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import { copyFile, mkdir, lstat } from "node:fs/promises";
import { join } from "node:path";

const [destination,arch] = process.argv.slice(2);
const source = process.env.CCBOX_BASE_IMAGE_FILE;
const pin = process.env.CCBOX_BASE_IMAGE_SHA512;
if (source || pin) {
  if (!/^[a-f0-9]{128}$/.test(pin || "") || !["amd64","arm64"].includes(arch))
    throw Error("Expected an architecture-specific SHA-512 image pin");
  if (source) {
    if (!(await lstat(source)).isFile()) throw Error("Expected a regular disk image");
    const dir = join(destination,"base-images");
    const target = join(dir,"ccbox-base-debian13-"+arch+".qcow2");
    await mkdir(dir,{recursive:true});
    await copyFile(source,target);
    const hash = createHash("sha512");
    for await (const data of createReadStream(target)) hash.update(data);
    if (hash.digest("hex") !== pin) throw Error("CCBox base image digest mismatch");
  }
}
