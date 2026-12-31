// Verify the entire extracted payload, including locations outside the
// normal resources directory. Never follow links out of a package.
import { readdir, open } from "node:fs/promises";
import { join, relative, resolve, sep } from "node:path";
import { pathToFileURL } from "node:url";

async function* walk(directory) {
  for (const entry of await readdir(directory, {withFileTypes:true})) {
    if (entry.isDirectory()) yield* walk(join(directory, entry.name));
    else yield entry;
  }
}

export async function verifyPackageMedia(root, resources, arch, mode) {
  if (!mode || mode === "legacy") return;
  if (!["lite", "full", "update"].includes(mode) || !["amd64", "arm64"].includes(arch)) throw Error("Invalid package mode or architecture");
  const expected = join(resources, "base-images", "ccbox-base-debian13-" + arch + ".qcow2").split(sep).join("/");
  let found = false;
  for await (const item of walk(root)) {
    const file = join(item.parentPath, item.name);
    const name = relative(root, file).split(sep).join("/");
    const disk = /\.(?:qcow2?|vhdx?|vmdk|vdi)$/i.test(item.name);
    if (!item.isFile()) {
      if (disk) throw Error("Linked package image: " + name);
      continue;
    }
    const handle = await open(file, "r");
    const magic = Buffer.alloc(4);
    try { await handle.read(magic, 0, 4, 0); } finally { await handle.close(); }
    const qcow = magic.readUInt32BE() === 0x514649fb;
    if (!disk && !qcow) continue;
    if (mode === "update" || name !== expected || found || !qcow) throw Error("Unexpected package image: " + name);
    found = true;
  }
  if (mode !== "update" && !found) throw Error("Missing package image: " + expected);
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url)
  await verifyPackageMedia(...process.argv.slice(2), process.env.CCBOX_PACKAGE_MODE);
