import test from "node:test";
import assert from "node:assert/strict";
import {healthSummary, remainingDays, maskedAccount} from "./service-state.mjs";
test("service notices use the account term rather than the shorter device grant",()=>{
  assert.equal(remainingDays({state:"active",expires:2,account:"u",account_expires:86401},0),2);
  assert.equal(remainingDays({state:"active",expires:10},10001),0);
  assert.equal(remainingDays({state:"disabled"}),null);
});
test("summary excludes probe content, email, exit and identifiers",()=>{
  const state=healthSummary({vm_running:true,safety:{gate:{mode:"open",until:"2020-01-01T00:00:00Z"},exit_ip:"secret",
    report:{checks:[{critical:true,state:"failed",evidence:"secret",id:"secret"}]}}});
  assert.equal(state.lastReport.failed,1);
  assert.equal(state.gate, "closed");
  assert.ok(!JSON.stringify(state).includes("secret"));
  assert.equal(maskedAccount("a@example.org",true),"a***@***");
});
