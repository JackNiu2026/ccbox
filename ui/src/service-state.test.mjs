import test from "node:test";
import assert from "node:assert/strict";
import {healthSummary, remainingDays, maskedAccount, renewalThreshold, claimRenewalReminder} from "./service-state.mjs";
test("all paid terms use the final three days of the full term", () => {
  const day = 86400;
  const view = {state:"active", expires:7*day};
  for (const term of [view, {...view,account:"lin",account_expires:30*day}]) {
    const end = (term.account_expires || term.expires) * 1000;
    for (const days of [7,4,3,2,1,0]) {
      assert.equal(renewalThreshold(term,end-days*day*1000),days<=3 ? days : 0);
    }
    assert.equal(renewalThreshold(term,end-3*day*1000-1),0);
    assert.equal(renewalThreshold(term,end-1),1);
    assert.equal(renewalThreshold(term,end+1),0);
  }
  assert.equal(renewalThreshold({...view,state:"trial"}, 6*day*1000),0);
});
test("only one display per local day and countdown, even after reopening", () => {
  const at = (day, hour) => new Date(2026,11,day,hour).getTime();
  const view = {state:"active",expires:at(25,12)/1000};
  const saved = new Map();
  const host = {localStorage:{getItem:key=>saved.get(key),setItem:(key,value)=>saved.set(key,value)}};
  const claim = (day,hour) => claimRenewalReminder(view,at(day,hour),host);
  assert.equal(claim(22,11),false);
  assert.equal(claim(22,12),true);
  assert.equal(claim(22,13),false);
  assert.equal(claim(23,10),false);
  assert.equal(claim(23,12),true);
  assert.equal(claim(24,12),true);
  assert.equal(claim(25,11),false);
  assert.equal(claim(25,12),false);
  view.expires = at(31,12)/1000;
  assert.equal(claim(25,13),false);
  assert.equal(claim(28,12),true);
});
test("a late launch cannot trigger two reminders across a same-day boundary", () => {
  const at = (day, hour) => new Date(2026,11,day,hour).getTime();
  const view = {state:"active",expires:at(29,14)/1000};
  const saved = {localStorage:{getItem:()=>"3:"+new Date(at(27,10)).toDateString(),setItem:()=>{}}};
  assert.equal(claimRenewalReminder(view,at(27,15),saved),false);
  assert.equal(claimRenewalReminder(view,at(28,9),saved),true);
});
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

test("accounts with the same expiry each get their own renewal reminder", () => {
  const marks = new Map();
  const host = {localStorage:{getItem:key=>marks.get(key),setItem:(key,value)=>marks.set(key,value)}};
  const now = new Date(2026,11,20,11).getTime();
  const check = account => claimRenewalReminder({state:"active", account, account_expires:now/1000+86400},now,host);
  assert.equal(check("first@example.org"),true);
  assert.equal(check("second@example.org"),true);
  assert.equal(check("first@example.org"),false);
  assert.ok([...marks.keys()].every(key=>!key.includes("@")));
});
