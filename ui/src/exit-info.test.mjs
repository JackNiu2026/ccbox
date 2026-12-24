import test from "node:test";
import assert from "node:assert/strict";
import { exitTraits, liveExit, place, recordStatus } from "./exit-info.mjs";

const gate = {
  mode: "open",
  policy_verified: true,
  run_id: "r",
  configuration: "c",
  until: "2099-05-05T00:00:00Z",
};
const status = {
  ready: true,
  vm_running: true,
  safety: { exit_ip: "192.0.2.1", gate },
  location: { ip: "192.0.2.1", city: "Berlin" },
};
test("a live exit requires an open verified gate and ignores location for a different IP", () => {
  assert.equal(liveExit(status).location.city, "Berlin");
  assert.equal(liveExit(status, true), null);
  for (const patch of [
    { mode: "closed" },
    { fault: true },
    { policy_verified: false },
    { run_id: "" },
    { until: "2000-01-01" },
  ]) {
    assert.equal(liveExit({ ...status, safety: { ...status.safety, gate: { ...gate, ...patch } } }), null);
  }
  const moved = liveExit({ ...status, safety: { ...status.safety, exit_ip: "192.0.2.2" } });
  assert.equal(moved.location, null);
  assert.notEqual(moved.key, liveExit(status).key);
  assert.equal(liveExit({ ...status, job: { kind: "proxy", running: true } }), null);
  assert.equal(place({ country: "Singapore", city: "Singapore" }), "Singapore");
});
test("a saved route alone never establishes the actual exit", () => {
  const proxy = {
    sources: [{ nodes: [{ id: "one" }, { id: "two" }] }],
    active: true,
    network_open: true,
    route: ["one", "two"],
  };
  const saved = { route: proxy.route, ip: "192.0.2.1" };
  assert.equal(recordStatus(saved, proxy, null).active, false);
  assert.equal(recordStatus(saved, proxy, liveExit(status)).active, true);
  assert.equal(recordStatus(saved, proxy, { ip: "192.0.2.9" }).changed, true);
  assert.equal(recordStatus(saved, { ...proxy, network_open: false }, liveExit(status)).active, false);
  assert.equal(recordStatus(saved, { ...proxy, route: ["two"] }, { ip: "192.0.2.9" }).changed, false);
  assert.equal(recordStatus(saved, { ...proxy, sources: [] }, null).available, false);
});

test("IP origin and network type are independent and missing fields remain unknown", () => {
  for (const [isBroadcast, origin] of [[false, "原生"], [true, "广播"], [undefined, null]]) {
    for (const [isResidential, type] of [[true, "住宅"], [false, "机房"], [undefined, null]]) {
      assert.deepEqual(exitTraits({ isBroadcast, isResidential }), { origin, type });
    }
  }
  assert.deepEqual(exitTraits({ isBroadcast: "false", isResidential: null }), { origin: null, type: null });
});
