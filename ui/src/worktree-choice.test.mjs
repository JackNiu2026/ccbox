import test from "node:test";
import assert from "node:assert/strict";
import { worktreeChoice, accountBrowserChoice } from "./terminal-menu-state.mjs";

test("only explicit shift selection requests a new Claude worktree", () => {
  assert.deepEqual(worktreeChoice("claude", true), {worktree:""});
  for (const [kind, shift] of [["shell",true],["claude-login",true],["claude",false],["claude",undefined]]) {
    assert.deepEqual(worktreeChoice(kind, shift), {});
  }
});

test("saved browser requires an explicit existing login", () => {
  assert.deepEqual(accountBrowserChoice("claude-login","known",true), {account_browser:true});
  for (const args of [["claude-login","known"],["claude-login","",true],["claude","known",true],["shell","known",true]]) {
    assert.deepEqual(accountBrowserChoice(...args), {});
  }
});
