import test from "node:test";
import assert from "node:assert/strict";
import { loginReturnTarget } from "./terminal-login-link.mjs";

test("a disappearing authorization tab restores only its live initiating terminal", () => {
  const pending = { page: "login", terminal: "terminal:t" };
  const tabs = [{id:pending.terminal,kind:"terminal"}];
  assert.equal(loginReturnTarget(pending,"login",[],tabs),pending.terminal);
  assert.equal(loginReturnTarget(pending,"login",[{id:"login"}],tabs),null);
  assert.equal(loginReturnTarget(pending,"other",[],tabs),null);
  assert.equal(loginReturnTarget(pending,"login",[],[]),null);
  assert.equal(loginReturnTarget(pending,"login",[],[{...tabs[0],closed:true}]),null);
});
