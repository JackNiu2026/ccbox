import { networkState, networkStartAction } from "./safety-state.mjs";

// The gate is authoritative. A ready browser, a successful ping or an old
// report must never turn the switch on.
export function connectionView(status, { setupProxy, disconnected, activate, firstLaunch } = {}, now = Date.now()) {
  const { mode } = networkState(status, now);
  const job = status.job;
  const online = mode === "open" && !disconnected;
  const result = (title, label, action, ready = false) => ({
    title, label, action, ready, connected: online,
  });
  if (disconnected) return result("工作台连接中断", "待确认", null);
  if (job?.running && job.kind === "stop") return result("正在停止环境", "停止中", null);
  if (online) {
    if (!status.ready) return result("浏览器待恢复", "已连接", "pause");
    const incomplete = status.safety?.report?.checks?.some(c => c.critical && c.state !== "passed");
    if (status.network_error || status.safety?.error || incomplete)
      return result("网络需要检查", "需关注", "pause");
    return result("CCBox 环境已就绪", "已连接", "pause", true);
  }
  if (mode === "checking" || (job?.running && job.kind === "safety"))
    return result("正在检查网络", "检查中", null);
  if (job?.running) return result(job.kind === "start" ? "正在启动环境" : "正在应用更改", "处理中", null);
  if (!status.vm_running && activate) return result("环境已安装", "待启用", "activate");
  if (firstLaunch && !status.vm_running) return result("准备启动 CCBox", "已完成设置", "first");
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

export function maskedExit(value = "") {
  if (typeof value !== "string") return "";
  if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(value)) return value.split(".").slice(0, 2).join(".") + ".*.*";
  if (/^[a-f\d:]+$/i.test(value) && value.includes(":")) return value.split(":").slice(0, 2).join(":") + ":…";
  return "";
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
  const checking = !disconnected && Boolean(starting || mode === "checking" ||
    (status.job?.running && ["start", "safety", "network-recovery"].includes(status.job.kind)));
  const matches = !disconnected && !starting && report &&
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
    } else if (!checking && report) {
      state = fresh ? "unknown" : "stale";
    } else if (fresh && check?.checked_at && check.checked_at !== report.created_at) {
      state = "unknown";
    }
    return { id, title, state };
  });
  const healthy = !checking && mode === "open" && status.ready &&
    !status.network_error && !status.safety?.error && critical.length === rows.length &&
    rows.every(row => row.state === "passed");
  return { rows, checking, healthy: Boolean(healthy),
    run: fresh ? report.id || report.check_id || report.created_at || "current" : "" };
}

export function storageDefault(location) {
  return location.has_environment ? location.directory : location.suggested_directory || location.directory;
}

// A suggestion is a local draft. Only the Apply button can change the route.
export function suggestRoute(proxy, draft) {
  if (draft || proxy.active || proxy.selected || proxy.route?.length) return null;
  const nodes = (proxy.sources || []).flatMap(source => source.nodes || []);
  return nodes.length === 1 && nodes[0].id ? [nodes[0].id] : null;
}
