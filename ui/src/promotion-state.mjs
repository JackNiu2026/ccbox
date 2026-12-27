const hiddenKey = "ccbox.shop.dismissed.v1";

export function hiddenCampaigns(storage) {
  try {
    const values = JSON.parse(storage.getItem(hiddenKey));
    return Array.isArray(values) ? values.filter((v) => typeof v === "string").slice(-64) : [];
  } catch {
    return [];
  }
}
export function hideCampaign(storage, hidden, id, dismiss = true) {
  const next = hidden.filter((v) => v !== id);
  if (dismiss) next.push(id);
  if (next.length > 64) next.shift();
  try {
    storage.setItem(hiddenKey, JSON.stringify(next));
  } catch {
    /* private browsing */
  }
  return next;
}
export function visibleCards(feed, hidden, now) {
  return (feed?.cards ?? []).filter((c) => !hidden.includes(c.id) && (!c.until || c.until > now)).slice(0, 2);
}
export function showRecommendations({ current, search, paused, pending, checking, busy }) {
  return !current && !search.trim() && !paused && !pending.length && !checking && !busy;
}
