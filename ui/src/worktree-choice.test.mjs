import test from "node:test";
import assert from "node:assert/strict";
import { worktreeChoice } from "./terminal-menu-state.mjs";

test("only explicit shift selection requests a new Claude worktree", () => {
  assert.deepEqual(worktreeChoice("claude", true), {worktree:""});
  for (const [kind, shift] of [["shell",true],["claude-login",true],["claude",false],["claude",undefined]]) {
    assert.deepEqual(worktreeChoice(kind, shift), {});
  }
});
