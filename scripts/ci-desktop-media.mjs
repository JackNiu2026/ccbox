import {appendFileSync, createReadStream, lstatSync} from "node:fs";
import {createHash} from "node:crypto";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

export function selectMedia(arch, choice) {
  if (arch !== "amd64" && arch !== "arm64") throw Error("Unknown architecture");
  if (choice === "lite") return {mode:"lite"};
  if (!choice) return {mode: "update"};
  const parts = /^([1-9][0-9]{0,19}):([a-f0-9]{128}):([a-f0-9]{128})$/.exec(choice);
  if (!parts || parts[0] !== choice || parts[2] === parts[3]) throw Error("Expected run:sha512-amd64:sha512-arm64");
  return {mode:"full", run:parts[1], pin:parts[arch==="amd64"?2:3],
    image:resolve("_output/verified-media", `ccbox-base-debian13-${arch}.qcow2`)};
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const selection = selectMedia(process.env.CCBOX_ARCH, process.env.CCBOX_MEDIA);
  if (process.argv[2] === "--verify") {
    if (!lstatSync(selection.image).isFile()) throw Error("Expected a regular disk image");
    const hash = createHash("sha512");
    for await (const chunk of createReadStream(selection.image)) hash.update(chunk);
    if (hash.digest("hex") !== selection.pin) throw Error("Downloaded image differs from the reviewed pin");
  } else {
    for (const [key,value] of Object.entries(selection)) {
      if (/[\r\n]/.test(value)) throw Error("Invalid output");
      appendFileSync(process.env.GITHUB_OUTPUT, `${key}=${value}\n`);
    }
  }
}
