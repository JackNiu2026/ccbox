import { networkState } from "./safety-state.mjs";

export function termExpiry(license) {
  return license?.account && license.account_expires || license?.expires;
}

export function remainingDays(license, now = Date.now()) {
  const expiry = termExpiry(license);
  if (!Number.isFinite(expiry) || license?.state !== "active") return null;
  return Math.max(0, Math.ceil((expiry * 1000 - now) / 86400000));
}

export function renewalThreshold(license, now = Date.now()) {
  const days = remainingDays(license, now);
  return days && days <= 3 ? days : 0;
}

// Claim on first visible display. A countdown boundary can occur in the
// middle of a calendar day, so deduplicate both the day and the countdown.
const seen = new Map();
export function claimRenewalReminder(license, now = Date.now(), storage = globalThis) {
  const days = renewalThreshold(license, now);
  if (!days) return false;
  // Scope deduplication to the signed-in account without writing its name.
  let scope = 0;
  for (const char of license.account || "") scope = (Math.imul(scope, 31) + char.codePointAt(0)) >>> 0;
  const key = "ccbox:term:" + (scope ? scope.toString(36) + ":" : "") + termExpiry(license);
  const today = new Date(now).toDateString();
  let last = seen.get(key);
  try { last = storage.localStorage.getItem(key) || last; } catch { /* session only */ }
  if (last) {
    const [previousDays, date] = last.split(":");
    if (Number(previousDays) <= days || date === today) return false;
  }
  const mark = days + ":" + today;
  seen.set(key, mark);
  try { storage.localStorage.setItem(key, mark); } catch { /* session only */ }
  return true;
}

export function maskedAccount(text, hide) {
  return hide ? (text || "").replace(/[^\s@]+@[^\s@]+/g, address => address[0] + "***@***") : text;
}

// Only share predefined states. Never copy provider diagnostics, paths, evidence or identifiers.
export function healthSummary(status) {
  const allowed = ["passed","failed","unknown"];
  const checks = status?.safety?.report?.checks?.filter(item => item.critical) || [];
  const counts = Object.fromEntries(allowed.map(state => [state,checks.filter(row => row.state === state).length]));
  const { mode: gate } = networkState(status);
  return { environment: status ? (status.vm_running ? "running" : "stopped") : "unknown",
    ready: Boolean(status?.ready), storageRecovery: Boolean(status?.storage_recovery?.required),
    gate: ["closed","checking","open","stopped"].includes(gate) ? gate : "unknown", lastReport:counts };
}
