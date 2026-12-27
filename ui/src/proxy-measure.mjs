// A pre-batch workbench rejects the new fields with HTTP 400. Keep its
// four concurrent single-node requests, but never swallow session failures.
async function legacy(api, ids, signal, report) {
  let cursor = 0;
  let stopped = false;
  await Promise.all(Array.from({ length: Math.min(ids.length, 4) }, async () => {
    while (!stopped && !signal.aborted && cursor < ids.length) {
      const node_id = ids[cursor++];
      let row;
      try {
        const { delay } = await api("/proxy/delay", { node_id }, undefined, {}, { signal });
        row = { node_id, delay };
      } catch (error) {
        if (signal.aborted) return;
        if (error.status !== 400) { stopped = true; throw error; }
        row = { node_id, failure: "unknown" };
      }
      if (!stopped && !signal.aborted) report([row]);
    }
  }));
}

export async function measureNodes(api, ids, revision, signal, report) {
  let left = [...new Set(ids)];
  let first = true;
  while (left.length && !signal.aborted) {
    const node_ids = left.slice(0, 300);
    const quick = first && node_ids.length > 4;
    let reply;
    try {
      reply = await api("/proxy/delay",
        { node_ids, revision, budget_ms: quick ? 3000 : 12000 }, undefined, {}, { signal });
    } catch (error) {
      if (signal.aborted) return;
      if (first && error.status === 400) return legacy(api, left, signal, report);
      throw error;
    }
    if (signal.aborted) return;
    if (reply.revision !== undefined && reply.revision !== revision)
      throw new Error("线路配置已更改，请刷新后重新测速");
    const pending = new Set(node_ids);
    if (!Array.isArray(reply.results) ||
        reply.results.some(row => !pending.delete(row.node_id) ||
          !(row.delay > 0 || ["unloaded", "timeout", "connection"].includes(row.failure)))) {
      throw new Error("测速结果无效，请重新测速");
    }
    if (!quick && !reply.results.length) throw new Error("测速服务未响应，请稍后重试");
    if (reply.results.length) report(reply.results);
    // Deferred nodes move behind all nodes not yet requested.
    left = left.slice(node_ids.length).concat([...pending]);
    first = false;
  }
}
