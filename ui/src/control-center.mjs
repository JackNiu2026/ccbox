import { networkState, networkStartAction } from "./safety-state.mjs";

// The master switch controls the environment, including when its gate is closed.
// Keep network authorization separate from power and never use a retry to stop.
export function powerAction(status, view, disconnected) {
  if (disconnected) return null;
  const job = status.job;
  if (job?.running) {
    if (!job.id || job.kind === "stop" || (job.kind === "start" && !job.power)) return null;
    return "stop";
  }
  if (status.vm_running) return "stop";
  return ["first", "start", "activate", "lines"].includes(view.action) ? view.action : null;
}

export function componentUpdateBlocked(status) {
  return Boolean(status.vm_running && !status.ready && status.environment_update_required && !status.job?.running);
}

// Only the gate can establish connectivity.
export function connectionView(status, { setupProxy, disconnected, activate, firstLaunch } = {}, now = Date.now()) {
  const { mode } = networkState(status, now);
  const job = status.job;
  const online = mode === "open" && !disconnected;
  const result = (title, label, action, ready = false) => ({
    title, label, action, ready, connected: online,
  });
  if (disconnected) return result("工作台连接中断", "待确认", null);
  if (componentUpdateBlocked(status)) return result("环境组件需要更新", "待更新", null);
  if (job?.running && job.kind === "stop") return result("正在停止环境", "停止中", null);
  if (online) {
    if (!status.ready) return result("浏览器待恢复", "已连接", "pause");
    const { healthy, rows } = assessment(status, {}, now);
    const incomplete = rows.some(row => row.state === "failed");
    if (status.network_error || status.safety?.error || incomplete)
      return result("网络需要检查", "需关注", "pause");
    if (!healthy) return result("等待检测确认", "待确认", "pause");
    return result("CCBox 环境已就绪", "已连接", "pause", true);
  }
  if (mode === "checking" || (job?.running && job.kind === "safety"))
    return result("正在检查网络", "检查中", null);
  if (job?.running) return result(job.kind === "start" ? "正在启动环境" : "正在应用更改", "处理中", null);
  if (!status.vm_running && activate) return result("环境已安装", "待启用", "activate");
  if (firstLaunch && !status.vm_running) return result("准备启动 CCBox", "待首次设置", "first");
  if (setupProxy) return result("先配置网络线路", "待配置", "lines");
  if (!status.vm_running) return result("先启动 CCBox 环境", "未连接", "start");
  const { confirmRestart } = networkStartAction(status);
  if (confirmRestart) return result(status.ready ? "外网状态待确认" : "环境需要恢复", "待恢复", "restart");
  return result(mode === "closed" ? "外网已暂停" : "外网状态待确认", mode === "closed" ? "已暂停" : "待确认", "check");
}

export function selectedRoute(proxy) {
  if (!proxy?.active || !proxy.selected) return "";
  for (const source of proxy.sources || []) {
    const node = source.nodes?.find(n => n.id === proxy.selected);
    if (node) return node.name || "";
  }
  return "";
}

export function exitAddress(value = "") {
  if (typeof value !== "string") return "";
  if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(value)) return value.split(".").every(part => Number(part) <= 255) ? value : "";
  if (!value.includes(":") || !/^[a-f\d:.]+$/i.test(value)) return "";
  try {
    new URL("http://[" + value + "]/");
    return value;
  } catch { return ""; }
}

// Default order follows the local probes. The report can add checks, but
// a partial report must not make the missing required checks disappear.
const required = [
  ["guest_settings", "系统时区与语言"],
  ["filesystem_boundary", "共享文件与宿主私有目录"],
  ["egress_policy", "网络出口隔离"],
  ["management_boundary", "主机管理接口隔离"],
  ["udp_policy", "UDP 网络检查"],
  ["ipv6_policy", "IPv6 网络检查"],
  ["proxy_transport", "终端检测通道"],
  ["dns_transport", "DNS 解析检查"],
  ["browser_settings", "浏览器时区与语言"],
  ["fail_closed", "代理断开保护"],
  ["exit_consistency", "出口 IP 一致性"],
];

