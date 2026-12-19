import test from "node:test";
import assert from "node:assert/strict";
import { assistTarget, assistTerminals, needsApproval } from "./browser-assist.mjs";

test("only a live opted-in Claude session and visible ordinary document can participate", () => {
  const tab = { kind:"web", id:"current", document:"d", url:"https://example.org/" };
  assert.equal(assistTarget(tab, "current"), true);
  assert.equal(assistTarget(tab, "other"), false);
  for (const change of [{ login:true }, { incognito:true }, { kind:"editor" }, { blocked:true }, { document:"" }, { url:"chrome://settings" }, {url:"https://example.org/login"}])
    assert.equal(assistTarget({ ...tab, ...change }, "current"), false);
  const terminal = { terminalKind:"claude", kind:"terminal", browser_assist:true, sessionId:"t" };
  assert.deepEqual(assistTerminals([tab, terminal, { ...terminal, closed:true }, { ...terminal, browser_assist:false }, { ...terminal, terminalKind:"shell" }]), [terminal]);
});
test("missing or unknown confirmation metadata never permits an active action", () => {
  for (const op of ["click","upload","screenshot","open","download","type","save","select","back","unknown"])
    assert.equal(needsApproval({ task:{op}, confirm:false }), true);
  assert.equal(needsApproval({ task:{op:"snapshot"} }), true);
  assert.equal(needsApproval({ task:{op:"snapshot"}, confirm:false }), false);
});
