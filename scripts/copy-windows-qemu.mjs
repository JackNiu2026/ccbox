// Offline input for build-windows.ps1. Pin the complete 1.3.0 Windows
// runtime, including original firmware, data, notices and DLLs.
import { createHash } from "node:crypto";
import { lstatSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";

const [source, target] = process.argv.slice(2);
const { qemu } = JSON.parse(readFileSync(new URL("../packaging/windows/dependencies.json", import.meta.url)));
const expected = "f8bbc35b169a322aa8e78cccf2e1df7cf9a62f2696c302add9620b95e4692840";
if (!source || !target || qemu.file !== "qemu-w64-setup-20260811.exe" || qemu.hash !== "5bcf9eed634e8575a37b74f445af41a2fe4106da512d0c30c368301d4c105037fdfab40a5287367a28a957624cddebbc8c07e16c88ab6634f554cdf3d16bf543") {
  throw Error("No verified offline QEMU runtime for the selected dependency");
}
function list(dir, prefix = "") {
  if (!lstatSync(dir).isDirectory()) throw Error("Expected a regular runtime directory");
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const name = prefix + entry.name;
    if (entry.isFile()) return [name];
    if (entry.isDirectory()) return list(join(dir, entry.name), name + "/");
    throw Error("Unexpected link or special file in QEMU runtime");
  });
}
const files = list(source).sort();
if (files.length !== 3213) throw Error("Incomplete or unexpected QEMU runtime");
const digest = createHash("sha256");
mkdirSync(target);
for (const name of files) {
  const data = readFileSync(join(source, name));
  const dest = join(target, name);
  mkdirSync(dirname(dest), { recursive: true });
  writeFileSync(dest, data, { flag: "wx" });
  digest.update(name + " " + createHash("sha256").update(data).digest("hex") + "\n");
}
if (digest.digest("hex") !== expected) throw Error("QEMU runtime differs from the verified CCBox distribution");
