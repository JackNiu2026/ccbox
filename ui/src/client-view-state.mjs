export const providerNames = { codex: "Codex", antigravity: "Antigravity", grok: "Grok Build" };

export const platformLinks = [
  { id:"antigravity", name:"Antigravity", url:"https://antigravity.google.com/remote" },
  { id:"claude", name:"Claude", url:"https://claude.ai/" },
  { id:"codex", name:"Codex", url:"https://chatgpt.com/codex" },
  { id:"grok", name:"Grok", url:"https://grok.com/" },
];

export function platformStorageKey(status, system) {
  const directory = status?.environment_identity_directory || status?.environment_directory;
  return "ccbox:platforms:" + JSON.stringify([system || "", directory || ""]);
}

export function visiblePlatforms(selected, rows, claudeHidden = false) {
  // A stopped guest or a failed probe cannot establish that an app was removed.
  return platformLinks.map(link => link.id).filter(id => {
    // Claude also provides web and CLI shortcuts before Desktop is installed.
    if (id === "claude") return !claudeHidden;
    if (!selected.includes(id)) return false;
    const row = rows.find(r => r.provider === id);
    return !row || row.unavailable || Boolean(!row.pending && !row.external && row.installed);
  });
}

// Removing a shortcut does not uninstall the application or remove its accounts.
export function accountPlatforms(ai, library) {
  const rows = ai.enabled && !ai.disabled && library.available
    ? ai.rows.filter(row => row.installed === true && !row.external && !row.pending && !row.unavailable)
    : [];
  const claude = !library.unsupported && (library.available
    ? library.desktop?.installed === true
    : library.selected.includes("claude"));
  const filter = (claude && ai.filter === "claude") || rows.some(row => row.provider === ai.filter)
    ? ai.filter : "all";
  return {rows, claude, filter};
}

export function webPlatform(tab) {
  if (tab?.kind !== "web" || tab.incognito || tab.login) return;
  return platformLinks.find(link => link.id === tab.platform)?.id;
}

export function browserUserTabs(tabs, current) {
  return tabs.filter(tab => tab.kind !== "terminal" && tab.platform === current?.platform &&
    tab.browserProfile === current?.browserProfile);
}

// null means ownership cannot be determined. Only a confirmed empty list
// may use the old unassigned platform directory.
export function browserChoice(row, saved) {
  if (!row || !Array.isArray(row.profiles)) return null;
  const available = row.profiles.filter(p => !p.archived && !p.purging && p.status !== "duplicate");
  if (!available.length && (row.profiles.length || saved?.id || saved?.requiresChoice)) return null;
  const find = id => available.find(p => p.id === id);
  const live = row.session && find(row.session.profileId);
  if (row.session && !live) return null;
  const chosen = find(saved?.id);
  if (chosen && (live ? saved.session === row.session.id && saved.live === row.session.profileId
      : (saved.defaultId || "") === (row.defaultId || ""))) return chosen;
  return live || find(row.defaultId) || find(row.lastId) || available[0] || {id:""};
}

export function canUsePlatformBrowser(system) {
  return !system || (!system.startsWith("windows") && system !== "macos");
}

export function desktopBrowserAccount(bindings, profiles, slot, info) {
  if (!info?.running || info.slot !== slot) return;
  const id = bindings[slot || "default"];
  if (id && profiles?.some(p=>p.id===id && p.status!=="duplicate")) return id;
}

// Addresses may choose a destination for a new tab, but never prove who
// owns an existing tab. In particular, OAuth changes the visible hostname.
export function platformForURL(address) {
  try {
    const { origin, pathname } = new URL(address);
    return platformLinks.find(link => {
      const target = new URL(link.url);
      return origin === target.origin && (target.pathname === "/" || pathname === target.pathname ||
        pathname.startsWith(target.pathname + "/"));
    })?.id;
  } catch { return; }
}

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
  if (now - pending.accepted > 31 * 60 * 1000) return "timeout";
  if (job?.id === pending.id) return job.canceled ? "canceled" : job.running ? "waiting" : job.error ? "failed" : "complete";
  if ((job?.id && job.id !== pending.previous) || now - pending.accepted >= 15000) return "lost";
  return "waiting";
}

// A display may disappear before the begin request returns. Wait for acceptance
// before cancelling, so a late response cannot leave the callback enabled.
export function startLogin(request, sessionId, expired) {
  const path = displayPaths(true, "", sessionId).prefix + "/actions";
  let timer, poll, cancellation, stopped = false;
  const finish = reason => {
    if (stopped) return;
    stopped = true;
    clearTimeout(timer);
    clearTimeout(poll);
    expired(reason);
  };
  const probe = async () => {
    if (stopped) return;
    try {
      const result = await request(path.replace(/actions$/, "login-status?requestId=" + requestId), undefined, "GET", {}, {signal:AbortSignal.timeout(5000)});
      if (result?.active === false) return finish("ended");
    } catch { /* The guest lease still expires independently. */ }
    if (!stopped) poll = setTimeout(probe, 2500);
  };
  const requestId = crypto.randomUUID();
  const cancelRequest = () => request(path, {action:"cancel-login", requestId}, "POST", {}, {signal:AbortSignal.timeout(20000)});
  const ready = request(path, {action:"begin-login", requestId}, "POST", {}, {signal:AbortSignal.timeout(20000)}).then(reply => {
    if (reply?.ok !== true || !(reply.expiresIn > 0 && reply.expiresIn <= 300))
      throw new Error("Invalid login response");
    if (!cancellation) { timer = setTimeout(() => finish("expired"), reply.expiresIn * 1000); poll = setTimeout(probe, 1500); }
  }).catch(error => {
    if (!cancellation) void cancelRequest().catch(() => {});
    throw error;
  });
  return { ready, cancel() {
    stopped = true;
    clearTimeout(poll);
    clearTimeout(timer);
    return cancellation ??= ready.then(cancelRequest, cancelRequest);
  } };
}
