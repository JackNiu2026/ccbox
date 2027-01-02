import { useLayoutEffect, useState } from "react";
import { browserChoice, platformLinks } from "./client-view-state.mjs";
import { maskedAccount } from "./service-state.mjs";

function read(key) {
  try { return JSON.parse(localStorage.getItem(key)) || {}; } catch { return {}; }
}

function record(row, id) {
  return {id, session:row.session?.id, live:row.session?.profileId, defaultId:row.defaultId};
}

// Remember only opaque IDs, scoped to this environment. Repeated status
// probes of the same desktop session must not undo an explicit web choice.
export function useBrowserAccounts(scope, ai, claude, focus) {
  const key = scope + ":browser-users";
  const [state,setState] = useState(() => ({key, values:read(key)}));
  const saved = state.key === key ? state.values : read(key);
  const rows = {}, selected = {}, next = {};
  for (const {id} of platformLinks) {
    const row = id === "claude"
      ? !claude.error && claude.accounts && {profiles:claude.accounts}
      : !ai.error && !ai.disabled && ai.index && ai.rows.find(item=>item.provider===id && !item.unavailable);
    rows[id] = row;
    const choice = browserChoice(row && {...row,lastId:ai.index?.lastByProvider?.[id]},saved[id]);
    if (!choice) {
      if (saved[id]) next[id] = saved[id];
      continue;
    }
    const active = focus?.platform === id && row.profiles.find(p=>p.id===focus.id && !p.archived && !p.purging && p.status!=="duplicate");
    const profile = active || choice;
    selected[id] = profile.id;
    if (profile.id) next[id] = record(row,profile.id);
  }
  const snapshot = JSON.stringify(next);
  useLayoutEffect(() => {
    if (state.key !== key || JSON.stringify(state.values) !== snapshot)
      setState({key,values:JSON.parse(snapshot)});
    try { localStorage.setItem(key,snapshot); } catch { /* Keep in memory. */ }
  },[key,snapshot,state]);

  function choose(platform, id) {
    const row = rows[platform];
    if (!row?.profiles?.some(p=>p.id===id && !p.archived && !p.purging && p.status!=="duplicate")) return;
    setState({key,values:{...next,[platform]:record(row,id)}});
  }
  function label(tab) {
    if (!tab.browserProfile) return "";
    const profile = rows[tab.platform]?.profiles?.find(p=>p.id===tab.browserProfile);
    return maskedAccount(profile?.label || profile?.email || "", ai.hide) || "#" + tab.browserProfile.slice(-6);
  }
  return {selected, choose, label};
}
