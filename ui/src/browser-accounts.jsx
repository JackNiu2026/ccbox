import { useLayoutEffect, useState } from "react";
import { browserChoice, desktopBrowserAccount, platformLinks } from "./client-view-state.mjs";
import { maskedAccount } from "./service-state.mjs";

function read(key) {
  try { return JSON.parse(localStorage.getItem(key)) || {}; } catch { return {}; }
}

function record(row, id) {
  return {id, session:row.session?.id, live:row.session?.profileId, defaultId:row.defaultId};
}

// Remember only opaque IDs, scoped to this environment. Repeated status
// probes of the same desktop session must not undo an explicit web choice.
export function useBrowserAccounts(scope, ai, claude, focus, desktop, tabs) {
  const key = scope + ":browser-users";
  const [state,setState] = useState(() => ({key, values:read(key)}));
  const saved = state.key === key ? state.values : read(key);
  const bindingKey = scope + ":desktop-browser";
  const [links,setLinks] = useState(() => ({key:bindingKey,values:read(bindingKey)}));
  const bindings = links.key === bindingKey ? links.values : read(bindingKey);
  const [override,setOverride] = useState({});
  const rows = {}, selected = {}, next = {}, needsChoice = {};
  const profiles = claude.accounts?.filter(p=>p.status!=="duplicate") || [];
  const bound = desktop && desktopBrowserAccount(bindings, profiles, desktop.slot, desktop.info);
  if (bound) focus = {platform:"claude",id:bound};
  for (const {id} of platformLinks) {
    const row = id === "claude"
      ? !claude.error && claude.accounts && {profiles:claude.accounts}
      : !ai.error && !ai.disabled && ai.index && ai.rows.find(item=>item.provider===id && !item.unavailable);
    rows[id] = row;
    const prior = saved[id] || (tabs.some(t=>t.platform===id && t.browserProfile) ? {requiresChoice:true} : undefined);
    const choice = browserChoice(row && {...row,lastId:ai.index?.lastByProvider?.[id]},prior);
    if (!choice) {
      if (row && !row.session && row.profiles.every(p=>p.archived || p.purging || p.status==="duplicate")) {
        next[id] = {requiresChoice:true};
        if (override[id] === key) selected[id] = "";
        else needsChoice[id] = true;
      } else if (saved[id]) next[id] = saved[id];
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

  useLayoutEffect(() => {
    if (Object.keys(override).some(id=>override[id]!==key || selected[id]!=="" && !needsChoice[id]))
      setOverride({});
  },[key,override,snapshot]);

  function bind(slot,id) {
    if (id && !profiles.some(p=>p.id===id)) return;
    const values={...bindings,[slot]:id};
    setLinks({key:bindingKey,values});
    try { localStorage.setItem(bindingKey,JSON.stringify(values)); } catch { return false; }
    return true;
  }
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
  return {selected, choose, label, bindings, bind, profiles, needsChoice,
    allowLegacy: id => setOverride(previous=>({...previous,[id]:key}))};
}
