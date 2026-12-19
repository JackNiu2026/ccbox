import { networkState } from "./safety-state.mjs";

export function remainingDays(license, now = Date.now()) {
  const expiry = license?.account && license.account_expires || license?.expires;
  if (!Number.isFinite(expiry) || license?.state !== "active") return null;
  return Math.max(0, Math.ceil((expiry * 1000 - now) / 86400000));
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