export function assessment(status, { disconnected, starting } = {}, now = Date.now()) {
  const { mode } = networkState(status, now);
  const { gate, report } = status.safety || {};
  // Service startup and recovery can run for minutes before BeginCheck.
  const checking = !disconnected && mode === "checking";
  const waiting = !disconnected && !checking && Boolean(starting ||
    (status.job?.running && status.job.kind === "start" && mode !== "open" && !status.safety?.error));
  const matches = !disconnected && !waiting && report &&
    (!gate?.run_id || gate.run_id === report.run_id) &&
    (!gate?.check_id || gate.check_id === report.check_id) &&
    (!gate?.report?.id || mode !== "open" || gate.report.id === report.id);
  const fresh = matches && (mode === "open" || mode === "checking");
  const critical = (report?.checks || []).filter(check => check.critical);
  const evidence = new Map(critical.map(check => [check.id, check]));
  const titles = new Map(required);
  for (const check of critical) {
    if (check.id && check.title && !titles.has(check.id)) titles.set(check.id, check.title);
  }
  const rows = Array.from(titles, ([id, title]) => {
    const check = evidence.get(id);
    let state = "waiting";
    if (fresh && (check?.state === "passed" || check?.state === "failed")) {
      state = check.state;
    } else if (matches && !checking && status.vm_running && check?.state === "failed") {
      state = "failed";
    } else if (!checking && !waiting && report) {
      state = fresh ? "unknown" : "stale";
    } else if (fresh && check?.checked_at && check.checked_at !== report.created_at) {
      state = "unknown";
    }
    return { id, title, state, remedy: state === "failed" ? check?.remedy : undefined, checkedAt: fresh ? check?.checked_at : undefined };
  });
  const healthy = !checking && mode === "open" && status.ready &&
    !status.network_error && !status.safety?.error && critical.length === rows.length &&
    rows.every(row => row.state === "passed");
  // Parallel probes can share a timestamp. Use the last confirmed check,
  // never the duration of the animation or the polling interval.
  const started = Date.parse(gate?.check_started_at || report?.created_at);
  const ended = Math.max(...rows.map(row => Date.parse(row.checkedAt)));
  const duration = healthy && started > 0 && ended >= started && ended <= now ? ended - started : null;
  return { rows, checking, waiting, healthy: Boolean(healthy), duration,
    run: fresh ? report.check_id || report.id || report.created_at || "current" : "" };
}

export function storageDefault(location) {
  if (location.missing) return location.suggested_directory || "";
  return location.has_environment ? location.directory : location.suggested_directory || location.directory;
}

// A suggestion is a local draft. Only the Apply button can change the route.
export function suggestRoute(proxy, draft) {
  if (draft || proxy.active || proxy.selected || proxy.route?.length) return null;
  const nodes = (proxy.sources || []).flatMap(source => source.nodes || []);
  return nodes.length === 1 && nodes[0].id ? [nodes[0].id] : null;
}

export function startObservation(pending, job, now = Date.now()) {
  if (!pending?.id) return pending;
  if (job?.id === pending.id || (job?.id && job.id !== pending.previous && job.running)) return null;
  return now - pending.accepted >= 15000 ? null : pending;
}

export function safeRoute(route, proxy, index) {
  const available = index ?? new Set((proxy?.sources || []).flatMap(source => (source.nodes || []).map(n => n.id)));
  return Boolean(Array.isArray(route) && route.length && new Set(route).size === route.length &&
    route.every(id => typeof id === "string" && id && available.has(id)));
}

export function trayStatus(status, disconnected) {
  if (!status || disconnected) return "unknown";
  if (status.job?.running) {
    switch (status.job.kind) {
      case "stop": return "stopping";
      case "start": return "starting";
      case "proxy": case "proxy-network": case "proxy-update": return "routing";
      case "network-recovery": case "safety": return "checking";
      default: return "busy";
    }
  }
  if (!status.vm_running) return "offline";
  const {mode} = networkState(status);
  if (mode === "closed") return "paused";
  if (mode === "checking") return "checking";
  return connectionView(status).ready ? "online" : "unknown";
}
