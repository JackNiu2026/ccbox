import assert from "node:assert/strict";
import {
  mkdtemp,
  mkdir,
  writeFile,
  symlink,
  access,
  rm,
} from "node:fs/promises";
import { once } from "node:events";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { execFileSync, spawn } from "node:child_process";
import { cleanupApps } from "./cleanup-apps.mjs";

const cageID = "org.ccbox.desktop";
test("cleanup preserves a Cage executable still in use", { skip: process.platform !== "darwin" }, async () => {
  const directory = await mkdtemp(path.join(os.tmpdir(), "cage-cleanup-running-"));
  let child, exited;
  try {
    const latest = await app(path.join(directory, "new.app"));
    const running = await app(path.join(directory, "running.app"));
    const executable = path.join(running, "Contents/MacOS/Cage");
    child = spawn(executable, [], { stdio: ["ignore", "pipe", "ignore"] });
    // Subscribe before awaiting readiness. A process killed by a signal
    // retains a null exitCode and will never emit a second exit event.
    exited = once(child, "exit");
    const ready = await Promise.race([
      once(child.stdout, "data").then(([chunk]) => chunk.toString()),
      exited.then(([code, signal]) => "exited: " + (signal || code)),
    ]);
    assert.equal(ready, "1", "the temporary app must actually be running");
    const skipped = [];
    assert.deepEqual(await cleanupApps({ keep: [latest], roots: [directory], onInUse: (bundle) => skipped.push(bundle) }), []);
    assert.deepEqual(skipped, [running]);
    await access(executable);
    assert.equal(child.kill("SIGTERM"), true);
    await exited;
    assert.deepEqual(await cleanupApps({ keep: [latest], roots: [directory] }), [running]);
  } finally {
    if (child?.pid && child.exitCode === null && child.signalCode === null) {
      child.kill("SIGKILL");
      await exited;
    }
    await rm(directory, { recursive: true, force: true });
  }
});
async function app(directory, id = cageID) {
  await mkdir(path.join(directory, "Contents/MacOS"), { recursive: true });
  await writeFile(
    path.join(directory, "Contents/Info.plist"),
    `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>${id}</string><key>CFBundleExecutable</key><string>Cage</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`,
  );
  // Use a native test binary instead of modifying the signature of an Apple system tool.
  execFileSync("/usr/bin/clang", ["-x", "c", "-", "-o", path.join(directory, "Contents/MacOS/Cage")], {
    input: '#include <unistd.h>\nint main(void) { write(1, "1", 1); sleep(60); return 0; }\n',
    timeout: 30000,
  });
  execFileSync('/usr/bin/codesign', ['--force', '--sign', '-', directory], { timeout: 15000 });
  return directory;
}

test('cleanup retains project files added to a previously signed app', { skip: process.platform !== 'darwin' }, async (t) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'cage-cleanup-modified-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const latest = await app(path.join(directory, 'new.app'));
  const modified = await app(path.join(directory, 'old.app'));
  const project = path.join(modified, 'Contents/my-project');
  await mkdir(project);
  await writeFile(path.join(project, 'work.txt'), 'user work');
  const retained = [];
  assert.deepEqual(await cleanupApps({ keep: [latest], roots: [directory], onModified: value => retained.push(value) }), []);
  assert.deepEqual(retained, [modified]);
  await access(path.join(project, 'work.txt'));
});

test(
  "cleanup removes old Cage copies while retaining replacement, foreign apps and linked directories",
  { skip: process.platform !== "darwin" },
  async (t) => {
    const directory = await mkdtemp(path.join(os.tmpdir(), "cage-cleanup-"));
    t.after(() => rm(directory, { recursive: true, force: true }));
    const root = path.join(directory, "output"),
      outside = path.join(directory, "outside");
    const latest = await app(path.join(root, "Cage.app"));
    const old = await app(path.join(root, "qa backup", "previous-Cage.app"));
    const foreign = await app(path.join(root, "Other.app"), "example.other");
    const external = await app(path.join(outside, "Cage.app"));
    await symlink(outside, path.join(root, "linked-backup"));
    assert.deepEqual(
      await cleanupApps({
        keep: [latest],
        roots: [root, path.join(directory, "missing")],
      }),
      [old],
    );
    await assert.rejects(access(old), { code: "ENOENT" });
    for (const preserved of [latest, foreign, external])
      await access(preserved);
  },
);

test(
  "cleanup refuses to delete anything without a valid Cage replacement",
  { skip: process.platform !== "darwin" },
  async (t) => {
    const directory = await mkdtemp(path.join(os.tmpdir(), "cage-cleanup-"));
    t.after(() => rm(directory, { recursive: true, force: true }));
    const old = await app(path.join(directory, "old.app"));
    const foreign = await app(
      path.join(directory, "Other.app"),
      "example.other",
    );
    await assert.rejects(cleanupApps({ keep: [], roots: [directory] }));
    await assert.rejects(cleanupApps({ keep: [foreign], roots: [directory] }));
    await access(old);
  },
);
