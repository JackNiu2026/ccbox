import test from "node:test";
import assert from "node:assert/strict";
import { terminalOutput } from "./terminal-output.mjs";

test("slow renderer detaches once without waiting for a socket close", () => {
  const callbacks=[];
  let dropped=0, parsed=0;
  const send=terminalOutput({write:(_,done)=>callbacks.push(done)},()=>dropped++,8);
  const bytes=new Uint8Array(4);
  send(bytes,()=>parsed++);
  send(bytes);
  callbacks[0]();
  send(bytes);
  assert.equal(dropped,0);
  send(bytes);
  send(bytes);
  assert.equal(dropped,1);
  assert.equal(parsed,1);
  assert.equal(callbacks.length,3);
});
