// Exercise a production UI build against the isolated API fixtures. Always
// use loopback on an ephemeral port, never the user's installed controller.
import { preview } from "vite";
import { resolve } from "node:path";
import { access } from "node:fs/promises";

const repo = resolve(import.meta.dirname, "../..");
const outDir = resolve(repo, "internal/workbench/web");
await access(resolve(outDir, "build-integrity.json"));
const suites = [
  "ccbox-startup-stages", "ccbox-connection", "initialization", "account", "account-remember",
  "claude-accounts", "cli-session-management", "ccbox-proxy-batch", "sidebar-session-layout",
  "sidebar-session-running", "sidebar-session-error", "terminal-notifications",
  "terminal-reconnect", "desktop-idle", "desktop-memory",
];
const server = await preview({
  root: resolve(repo, "ui"), configFile: false, build: {outDir},
  preview: {host: "127.0.0.1", port: 0, strictPort: true, open: false},
});
try {
  process.env.CAGE_UI_URL = "http://127.0.0.1:" + server.httpServer.address().port;
  for (const suite of suites) {
    process.env.CAGE_TEST_CAPTURE = resolve(repo, "_output/ui-smoke", suite);
    console.log("Running", suite);
    await import("./" + suite + "-smoke.mjs");
  }
  console.log("Passed", suites.length, "isolated workbench smoke suites");
} finally {
  await server.close();
}
