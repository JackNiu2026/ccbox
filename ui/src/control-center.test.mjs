import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { trayStatus, startObservation, powerAction, safeRoute, connectionView, assessment, exitAddress, selectedRoute, storageDefault, suggestRoute } from "./control-center.mjs";

const now = Date.parse("2026-12-18T10:00:00Z");
const status = { vm_running: true, ready: true, safety: {
  gate: { mode: "open", until: new Date(now + 5000).toISOString() },
} };
const view = (overrides = {}, options = {}) => connectionView({ ...status, ...overrides }, options, now);

test("component maintenance takes priority over retrying the network after a failed attach", () => {
  const blocked = { vm_running:true, ready:false, environment_update_required:true,
    job:{kind:"start", running:false, error:"环境组件需要更新"},
    safety:{gate:{mode:"closed"}, error:"环境组件需要更新，外网保持关闭"} };
  const current = view(blocked);
  assert.equal(current.title, "环境组件需要更新");
  assert.equal(current.action, null);
  assert.equal(current.ready, false);
  assert.equal(powerAction(blocked, current, false), "stop");
  assert.equal(view(blocked, {disconnected:true}).title, "工作台连接中断");
  assert.equal(view({...blocked,job:{kind:"environment-update",running:true}}).title, "正在应用更改");
  assert.equal(view({...blocked,environment_update_required:false}).action, "restart");
});

test("one master switch stops a running environment regardless of network status", () => {
  const power = (options = {}, disconnected = false) =>
    powerAction({ ...status, ...options }, view(options, { disconnected }), disconnected);
  assert.equal(power(), "stop");
  assert.equal(power({ safety: { gate: { mode: "closed" } } }), "stop");
  assert.equal(power({ ready: false, safety: {} }), "stop");
  assert.equal(power({ vm_running: false, ready: false, safety: {} }), "start");
  assert.equal(power({ job: { kind: "stop", running: true, id: "stop" } }), null);
  assert.equal(power({ job: { kind: "start", running: true } }), null);
  assert.equal(power({}, true), null);
});

test("connection follows the live gate and never uses VM readiness alone", () => {
  assert.equal(view().ready, false);
  assert.equal(view({safety:{...status.safety, report:{checks:passed}}}).ready, true);
  assert.equal(view().action, "pause");
  assert.equal(view({ready: false}).ready, false);
  assert.equal(view({ready: false}).action, "pause");
  for (const gate of [{mode: "closed"}, {mode:"open", until:"invalid"}, {mode:"open", until:new Date(now).toISOString()}]) {
    const result = view({safety:{gate}});
    assert.equal(result.ready, false);
    assert.equal(result.action, "check");
    assert.equal(result.connected, false);
  }
  assert.equal(view({safety:{}}).action, "restart");
  assert.equal(view({network_error:"connection failed"}).ready, false);
});
test("first use opens line setup, paused sessions check without restarting", () => {
  const off = { vm_running:false, ready:false };
  assert.equal(view(off).action,"start");
  assert.equal(view(off,{setupProxy:true}).action, "lines");
  assert.equal(view(off,{activate:true,setupProxy:true}).action, "activate");
  const fresh = {firstLaunch:true, setupProxy:true};
  assert.equal(view(off, fresh).action, "first");
  assert.equal(view(off, fresh).label, "待首次设置");
  assert.equal(view(off, {...fresh, disconnected:true}).action, null);
  assert.equal(view({...off, job:{running:true,kind:"start"}}, fresh).action, null);
  assert.equal(view({}, fresh).action, "pause");
  assert.equal(view({safety:{gate:{mode:"closed"}}},{setupProxy:true}).action,"lines");
  assert.equal(view({}, {setupProxy:true}).action,"pause");
});
test("stale control data is never shown as online and jobs do not trigger a second start", () => {
  const stale = view({}, {disconnected:true});
  assert.equal(stale.connected, false);
  assert.equal(stale.action, null);
  assert.equal(view({job:{running:true,kind:"stop"}}).action,null);
  assert.equal(view({job:{running:true,kind:"start"},vm_running:false}).action,null);
  assert.equal(view({safety:{gate:{mode:"checking",until:status.safety.gate.until}}}).action,null);
  assert.equal(view({job:{running:true,kind:"project"}}).action,"pause");
});
test("display only the applied node, show full IP addresses and omit stale identity", () => {
  assert.equal(exitAddress("192.0.2.3"),"192.0.2.3");
  assert.equal(exitAddress("2001:db8::2"),"2001:db8::2");
  assert.equal(exitAddress("untrusted.host"),"");
  assert.equal(exitAddress("203.0.113.256"),"");
  assert.equal(exitAddress(":::"),"");
  const proxy = {active:true, selected:"b", sources:[{nodes:[{id:"a",name:"other"},{id:"b",name:"selected"}]}]};
  assert.equal(selectedRoute(proxy),"selected");
  assert.equal(selectedRoute({...proxy,active:false}),"");
  assert.equal(selectedRoute({...proxy,selected:"missing"}),"");
});
test("the dashboard covers every required check and includes new critical checks only", () => {
  const source = readFileSync(new URL("../../internal/cage/safety.go", import.meta.url), "utf8");
  const ids = source.match(/var requiredSafetyChecks = [^{]+\{([^}]+)\}/)[1].match(/[a-z0-9_]+/g);
  const initial = assessment({vm_running:false}, {}, now);
  assert.deepEqual(initial.rows.map(row => row.id).sort(), ids.sort());
  assert.ok(initial.rows.every(row => row.state === "waiting"));
  const summary = assess([...passed, {id:"future", critical:true, title:"附加检查", state:"passed"},
    {id:"note", critical:false, state:"unknown"}]);
  assert.equal(summary.rows.length, ids.length + 1);
  assert.equal(summary.rows.at(-1).title, "附加检查");
  assert.equal(summary.healthy, true);
});

