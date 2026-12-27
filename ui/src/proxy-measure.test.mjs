import test from "node:test";
import assert from "node:assert/strict";
import { measureNodes } from "./proxy-measure.mjs";

test("partial first reply rotates slow nodes without losing later results", async () => {
  const ids = Array.from({length: 305}, (_, i) => String(i));
  const calls = [], seen = [];
  const api = async (_, body) => {
    calls.push(body);
    assert.equal(body.revision, "r");
    assert.ok(body.node_ids.length <= 300);
    const reply = calls.length === 1 ? body.node_ids.slice(4) : body.node_ids;
    return {results: reply.map(node_id => ({node_id, delay: 42}))};
  };
  await measureNodes(api, ids, "r", new AbortController().signal, rows => seen.push(...rows));
  assert.equal(calls[0].budget_ms, 3000);
  assert.equal(calls[1].node_ids[0], "300");
  assert.equal(seen.length, ids.length);
  assert.deepEqual(new Set(seen.map(row => row.node_id)), new Set(ids));
});

test("a reply from another subscription revision is never applied", async () => {
  const api = async () => ({ revision:"changed", results:[{node_id:"a",delay:8}] });
  await assert.rejects(measureNodes(api, ["a"], "r", new AbortController().signal, assert.fail), /线路配置/);
});

test("a deadline with no results cannot repeat forever", async () => {
  let calls = 0;
  const rows = [];
  await measureNodes(async (_, body) => {
    assert.ok(++calls <= 4);
    if(calls === 1) return {results: []};
    return {results: body.node_ids.map(node_id => ({node_id, failure: "timeout"}))};
  }, ["a","b","c","d","e"], "r", new AbortController().signal, r => rows.push(...r));
  assert.equal(rows.length,5);
});

test("core outage stops a batch and never writes failed node labels", async () => {
  const api = async () => {throw Object.assign(new Error("offline"), {status: 503});};
  await assert.rejects(measureNodes(api, ["a","b"], "r", new AbortController().signal, assert.fail), /offline/);
});

test("old controller accepts only individual measurements", async () => {
  const seen = [];
  const api = async (_,body) => {
    if(body.node_ids) throw Object.assign(new Error("legacy"), {status:400});
    return {delay:18};
  };
  await measureNodes(api, ["a","b"], "r", new AbortController().signal, rows => seen.push(...rows));
  assert.deepEqual(seen.map(r=>r.delay),[18,18]);
});

test("leaving the panel ignores delayed responses", async () => {
  const controller = new AbortController();
  await measureNodes(async () => {
    controller.abort();
    return { results: [{node_id:"a", delay:1}] };
  }, ["a"], "r", controller.signal, assert.fail);
});
