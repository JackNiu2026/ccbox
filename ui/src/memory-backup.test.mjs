import test from "node:test";
import assert from "node:assert/strict";
import { conversationText, memoryAvailable } from "./memory-backup.mjs";

test("only the local VM can display memory controls", () => {
  const local = { local_vm_storage: true, guest_system: "debian" };
  assert.equal(memoryAvailable(local, false), true);
  assert.equal(memoryAvailable(local, true), false);
  assert.equal(memoryAvailable(null, false), false);
  assert.equal(memoryAvailable({ ...local, guest_system: "windows-remote" }, false), false);
  assert.equal(memoryAvailable({ ...local, local_vm_storage: false }, false), false);
});

test("display uses text blocks without tool results or unrelated branches", () => {
  const raw = [
    { type: "user", message: { content: "before" } },
    { type: "assistant", message: { content: [{ type: "text", text: "after" }, { type: "thinking", text: "hidden" }] } },
    { type: "user", message: { content: [{ type: "tool_result", content: "secret" }] } },
    { type: "assistant", isSidechain: true, message: { content: "side" } },
  ].map(r => JSON.stringify(r)).join("\n");
  assert.equal(conversationText(raw + "\n{", "User", "Claude"), "User\nbefore\n\nClaude\nafter");
});

test("display does not clip long sessions to the active workbench window", () => {
  const rows = Array.from({length: 600}, (_, i) => JSON.stringify({type: i % 2 ? "assistant" : "user", message: {content: String(i)}}));
  const text = conversationText(rows.join("\n"), "User", "Claude");
  assert.ok(text.startsWith("User\n0\n"));
  assert.ok(text.endsWith("Claude\n599"));
  assert.equal(text.split("\n\n").length, 600);
});