const passed = ["guest_settings","filesystem_boundary","egress_policy","management_boundary",
  "udp_policy","ipv6_policy","proxy_transport","dns_transport","browser_settings","fail_closed",
  "exit_consistency"].map(id => ({id, critical:true, state:"passed"}));
function assess(checks, gate = status.safety.gate, extra = {}, options = {}) {
  return assessment({...status, safety:{gate, report:{id:"report",check_id:"current",checks}}, ...extra}, options, now);
}

test("startup waits for a live check before animating the assessment", () => {
  const job = {kind:"start", running:true};
  const gate = {...status.safety.gate, mode:"checking", check_id:"current"};
  for (const snapshot of [
    assess(passed, status.safety.gate, {}, {starting:true}),
    assess(passed, {mode:"closed"}, {job}),
    assess(passed, gate, {job, vm_running:false}),
    assess(passed, {...gate, until:new Date(now).toISOString()}, {job}),
  ]) {
    assert.equal(snapshot.checking, false);
    assert.equal(snapshot.waiting, true);
    assert.ok(snapshot.rows.every(row => row.state === "waiting"));
  }
  assert.equal(assess([], gate, {job}).checking, true);
  assert.equal(assess([], gate, {job}, {disconnected:true}).checking, false);
  assert.equal(assess(passed, status.safety.gate, {job}).healthy, true);
});

test("during checks only evidence from the current run is shown", () => {
  const gate = {...status.safety.gate, mode:"checking", check_id:"current"};
  const checks = [passed[0], {...passed[1],state:"unknown"}, {...passed[2],state:"failed"}];
  const progress = assess(checks,gate);
  assert.equal(progress.checking,true);
  assert.equal(progress.rows[0].state,"passed");
  assert.equal(progress.rows[1].state,"waiting");
  assert.equal(progress.rows[2].state,"failed");
  assert.equal(progress.healthy,false);
  for (const other of [{check_id:"next"}, {run_id:"another"}]) {
    assert.ok(assess(passed,{...gate,...other}).rows.every(row => row.state==="waiting"));
  }
  assert.ok(assess(passed, {mode:"closed"}, {job:{kind:"start",running:true}}).rows.every(row=>row.state==="waiting"));
  assert.ok(assess(passed, gate, {}, {disconnected:true}).rows.every(row=>row.state!=="passed"));
});

test("the green shield requires a complete report and an open live gate", () => {
  assert.equal(assess(passed).healthy,true);
  assert.equal(assess(passed.slice(1)).healthy,false);
  assert.equal(assess([...passed, passed[0]]).healthy,false);
  assert.equal(assess([...passed.slice(1),{...passed[0],state:"failed"}]).healthy,false);
  assert.equal(assess(passed,undefined,{network_error:"error"}).healthy,false);
  const failed = [{...passed[0], state:"failed"}, ...passed.slice(1)];
  assert.equal(assess(failed, {mode:"closed"}).rows[0].state, "failed");
  assert.equal(assess(failed, {mode:"closed", check_id:"later"}).rows[0].state, "stale");
  assert.equal(assess(failed, {mode:"closed"}, {vm_running:false}).rows[0].state, "stale");
  for (const gate of [{mode:"closed"},{...status.safety.gate,until:new Date(now).toISOString()}]) {
    const paused = assess(passed,gate);
    assert.equal(paused.healthy,false);
    assert.ok(paused.rows.every(row=>row.state==="stale"));
  }
});

