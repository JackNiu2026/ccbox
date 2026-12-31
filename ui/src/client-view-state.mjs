export const providerNames = { codex: "Codex", antigravity: "Antigravity" };

export function clientScope(context, system, native) {
  return native && system === "debian-13" && context.mode === "local" && !context.client_only
    ? context.connection_id || "" : "";
}

export function clientRows(catalog, index) {
  if (catalog?.supported !== true || !Array.isArray(catalog.clients)) return [];
  return catalog.clients.filter(c => Object.hasOwn(providerNames, c.provider)).map(c => {
    const profiles = index?.profiles?.filter(p => p.provider === c.provider) || [];
    const available = profiles.filter(p => !p.archived);
    const defaultId = index?.defaultByProvider?.[c.provider];
    // Never substitute a default alias for a running but unknown profile.
    const target = c.session ? available.find(p => p.id === c.session.profileId)
      : available.find(p => p.id === defaultId) || available.find(p => p.id === index?.lastByProvider?.[c.provider]) || available[0];
    return { ...c, name: providerNames[c.provider], profiles, defaultId, target };
  });
}

export function openRequest(row, profileId, confirmed) {
  if (!row.profiles.some(p => p.id === profileId && !p.archived)) return null;
  if (!row.session) return { profileId };
  if (!confirmed || row.session.profileId === profileId) return null;
  return { profileId, expectedSessionId: row.session.id, confirmSwitch: true };
}

export function displayPaths(desktop, slot, sessionId) {
  if (sessionId !== undefined) {
    if (!desktop || slot || typeof sessionId !== "string" || !/^[a-zA-Z0-9_-]+$/.test(sessionId))
      throw new Error("Invalid client session");
    const prefix = "/ai-sessions/" + sessionId;
    return { prefix, input: prefix + "/input" };
  }
  const prefix = slot ? "/claude-desktop/instances/" + slot : desktop ? "/claude-desktop" : "";
  return { prefix, input: slot ? prefix + "/input" : "/input" };
}

export function jobResult(pending, job, now = Date.now()) {
  if (job?.id === pending.id) return job.running ? "waiting" : job.error ? "failed" : "complete";
  if ((job?.id && job.id !== pending.previous) || now - pending.accepted >= 15000) return "lost";
  return "waiting";
}

// A display may disappear before the begin request returns. Wait for acceptance
// before cancelling, so a late response cannot leave the callback enabled.
export function startLogin(request, sessionId, expired) {
  const path = displayPaths(true, "", sessionId).prefix + "/actions";
  let timer, cancellation;
  const requestId = crypto.randomUUID();
  const cancelRequest = () => request(path, {action:"cancel-login", requestId});
  const ready = request(path, {action:"begin-login", requestId}).then(reply => {
    if (reply?.ok !== true || !(reply.expiresIn > 0 && reply.expiresIn <= 300))
      throw new Error("Invalid login response");
    if (!cancellation) timer = setTimeout(expired, reply.expiresIn * 1000);
  }).catch(error => {
    if (!cancellation) void cancelRequest().catch(() => {});
    throw error;
  });
  return { ready, cancel() {
    clearTimeout(timer);
    return cancellation ??= ready.then(cancelRequest, cancelRequest);
  } };
}
