import { mkdir, mkdtemp } from "node:fs/promises";
import { join, resolve } from "node:path";

// Resolve from this module even when a smoke test runs from another drive.
export function smokeOutput(name) {
  return resolve(import.meta.dirname, "../../_output/ui-smoke", name);
}

export async function smokeProfile(prefix) {
  const base = process.env.CCBOX_QA_TMP || resolve(import.meta.dirname, "../../tmp/q");
  await mkdir(base, { recursive: true });
  return mkdtemp(join(base, prefix));
}

// Historical reports are immutable inputs unless the caller selects an output.
export async function smokeCaptureDirectory(name) {
  if (process.env.CAGE_TEST_CAPTURE) {
    const directory = resolve(process.env.CAGE_TEST_CAPTURE);
    await mkdir(directory, { recursive: true });
    return directory;
  }
  const base = smokeOutput(".");
  await mkdir(base, { recursive: true });
  return mkdtemp(join(base, "cage-" + name + "-"));
}