test("setup retains an existing disk and only suggests an unambiguous new route", () => {
  assert.equal(storageDefault({directory:"saved",suggested_directory:"new",has_environment:true}), "saved");
  assert.equal(storageDefault({directory:"old",suggested_directory:"new"}), "new");
  assert.equal(storageDefault({directory:"old",missing:true}), "");
  assert.equal(storageDefault({directory:"old",missing:true,suggested_directory:"new"}), "new");
  const single = {sources:[{nodes:[{id:"one"}]}]};
  assert.deepEqual(suggestRoute(single, null), ["one"]);
  assert.equal(suggestRoute(single, ["draft"]), null);
  assert.equal(suggestRoute({...single,selected:"old"}, null), null);
  assert.equal(suggestRoute({...single,route:["a","b"]}, null), null);
  assert.equal(suggestRoute({sources:[...single.sources,...single.sources]}, null), null);
});
test("an incomplete or failed critical report does not indicate a healthy environment", () => {
  const safety = {...status.safety,report:{checks:[{critical:true,state:"unknown"}]}};
  assert.equal(view({safety}).ready, false);
  assert.equal(view({safety}).action, "pause");
  assert.equal(view({safety:{...safety,report:{checks:[{critical:false,state:"unknown"}]}}}).ready,false);
});

test("the header never announces readiness without this complete report", () => {
  const gate={...status.safety.gate,run_id:"session",check_id:"check",report:{id:"r"}};
  const report={id:"r",run_id:"session",check_id:"check",checks:passed};
  for (const bad of [null,{...report,run_id:"old"},{...report,check_id:"old"},{...report,id:"old"},{...report,checks:passed.slice(1)}]) {
    assert.equal(view({safety:{gate,report:bad}}).ready,false);
  }
  assert.equal(view({safety:{gate,report}}).ready,true);
});
test("start acknowledgement survives stale polls but releases when superseded or expired", () => {
  const pending={id:"a",previous:"b",accepted:0};
  assert.equal(startObservation(pending,{id:"b",running:true},100),pending);
  assert.equal(startObservation(pending,{id:"c",running:true},100),null);
  assert.equal(startObservation(pending,{id:"b"},15000),null);
  assert.equal(startObservation(pending,{id:"a"},100),null);
});
test("a previous route is valid only while every node remains available", () => {
 const proxy={sources:[{nodes:[{id:"a"},{id:"b"}]}]};
 assert.ok(safeRoute(["a","b"],proxy));
 for(const bad of [[],["a","a"],["z"]]) assert.equal(safeRoute(bad,proxy),false);
});

test("elapsed time only uses complete evidence from this check", () => {
  const gate = { ...status.safety.gate, check_started_at: new Date(now - 3000).toISOString() };
  const timed = passed.map((row,index) => ({ ...row, checked_at:new Date(now - index * 100).toISOString() }));
  assert.equal(assess(timed,gate).duration,3000);
  assert.equal(assess(timed.slice(1),gate).duration,null);
  assert.equal(assess(passed,gate).duration,null);
  assert.equal(assess(timed,{...gate,check_id:"different"}).duration,null);
  for (const bad of ["node", {}, [null]]) assert.equal(safeRoute(bad,{sources:[{}]}),false);
});

test("tray distinguishes operations and never claims connectivity after a disconnect", () => {
  for (const [kind,label] of Object.entries({stop:"stopping",start:"starting",proxy:"routing",
    "proxy-update":"routing",safety:"checking","network-recovery":"checking",other:"busy"})) {
    const running = { ...status, job:{running:true,kind} };
    assert.equal(trayStatus(running,false),label);
    assert.equal(trayStatus(running,true),"unknown");
  }
  assert.equal(trayStatus({vm_running:false},false),"offline");
  assert.equal(trayStatus({vm_running:true,safety:{gate:{mode:"closed"}}},false),"paused");
});
