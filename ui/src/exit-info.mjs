import { networkState } from "./safety-state.mjs";
import { safeRoute } from "./control-center.mjs";

export function liveExit(status, disconnected = false) {
  const s = status?.safety;
  if (
    disconnected ||
    !status?.ready ||
    status.network_error ||
    s?.error ||
    !s?.exit_ip ||
    !s.gate?.run_id ||
    s.gate.fault ||
    !s.gate.policy_verified ||
    networkState(status).mode !== "open" ||
    ["proxy", "stop"].includes(status.job?.running && status.job.kind)
  )
    return null;
  return {
    ip: s.exit_ip,
    key: JSON.stringify([s.gate.run_id, s.gate.configuration, s.exit_ip]),
    run_id: s.gate.run_id,
    verified: s.verified_at,
    location: status.location?.ip === s.exit_ip ? status.location : null,
  };
}

export function exitTraits(quality) {
  const { isBroadcast, isResidential } = quality;
  return {
    origin: typeof isBroadcast === "boolean" ? (isBroadcast ? "广播" : "原生") : null,
    type: typeof isResidential === "boolean" ? (isResidential ? "住宅" : "机房") : null,
  };
}

export function recordStatus(record, proxy, current, nodeIndex) {
  const available = safeRoute(record.route, proxy, nodeIndex);
  const sameRoute = available && proxy.active && JSON.stringify(proxy.route) === JSON.stringify(record.route);
  const active = Boolean(current && proxy.network_open && current.ip === record.ip);
  return {
    available,
    sameRoute,
    active,
    changed: Boolean(sameRoute && current && proxy.network_open && !active),
  };
}

export function place(loc) {
  return [...new Set([loc?.country, loc?.region, loc?.city].filter(Boolean))].join(" · ");
}
