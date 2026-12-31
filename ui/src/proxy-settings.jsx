import { clientStorageKey, getClientContext } from "./client-context.mjs";
import { translate as tr } from "./message-catalog.mjs";
import { measureNodes, timingSelection, orderByDelay } from "./proxy-measure.mjs";
import { safeRoute, suggestRoute } from "./control-center.mjs";
import { InlineSelect } from "./inline-select";
import React, { useEffect, useRef, useState } from "react";
import {
  Plus,
  Search,
  RefreshCw,
  Check,
  Activity,
  Server,
  Trash2,
  Pencil,
  LoaderCircle,
  Square,
  CircleHelp,
  ArrowRight,
  X,
  Route,
} from "lucide-react";
import { createProxyReader, waitProxyJob } from "./proxy-watch.mjs";
import { api } from "./api";
import { SafetyMessage } from "./safety-message";
import { ProxyYAMLInput } from "./proxy-yaml-input";
import { useWindowVisibility } from "./window-visibility";
import { groupNodesByRegion } from "./proxy-region.mjs";
import { ExitWorkspace } from "./exit-info.jsx";
import "./proxy.css";

const bytes = (v) => {
  const n = Math.max(0, Number(v) || 0);
  if (n < 1024) return `${n.toFixed(0)} B`;
  if (n < 1024 ** 2) return `${(n / 1024).toFixed(1)} KiB`;
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MiB`;
  return `${(n / 1024 ** 3).toFixed(2)} GiB`;
};
function usageLabel(raw) {
  const values = Object.fromEntries(
    (raw || "").split(";").map((v) => v.trim().split("=")),
  );
  const used = Number(values.upload || 0) + Number(values.download || 0);
  return [
    values.total ? `${bytes(used)} / ${bytes(values.total)}` : "",
    Number(values.expire) > 0
      ? `到期 ${new Date(Number(values.expire) * 1000).toLocaleDateString()}`
      : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
function sourceDetails(source) {
  const updated = Date.parse(source.updated_at);
  const timestamp = updated > 0 ? `${tr("更新于")} ${new Date(updated).toLocaleString()}` : "";
  const label = [timestamp, usageLabel(source.usage)].filter(Boolean).join(" · ");
  return label && <small>{label}</small>;
}

const emptyForm = {
  name: "",
  url: "",
  content: "",
  interval_hours: 24,
};
const emptyManual = {
  name: "",
  type: "socks5",
  server: "",
  port: "1080",
  username: "",
  password: "",
  sshAuth: "password",
  privateKey: "",
  passphrase: "",
  hostKey: "",
};
function sourceName(name, fallback) {
  const encoder = new TextEncoder();
  let bytes = 0;
  let result = "";
  for (const character of name.trim()) {
    bytes += encoder.encode(character).length;
    if (bytes > 100) break;
    result += character;
  }
  return result.trimEnd() || fallback;
}

function subscriptionName(address) {
  try {
    return sourceName(new URL(address).hostname, "订阅");
  } catch {
    return "订阅";
  }
}

function useSourceForm() {
  const [formDraft, setForm] = useState(null);
  const [mode, setMode] = useState("url");
  const [manual, setManual] = useState(emptyManual);
  const [readingFile, setReadingFile] = useState(false);
  const [formError, setFormError] = useState("");
  const resetForm = (value = null) => {
    setForm(value);
    setMode("url");
    setManual(emptyManual);
    setReadingFile(false);
    setFormError("");
  };
  return { formDraft, setForm, mode, setMode, manual, setManual, readingFile, setReadingFile, formError, setFormError, resetForm };
}

export function ProxySettings({ status, exitInfo, onApplied, onConfirm, onDirty, initializing = false, standalone = false, onNext, nextDisabled, nextReason }) {
  const [linePanel, setLinePanel] = useState("");
  const [exitDirty, setExitDirty] = useState(false);
  const windowVisible = useWindowVisibility();
  const [proxy, setProxy] = useState(null),
    [tab, setTab] = useState(standalone ? "sources" : "nodes"),
    [search, setSearch] = useState(""),
    [source, setSource] = useState(""),
    [region, setRegion] = useState(""),
    [actionError, setError] = useState(""),
    [readError, setReadError] = useState(""),
    [pending, setPending] = useState(""),
    [notice, setNotice] = useState(""),
    [delays, setDelays] = useState({}),
    [byDelay, setByDelay] = useState(false),
    [connections, setConnections] = useState({ connections: [] }),
    [logs, setLogs] = useState([]),
    [port, setPort] = useState("17896"),
    [rates, setRates] = useState({ up: 0, down: 0 });
  const nodeImport = useSourceForm();
  const sourceEditor = useSourceForm();
  const { formDraft, setForm, mode, setMode, manual, setManual, readingFile, setReadingFile, formError, setFormError, resetForm } =
    tab === "sources" ? sourceEditor : nodeImport;
  const [routeDraft, setRouteDraft] = useState(null);
  const selecting = useRef(false);
  const [hostRefresh, setHostRefresh] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [localSources, setLocalSources] = useState(null);
  const hasNodes = Boolean(proxy?.sources.some((item) => item.nodes.length));
  const panel = linePanel || "sources";
  const showNodes = standalone ? panel === "nodes" : tab === "nodes";
  const emptySources = standalone && proxy?.sources.length === 0;
  const showInlineImport = emptySources || tab === "nodes" && (!hasNodes || Boolean(formDraft));
  const form = showInlineImport ? formDraft ?? emptyForm : tab === "sources" ? formDraft : null;
  const importHeading = useRef(null);
  const nodeHeading = useRef(null);
  const pendingFocus = useRef("");
  const showImport = Boolean(form);
  useEffect(() => {
    if ((!showNodes && !standalone) || pendingFocus.current !== (showImport ? "import" : "nodes")) return;
    const heading = showImport ? importHeading.current : nodeHeading.current;
    if (heading) {
      heading.focus();
      pendingFocus.current = "";
    }
  }, [showNodes, showImport]);
  const openImport = () => {
    pendingFocus.current = "import";
    resetForm({ ...emptyForm });
  };
  const closeImport = () => {
    if (showNodes) pendingFocus.current = "nodes";
    resetForm();
    setLocalSources(null);
  };
  const error = actionError || readError;
  const [reader] = useState(createProxyReader);
  const observer = useRef(null);
  const alive = useRef(true),
    loading = useRef(false),
    latest = useRef(null),
    measuring = useRef(null),
    portDirty = useRef(false);
  const reload = async signal => {
    const value = await reader.read(() => api("/proxy", undefined, "GET", {}, { signal: signal || AbortSignal.timeout(15000) }));
    if (!value) return;
    setReadError("");
    if (alive.current) {
      setProxy(value);
      if (standalone) setLinePanel(current => current || (!value.sources.some(s => s.nodes.length)
        ? "sources" : status.exit_management && exitInfo?.live ? "ips" : "nodes"));
      setSource(previous => value.sources.some(item => item.id === previous) ? previous : "");
      if (!portDirty.current) setPort(String(value.port));
    }
    return value;
  };
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; reader.invalidate(); observer.current?.abort(); measuring.current?.abort(); };
  }, []);
  useEffect(() => {
    if (!windowVisible) return;
    const tick = async () => {
      if (loading.current || pending || observer.current) return;
      loading.current = true;
      try {
        await reload();
      } catch (e) {
        if (alive.current) setReadError(e.message);
      } finally {
        loading.current = false;
      }
    };
    tick();
    const timer = setInterval(tick, 4000);
    return () => clearInterval(timer);
  }, [windowVisible, pending]);
  useEffect(() => {
    if (!windowVisible || (tab !== "connections" && tab !== "diagnostics")) return;
    let cancelled = false;
    const tick = async () => {
      try {
        if (tab === "diagnostics") {
          const result = await api("/proxy/logs");
          if (!cancelled) setLogs(result.lines);
        } else {
          const result = await api("/proxy/connections"),
            now = Date.now();
          if (cancelled) return;
          if (latest.current) {
            const seconds = (now - latest.current.time) / 1000;
            if (seconds > 0)
              setRates({
                up: Math.max(
                  0,
                  (result.uploadTotal - latest.current.uploadTotal) / seconds,
                ),
                down: Math.max(
                  0,
                  (result.downloadTotal - latest.current.downloadTotal) /
                    seconds,
                ),
              });
          }
          latest.current = { ...result, time: now };
          setConnections(result);
        }
      } catch (e) {
        if (!cancelled) setError(e.message);
      }
    };
    tick();
    const timer = setInterval(tick, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
      latest.current = null;
    };
  }, [tab, windowVisible]);
  useEffect(() => {
    if (!showNodes || !windowVisible) measuring.current?.abort();
  }, [showNodes, windowVisible]);
  useEffect(() => {
    measuring.current?.abort();
    setDelays({});
    setByDelay(false);
  }, [proxy?.revision, proxy?.selected]);
  const busy = Boolean(pending) || Boolean(status.job?.running);
  const mutate = async (action, input = {}) => {
    const sourceFormAction = action === "import" || action === "edit";
    const reportError = sourceFormAction ? setFormError : setError;
    reportError("");
    setNotice("");
    if (observer.current) return;
    setPending(action);
    reader.invalidate();
    const controller = new AbortController();
    observer.current = controller;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(180000)]);
    try {
      const job = await api("/proxy/" + action, input, "POST", {}, { signal });
      const current = await waitProxyJob(job.id, async signal =>
        (await api("/status", undefined, "GET", {}, { signal })).job, signal);
      portDirty.current = false;
      const updated = await reload(signal);
      signal.throwIfAborted();
      if (!updated || !alive.current) return;
      await onApplied();
      if (onNext && current.canceled) throw new Error(tr("操作已取消，请重试。"));
      if (current.error) {
        // If the core rejected a change, preserve the editable chain. A later
        // check may also fail after the new route was already committed.
        if (alive.current && action === "route" && JSON.stringify(updated.route) === JSON.stringify(input.node_ids))
          setRouteDraft(null);
        throw new Error(current.error);
      }
      if (alive.current) {
        if (sourceFormAction) closeImport();
        if (standalone && action === "delete" && !updated.sources.length) setLinePanel("sources");
        if (action === "route" || action === "select") setRouteDraft(null);
        const importedSource =
          action === "import"
            ? updated.sources.at(-1)
            : action === "refresh"
              ? updated.sources.find((source) => source.id === input.id)
              : null;
        if ((initializing || standalone) && action === "import") {
          const suggested = !standalone && suggestRoute(updated, routeDraft);
          if (suggested) setRouteDraft(suggested);
          if (standalone) setLinePanel("nodes");
        }
        setNotice(
          importedSource
            ? `已导入 ${importedSource.nodes.length} 个节点，跳过 ${importedSource.skipped?.length || 0} 个${!initializing && importedSource.skipped?.length ? "；可在来源下查看跳过原因" : ""}`
            : current.message || "已完成",
        );
        setDelays({});
        return updated;
      }
    } catch (e) {
      if (alive.current) reportError(signal.aborted ? tr("等待线路操作超时，请先查看当前状态。") : e.message?.replace(/^Cage 代理/, "CCBox 代理"));
    } finally {
      observer.current = null;
      if (alive.current) setPending("");
    }
  };
  const scanLocalSources = async () => {
    setPending("local-sources");
    setFormError("");
    try {
      setLocalSources(await api("/proxy/local-sources"));
    } catch (error) {
      setFormError(error.message);
    } finally {
      setPending("");
    }
  };
  // Keep identifiers only, scoped to this window and connection. Restoring
  // selects a draft and still requires the usual Apply action.
  const fallbackKey = clientStorageKey("ccbox:last-route:" + getClientContext().connection_id);
  const [fallback, setFallback] = useState(() => {
    try { return JSON.parse(sessionStorage.getItem(fallbackKey)); }
    catch { return null; }
  });
  const applyRoute = async (nodeIDs) => {
    if (
      !proxy.active &&
      status.vm_running &&
      !(await onConfirm({
        title: "启用内置代理并重启环境？",
        body: "首次启用或修改代理端口需要重启，当前终端会结束。后续只切换节点会保留终端进程，但网络连接会重新建立。",
        confirm: "启用并重启",
      }))
    )
      return;
    if (proxy.active && proxy.network_open && JSON.stringify(nodeIDs) !== JSON.stringify(savedRoute) && safeRoute(savedRoute, proxy)) {
      setFallback([...savedRoute]);
      try { sessionStorage.setItem(fallbackKey, JSON.stringify(savedRoute)); }
      catch { /* Storage disabled. The current view still retains the draft. */ }
    }
    return mutate("route", { node_ids: nodeIDs, port: Number(port) });
  };
  const measure = async (ids) => {
    if (measuring.current) {
      measuring.current.abort();
      return;
    }
    if (!ids.length) return;
    const controller = new AbortController();
    measuring.current = controller;
    setPending("delay");
    setError("");
    setDelays(old => {
      const next = { ...old };
      for (const id of ids) delete next[id];
      return next;
    });
    const labels = {
      timeout: tr("测速超时"),
      connection: tr("连接失败"),
      unloaded: tr("未载入"),
      unknown: tr("不可用 / 未载入"),
    };
    try {
      await measureNodes(api, ids, proxy.revision, controller.signal, rows => {
        setDelays(old => {
          const next = { ...old };
          for (const row of rows)
            next[row.node_id] = { delay: row.delay, label: row.failure ? labels[row.failure] : `${row.delay} ms`, target: row.target };
          return next;
        });
      });
    } catch (e) {
      if (alive.current && !controller.signal.aborted) setError(tr(e.message));
    } finally {
      measuring.current = null;
      if (alive.current) setPending("");
    }
  };
  const submit = () => {
    const url = form.url.trim();
    let value = {
      id: form.id || "",
      name: form.id ? form.name : mode === "url" ? subscriptionName(url) : form.name || "本地 YAML",
      url,
      content: form.content,
      interval_hours: form.interval_hours,
      host_download: !form.id && mode === "url" && !proxy.active,
    };
    if (mode === "manual" && !form.id) {
      if (!manualValid) return;
      const node = {
        name: manual.name.trim(),
        type: manual.type,
        server: manual.server.trim(),
        port: Number(manual.port),
        username: manual.username.trim(),
      };
      if (manual.type === "ssh" && manual.sshAuth === "private-key") {
        node["private-key"] = manual.privateKey;
        if (manual.passphrase) node["private-key-passphrase"] = manual.passphrase;
      } else {
        node.password = manual.password;
      }
      if (manual.type === "ssh" && manual.hostKey.trim())
        node["host-key"] = manual.hostKey.split(/\r?\n/).map((key) => key.trim()).filter(Boolean);
      value = {
        ...value,
        name: sourceName(node.name, "手动节点"),
        url: "",
        content: JSON.stringify({ proxies: [node] }),
        interval_hours: 0,
      };
    }
    mutate(form.id ? "edit" : "import", value);
  };
  const savedRoute = proxy?.route?.length
    ? proxy.route
    : proxy?.selected
      ? [proxy.selected]
      : [""];
  const route = routeDraft ?? savedRoute;
  const routeChanged = JSON.stringify(route) !== JSON.stringify(savedRoute);
  const manualSSH = manual.type === "ssh";
  const manualValid = Boolean(
    manual.name.trim() && manual.server.trim() &&
    Number.isInteger(Number(manual.port)) && Number(manual.port) > 0 && Number(manual.port) <= 65535 &&
    (!manualSSH || manual.username.trim() &&
      (manual.sshAuth === "password" ? manual.password : manual.privateKey.includes("PRIVATE KEY"))),
  );
  const hasFormDraft = Boolean(nodeImport.formDraft || sourceEditor.formDraft ||
    mode === "manual" && JSON.stringify(manual) !== JSON.stringify(emptyManual));
  const allNodes = (proxy?.sources || []).flatMap((s) =>
    s.nodes.map((n) => ({ ...n, source: s.name, sourceID: s.id })),
  );
  const routeName = (id) => allNodes.find((n) => n.id === id)?.name || "待选择";
  const target = routeChanged ? route.map(routeName).join(" → ") : "";
  const previous = proxy?.selected ? savedRoute.map(routeName).join(" → ") : "";
  const draftMessage = routeChanged ? `「${target}」尚未应用。${previous ? `离开后仍保留「${previous}」。` : "离开将放弃本次选择。"}` : "";
  useEffect(() => {
    onDirty?.(draftMessage || exitDirty || (initializing || standalone) && hasFormDraft);
    return () => onDirty?.(false);
  }, [onDirty, draftMessage, exitDirty, initializing, standalone, hasFormDraft]);
  if (!proxy)
    return <div className="proxy-loading" role={error ? "alert" : "status"}>{error || "正在读取代理配置…"}</div>;
  const selected = allNodes.find((n) => n.id === proxy.selected);
  const routeValid =
    route.every((id) => allNodes.some((n) => n.id === id)) &&
    new Set(route).size === route.length;
  const updateHop = async (index, id) => {
    const next = route.map((current, i) => i === index ? id : current);
    // Keep incomplete chains editable. Only an explicit choice on the Lines
    // page commits a complete route, never an import, refresh or preview.
    if (!standalone || !safeRoute(next, proxy)) {
      setRouteDraft(next);
      return;
    }
    if (busy || selecting.current || !proxy.core_available) return;
    if (proxy.active && JSON.stringify(next) === JSON.stringify(savedRoute)) {
      setRouteDraft(null);
      return;
    }
    selecting.current = true;
    try { await applyRoute(next); }
    finally { selecting.current = false; }
  };
  const routePreview = (
    <div className="proxy-route-preview" aria-label={tr("待应用链路")}>
      <Route size={16} aria-hidden="true" />
      <span>CCBox</span>
      {route.map((id, index) => (
        <React.Fragment key={index}>
          <ArrowRight size={13} aria-hidden="true" />
          <strong>{routeName(id)}</strong>
        </React.Fragment>
      ))}
      <ArrowRight size={13} aria-hidden="true" />
      <span>{tr("目标网站")}</span>
    </div>
  );
  const routeError = proxy.route_error && (
    <p role="alert" className="proxy-source-error">
      <SafetyMessage message={proxy.route_error} />
    </p>
  );
  const undoRoute = routeDraft !== null && (!initializing || proxy.active) && (
    <button type="button" disabled={busy} onClick={() => setRouteDraft(null)}>{tr("撤销修改")}</button>
  );
  const sourceNodes = source ? allNodes.filter((node) => node.sourceID === source) : allNodes;
  const regions = initializing ? [] : groupNodesByRegion(sourceNodes);
  const selectedRegion = regions.find((item) => item.code === region);
  const query = search.toLowerCase();
  const filtered = (selectedRegion?.nodes ?? sourceNodes).filter((node) =>
    `${node.name} ${node.source} ${node.type}`.toLowerCase().includes(query),
  );
  const nodes = byDelay && pending !== "delay" ? orderByDelay(filtered, delays) : filtered;
  const sourcesPanel = (
    <>
      {!initializing && <div className="section-title">
        <div className="proxy-heading">
          <h3 id="proxy-source-title">{tr(standalone ? "IP订阅" : "内置代理")}</h3>
          {standalone && <span className="cc-line-count">{proxy.sources.length} 个来源</span>}
          <button
            type="button"
            className="icon-button proxy-help-toggle"
            aria-label={tr("代理使用说明")}
            title={helpOpen ? "收起代理使用说明" : "查看代理使用说明"}
            aria-expanded={helpOpen}
            aria-controls="proxy-help"
            onClick={() => setHelpOpen((open) => !open)}
          >
            <CircleHelp size={17} aria-hidden="true" />
          </button>
        </div>
        {standalone ? !emptySources && (
          <button type="button" disabled={busy || Boolean(form)} onClick={openImport}>
            <Plus size={15} />{tr("添加来源")}
          </button>
        ) : <p>{tr("为 CCBox 导入代理来源，选择要使用的节点。")}</p>}
      </div>}
      {!initializing && helpOpen && (
        <section
          id="proxy-help"
          className="proxy-help"
          aria-labelledby="proxy-help-title"
        >
          <h4 id="proxy-help-title">{tr("代理使用说明")}</h4>
          <p className="proxy-help-intro">{tr("CCBox 自带代理核心，无需另外安装 Clash。请先准备你已有的代理订阅或节点信息，CCBox 不提供代理节点。")}</p>
          <ol className="proxy-help-steps">
            <li>
              <strong>{tr("导入你的代理")}</strong>
              <p>在「导入来源」选择一种方式，CCBox 会自动命名：</p>
              <ul>
                <li>
                  <strong>{tr("订阅链接：")}</strong>从代理服务商处复制 Clash/Mihomo
                  格式的 HTTPS
                  订阅地址，粘贴后点击「导入并验证」。未应用代理时使用主机网络下载，已应用时经现有代理下载。
                </li>
                <li>
                  <strong>{tr("本地 YAML：")}</strong>拖入或选择配置文件，也可粘贴 YAML、节点分享链接或 Base64 节点列表，再点击「导入并验证」。
                </li>
                <li>
                  <strong>{tr("手动节点：")}</strong>{tr("支持 HTTP CONNECT、SOCKS5 和 SSH。填写节点名称、服务器地址、端口及认证信息；SSH 可选择密码或私钥认证，再点击「导入并验证」。")}</li>
              </ul>
            </li>
            <li>
              <strong>{tr("选择节点并启用")}</strong>
              <p>
                {standalone ? tr("选择节点后自动应用。") : "导入后选择最终出口，直接点击「应用代理」。"}住宅代理无法从国内连接时，{standalone ? "点击「添加中转」" : "选择「链式代理」"}，在它前面添加可连接的中转节点；节点可以来自不同订阅。首次启用时若环境正在运行，需要重启；后续切换只重建网络连接。
              </p>
            </li>
            <li>
              <strong>{tr("确认可以联网")}</strong>
              <p>
                回到工作台启动环境，等待网络检查通过。以工作台的联网状态为准；「测速」只检测节点延迟。CCBox
                内的浏览器、终端和开发工具会共用所选节点，无需分别配置代理。
              </p>
            </li>
          </ol>
          <div className="proxy-help-notes">
            <strong>{tr("导入失败或无法联网？")}</strong>
            <p>
              订阅地址填写在订阅链接栏。单条分享链接或 Base64 节点列表请粘贴到本地 YAML 的配置栏。
            </p>
            <p>{tr("订阅下载失败时，可检查主机是否能访问订阅地址，或改用本地 YAML。节点不可用时，可尝试其他节点。更换后仍需通过出口 IP 和地区检查。")}</p>
          </div>
        </section>
      )}
      {!initializing && !standalone && (
        <div className="proxy-summary">
          <Server size={22} />
          <div>
            <strong>
              {selected ? `最终出口 · ${selected.name}` : "尚未配置代理节点"}
            </strong>
            {savedRoute.length > 1 && (
              <span className="proxy-current-route">
                当前链路：{savedRoute.map(routeName).join(" → ")}
              </span>
            )}
            <span>
              {proxy.active
                ? proxy.running
                  ? "CCBox 自带核心运行中"
                  : "核心未就绪"
                : "请选择节点后应用，未配置时无法联网"}{" "}
              · 独立端口 {proxy.port}
            </span>
          </div>
          <span className={`proxy-badge ${proxy.network_open ? "online" : ""}`}>
            {proxy.state_label}
          </span>
        </div>
      )}
      {!standalone && proxy.active && status.location && (
        <p className="field-help">
          最近检测出口：{status.location.ip} · {status.location.country}{" "}
          {status.location.city}。联网是否放行以工作台检查状态为准。
        </p>
      )}
      {!proxy.core_available && (
        <div role="alert" className="error-message">{tr("安装包缺少随附代理核心，请重新构建或安装完整 CCBox 应用。")}</div>
      )}
      {!initializing && !standalone && <>
      <p className="field-help">{tr("仅允许经节点转发的 IPv4 TCP 和 DNS；公网 UDP、IPv6、ICMP 持续阻断。切换会关闭旧网络连接并重新检查出口。")}</p>
      <div role="tablist" aria-label={tr("代理管理")} className="proxy-tabs">
        {[
          ["nodes", "节点"],
          ["sources", "订阅"],
          ["connections", "连接"],
          ["diagnostics", "诊断"],
        ].map(([id, label]) => (
          <button
            key={id}
            role="tab"
            aria-selected={tab === id}
            onClick={() => setTab(id)}
          >
            {label}
          </button>
        ))}
      </div>
      </>}
      {tab === "sources" && (
        <>
          {emptySources && (
            <p className="field-help">{tr("添加IP订阅链接、本地 YAML 或手动节点后，即可选择出口。")}</p>
          )}
          {!standalone && (
            <div className="proxy-toolbar">
              <span>
                {proxy.sources.length} 个来源 · {allNodes.length} 个节点
              </span>
              <button
                disabled={busy}
                onClick={() => resetForm({ ...emptyForm })}
              >
                <Plus size={14} />{tr("添加来源")}</button>
            </div>
          )}
          {proxy.sources.map((s) => (
            <div className="proxy-source" key={s.id}>
              <div>
                <strong>{s.name}</strong>
                <small>
                  {s.remote ? s.host : "本地导入"} · {s.nodes.length} 个节点 ·{" "}
                  {s.interval_hours && s.remote
                    ? `每 ${s.interval_hours} 小时更新`
                    : "手动更新"}
                </small>
                {sourceDetails(s)}
                {s.error && (
                  <span className="proxy-source-error">{s.error}</span>
                )}
                {s.skipped?.length > 0 && (
                  <details className="proxy-source-skipped">
                    <summary>{tr("已导入") + " "}{s.nodes.length} 个节点，跳过 {s.skipped.length} 个
                      · 查看原因
                    </summary>
                    <ul>
                      {s.skipped.map((issue) => (
                        <li key={issue.index}>
                          第 {issue.index} 个节点
                          {issue.name && `「${issue.name}」`}
                          {issue.type && `（${issue.type}）`}：{issue.reason}
                        </li>
                      ))}
                    </ul>
                  </details>
                )}
              </div>
              <div className="proxy-source-actions">
                {s.remote && (
                  <button
                    disabled={busy}
                    aria-label={`更新 ${s.name}`}
                    onClick={() =>
                      mutate("refresh", {
                        id: s.id,
                        host_download: hostRefresh,
                      })
                    }
                  >
                    <RefreshCw size={14} />
                  </button>
                )}
                <button
                  disabled={busy || (standalone && Boolean(form))}
                  aria-label={`编辑 ${s.name}`}
                  onClick={() => {
                    if (standalone) pendingFocus.current = "import";
                    resetForm({
                      ...emptyForm,
                      id: s.id,
                      name: s.name,
                      interval_hours: s.interval_hours,
                      remote: s.remote,
                    });
                  }}
                >
                  <Pencil size={14} />
                </button>
                <button
                  disabled={busy || (standalone && Boolean(form))}
                  aria-label={`删除 ${s.name}`}
                  onClick={async () => {
                    if (
                      await onConfirm({
                        title: `删除来源“${s.name}”？`,
                        body: s.nodes.some((n) => n.id === proxy.selected)
                          ? "当前节点来自此来源。删除后 CCBox 会保持离线，直到你选择其他节点。"
                          : "将移除此来源及其节点，本地项目文件不受影响。",
                        confirm: "删除来源",
                      })
                    )
                      mutate("delete", { id: s.id });
                  }}
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))}
          {(!standalone || proxy.sources.some(item => item.remote)) && (
            <details className="proxy-refresh-options" open={!standalone || hostRefresh}>
              <summary>{tr("订阅更新选项")}{hostRefresh && " · 使用主机网络"}</summary>
              <label className="check-line">
                <input
                  type="checkbox"
                  checked={hostRefresh}
                  onChange={(e) => setHostRefresh(e.target.checked)}
                />{tr("手动更新订阅时通过主机网络下载")}</label>
              <p className="field-help">{tr("自动更新始终使用当前配置的代理，不会切换到主机下载。")}</p>
            </details>
          )}
        </>
      )}
      {(form || initializing) && (
        <section className="proxy-import" aria-labelledby="proxy-import-title">
          {initializing ? <div className="proxy-step-heading">
            <h4 id="proxy-import-title" ref={importHeading} tabIndex={-1}>
              <span aria-hidden="true">1</span>{tr(onNext ? "导入订阅" : "导入节点")}</h4>
            {!form && <button type="button" disabled={busy} onClick={openImport}>
              <Plus size={14} />{tr("继续导入")}
            </button>}
          </div> :
          <h4 id="proxy-import-title" ref={showNodes || standalone ? importHeading : undefined} tabIndex={-1}>
            {tr(tab === "nodes" ? "导入来源" : form.id ? "编辑来源" : "添加节点来源")}
          </h4>}
          {form && <>
          {!form.id && (
            <div className="proxy-tabs">
              {[
                ["url", "订阅链接"],
                ["file", "本地 YAML"],
                ["manual", "手动节点"],
              ].map(([id, label]) => (
                <button
                  key={id}
                  type="button"
                  aria-pressed={mode === id}
                  className={mode === id ? "selected" : ""}
                  onClick={() => {
                    setMode(id);
                    setForm({ ...form, name: "", content: "", url: "" });
                  }}
                >
                  {tr(label)}
                </button>
              ))}
            </div>
          )}
          {form.id && (
            <label>{tr("来源名称")}<input
                value={form.name}
                maxLength={100}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </label>
          )}
          {mode === "url" && (!form.id || form.remote) && (
            <>
              <label>
                {tr(form.id ? "新订阅链接（留空保留）" : "订阅链接")}
                <input
                  value={form.url}
                  type="url"
                  aria-label={tr(form.id ? "新订阅链接（留空保留）" : "订阅链接")}
                  autoFocus={initializing && !onNext && !hasNodes && !form.id}
                  autoComplete="off"
                  onChange={(e) =>
                    setForm({ ...form, url: e.target.value })
                  }
                  placeholder="https://example.com/sub/…"
                />
              </label>
              {initializing && !onNext && !hasNodes && <small>{tr("粘贴订阅链接，导入后再选节点。")}</small>}
              {!initializing && <label>{tr("自动更新间隔")}<InlineSelect
                  aria-label={tr("自动更新间隔")}
                  value={form.interval_hours}
                  onValueChange={(next) =>
                    setForm({
                      ...form,
                      interval_hours: Number(next),
                    })
                  }
                >
                  {[
                    [0, "仅手动更新"],
                    [1, "每小时"],
                    [6, "每 6 小时"],
                    [24, "每天"],
                    [168, "每周"],
                  ].map(([v, label]) => (
                    <option value={v} key={v}>
                      {label}
                    </option>
                  ))}
                </InlineSelect>
              </label>}
              {!form.id && (
                <p className="field-help">
                  {proxy.active ? "通过当前应用的代理下载订阅。" : "通过主机网络下载订阅。"}
                </p>
              )}
            </>
          )}
          {mode === "file" && !form.id && (
            <>
            <ProxyYAMLInput
              content={form.content}
              disabled={busy}
              onReadingChange={setReadingFile}
              onContentChange={(content) =>
                setForm((old) => ({ ...(old ?? emptyForm), content }))
              }
              onFileRead={(value, content) =>
                setForm((old) => ({
                  ...(old ?? emptyForm),
                  content,
                  name: sourceName(value.name.replace(/\.[^.]+$/, ""), "本地 YAML"),
                  interval_hours: 0,
                }))
              }
            />
            <button type="button" disabled={busy} onClick={scanLocalSources}>{tr("查找本机代理配置")}</button>
            {localSources?.length === 0 && <p className="field-help" role="status">未找到本机代理配置，可继续选择文件或粘贴配置。</p>}
            {localSources?.map((entry) => <div className="field-row" key={entry.id}>
              <span>{entry.client} · {entry.name} · {entry.error || `${entry.nodes} 个节点`}</span>
              <button type="button" disabled={busy || !entry.nodes || Boolean(entry.error)} onClick={() => mutate("import", { local_id: entry.id })}>{tr("导入此配置")}</button>
            </div>)}
            </>
          )}
          {mode === "manual" && !form.id && (
            <>
              <div className="field-row">
                <label>{tr("节点名称")}<input
                    value={manual.name}
                    onChange={(e) =>
                      setManual({ ...manual, name: e.target.value })
                    }
                  />
                </label>
                <label>{tr("协议")}<InlineSelect
                    inline
                    aria-label={tr("协议")}
                    value={manual.type}
                    onValueChange={(next) =>
                      setManual({
                        ...manual,
                        type: next,
                        port: manual.port === (manualSSH ? "22" : "1080")
                          ? next === "ssh" ? "22" : "1080"
                          : manual.port,
                      })
                    }
                  >
                    <option value="socks5">SOCKS5</option>
                    <option value="http">HTTP CONNECT</option>
                    <option value="ssh">SSH</option>
                  </InlineSelect>
                </label>
              </div>
              <div className="field-row">
                <label>{tr("服务器")}<input
                    value={manual.server}
                    onChange={(e) =>
                      setManual({ ...manual, server: e.target.value })
                    }
                    placeholder={tr("域名或 IP")}
                  />
                </label>
                <label>{tr("端口")}<input
                    type="number"
                    min="1"
                    max="65535"
                    value={manual.port}
                    onChange={(e) =>
                      setManual({ ...manual, port: e.target.value })
                    }
                  />
                </label>
              </div>
              {manualSSH && (
                <label>{tr("认证方式")}<InlineSelect
                    inline
                    aria-label={tr("认证方式")}
                    value={manual.sshAuth}
                    onValueChange={(next) => setManual({
                      ...manual, sshAuth: next,
                      ...(next !== manual.sshAuth ? { password: "", privateKey: "", passphrase: "" } : {}),
                    })}
                  >
                    <option value="password">{tr("密码")}</option>
                    <option value="private-key">{tr("私钥")}</option>
                  </InlineSelect>
                </label>
              )}
              <div className="field-row">
                <label>
                  {manualSSH ? "用户名（必填）" : "用户名"}
                  <input
                    value={manual.username}
                    autoComplete="off"
                    onChange={(e) =>
                      setManual({ ...manual, username: e.target.value })
                    }
                  />
                </label>
                {(!manualSSH || manual.sshAuth === "password") && <label>
                  {manualSSH ? "密码（必填）" : "密码"}
                  <input
                    type="password"
                    value={manual.password}
                    autoComplete="new-password"
                    onChange={(e) =>
                      setManual({ ...manual, password: e.target.value })
                    }
                  />
                </label>}
              </div>
              {manualSSH && <>
                {manual.sshAuth === "private-key" && <>
                  <label>{tr("私钥内容（必填）")}<textarea
                      aria-label={tr("私钥内容（必填）")}
                      value={manual.privateKey}
                      rows={7}
                      spellCheck={false}
                      autoComplete="off"
                      autoCapitalize="none"
                      onChange={(e) => setManual({ ...manual, privateKey: e.target.value })}
                      placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                    />
                  </label>
                  <p className="field-help">{tr("粘贴完整 PEM / OpenSSH 私钥内容，不支持填写本机文件路径。")}</p>
                  <label>{tr("私钥口令（可选）")}<input
                      type="password"
                      value={manual.passphrase}
                      autoComplete="new-password"
                      onChange={(e) => setManual({ ...manual, passphrase: e.target.value })}
                    />
                  </label>
                </>}
                <label>{tr("服务器公钥（可选，建议填写）")}<textarea
                    aria-label={tr("服务器公钥（可选，建议填写）")}
                    value={manual.hostKey}
                    rows={2}
                    spellCheck={false}
                    autoCapitalize="none"
                    onChange={(e) => setManual({ ...manual, hostKey: e.target.value })}
                    placeholder="ssh-ed25519 AAAA…"
                  />
                </label>
                <p className="field-help">{tr("填写可信的服务器公钥以核对服务器身份，每行一条；留空时不校验服务器身份。SSH 仅转发 TCP。")}</p>
              </>}
            </>
          )}
          {formError && (
            <div role="alert" className="error-message">
              <SafetyMessage message={formError} />
            </div>
          )}
          <div className="proxy-form-actions">
            {((tab === "sources" && (!emptySources || hasFormDraft)) || hasNodes) && (
              <button type="button" disabled={busy} onClick={closeImport}>{tr("取消")}</button>
            )}
            <button
              className="primary"
              disabled={
                busy ||
                readingFile ||
                (!form.id &&
                  (mode === "url"
                    ? !form.url.trim()
                    : mode === "file"
                      ? !form.content.trim()
                      : !manualValid))
              }
              onClick={submit}
            >
              {tr(form.id ? "保存来源" : onNext && mode === "url" ? "导入订阅" : "导入并验证")}
            </button>
          </div>
          </>}
        </section>
      )}
    </>
  );
  if (onNext) {
    const proceed = async () => {
      if (selecting.current || busy || nextDisabled || !routeValid || !proxy.core_available) return;
      selecting.current = true;
      setError("");
      try {
        const updated = await applyRoute(route);
        if (!updated || !alive.current) return;
        if (!updated.active || updated.selected !== route.at(-1) || updated.route_error ||
            JSON.stringify(updated.route?.length ? updated.route : [updated.selected]) !== JSON.stringify(route)) {
          throw new Error(updated.route_error || tr("线路未生效，请重新选择节点。"));
        }
        await onNext(updated);
      } catch (e) {
        if (alive.current) setError(e.message);
      } finally { selecting.current = false; }
    };
    return <div className="proxy-manager proxy-initializing cc-first-route">
      {sourcesPanel}
      {notice && <div className="proxy-notice" role="status"><Check size={15}/>{notice}</div>}
      {hasNodes && !form && <div className="proxy-node-heading">
        <h4 ref={nodeHeading} tabIndex={-1}><span aria-hidden="true">2</span>{tr("选择节点")}</h4>
        <InlineSelect aria-label={tr("选择节点")} value={routeValid ? route.at(-1) : ""} disabled={busy}
          onValueChange={id => { setRouteDraft([id]); setError(""); }}>
          <option value="" disabled>{tr("请选择节点")}</option>
          {proxy.sources.map(src => <optgroup key={src.id} label={src.name}>
            {src.nodes.map(node => <option key={node.id} value={node.id}>{node.name}</option>)}
          </optgroup>)}
        </InlineSelect>
        <button className="cc-install-action" type="button" disabled={busy || nextDisabled || !routeValid || !proxy.core_available} onClick={proceed}>
          {pending === "route" ? <LoaderCircle size={16} className="spin"/> : <ArrowRight size={16}/>}{tr("下一步")}
        </button>
      </div>}
      {!busy && hasNodes && !form && (!proxy.core_available || nextDisabled) && <p role="status" className="field-help">
        {!proxy.core_available ? tr("代理核心不可用，请检查 CCBox 安装文件后重试。") : nextReason || tr("正在检查环境，请稍候。")}
      </p>}
      {pending && <div className="proxy-progress" role="status">{tr(pending === "route" ? "正在应用节点…" : "正在导入并验证…")}</div>}
      {error && <div role="alert" className="error-message"><SafetyMessage message={error}/></div>}
    </div>;
  }
  return (
    <div className={initializing ? "proxy-manager proxy-initializing" : "proxy-manager"}>
      {standalone ? <>
        <ExitWorkspace info={exitInfo} proxy={proxy} status={status} onConfirm={onConfirm}
          nodes={allNodes} busy={busy} panel={panel} choose={setLinePanel} routeChanged={routeChanged}
          editing={hasFormDraft} onDirty={setExitDirty} restore={record => {
            setRouteDraft([...record.route]);
            setLinePanel("nodes");
            pendingFocus.current = "nodes";
          }} />
        {panel === "sources" && <section className="cc-subscriptions" aria-labelledby="proxy-source-title">
          {sourcesPanel}
        </section>}
      </> : sourcesPanel}
      {showNodes && (hasNodes || initializing || standalone) && (
        <section className="proxy-node-section" aria-labelledby="proxy-node-select-title">
          <div className="proxy-node-heading">
            <h4 id="proxy-node-select-title" ref={nodeHeading} tabIndex={-1}>
              {initializing ? <><span aria-hidden="true">2</span>{tr("配置代理")}</> : tr(standalone ? "节点" : "选择节点")}
            </h4>
            {standalone && <>
              <span className="cc-line-count">{allNodes.length} 个节点</span>
              <span className={`proxy-badge ${proxy.network_open ? "online" : ""}`}>{proxy.network_open ? "已联网" : !status.vm_running ? "环境未启动" : proxy.state_label}</span>
            </>}
            {!initializing && !standalone && !showInlineImport && (
              <button type="button" disabled={busy} onClick={openImport}>
                <Plus size={14} />{tr("添加来源")}</button>
            )}
          </div>
          {!hasNodes && <p className="field-help">导入节点后，在这里选择出口并应用。</p>}
          {hasNodes && (
          <section
            className="proxy-route"
            aria-labelledby={initializing ? "proxy-node-select-title" : standalone ? undefined : "proxy-route-title"}
            aria-label={standalone ? tr("选择出口") : undefined}
          >
            {!initializing && !standalone && (
              <div className="proxy-route-heading">
                <div>
                  <h4 id="proxy-route-title">{tr("配置连接方式")}</h4>
                  <p>{tr("直接使用一个出口，或经中转连接住宅代理。")}</p>
                </div>
                <div
                  className="proxy-route-mode"
                  role="group"
                  aria-label={tr("连接方式")}
                >
                  <button
                    type="button"
                    aria-pressed={route.length === 1}
                    disabled={busy}
                    onClick={() => setRouteDraft([route.at(-1)])}
                  >{tr("单节点")}</button>
                  <button
                    type="button"
                    aria-pressed={route.length > 1}
                    disabled={busy}
                    onClick={() => {
                      if (route.length === 1) setRouteDraft(["", route[0]]);
                    }}
                  >{tr("链式代理")}</button>
                </div>
              </div>
            )}
            <ol className="proxy-route-hops">
              {route.map((id, index) => {
                const final = index === route.length - 1;
                const label = final
                  ? "最终出口"
                  : `中转节点${route.length > 2 ? ` ${index + 1}` : ""}`;
                return (
                  <li
                    key={index}
                    className={`proxy-route-hop ${final ? "is-exit" : ""}`}
                  >
                    <span className="proxy-hop-number" aria-hidden="true">
                      {index + 1}
                    </span>
                    <div className="proxy-hop-control">
                      <label htmlFor={`proxy-hop-${index}`}>{label}</label>
                      <InlineSelect
                        id={`proxy-hop-${index}`}
                        aria-label={label}
                        value={id}
                        disabled={busy}
                        onValueChange={(next) => updateHop(index, next)}
                      >
                        <option value="" disabled>
                          请选择{label}
                        </option>
                        {Boolean(id) &&
                          !allNodes.some((n) => n.id === id) && (
                            <option value={id} disabled>{tr("节点已被移除，请重新选择")}</option>
                          )}
                        {proxy.sources.map((src) => (
                          <optgroup key={src.id} label={src.name}>
                            {src.nodes.map((n) => (
                              <option
                                key={n.id}
                                value={n.id}
                                disabled={route.some(
                                  (hop, i) => i !== index && hop === n.id,
                                )}
                              >
                                {n.name}
                              </option>
                            ))}
                          </optgroup>
                        ))}
                      </InlineSelect>
                      {final && !standalone && <small>{tr("目标网站看到此节点的出口 IP")}</small>}
                    </div>
                    {!final && (
                      <button
                        className="icon-button proxy-hop-remove"
                        type="button"
                        disabled={busy}
                        aria-label={`移除${label}`}
                        title={`移除${label}`}
                        onClick={() =>
                          setRouteDraft(route.filter((_, i) => i !== index))
                        }
                      >
                        <X size={15} />
                      </button>
                    )}
                  </li>
                );
              })}
            </ol>
            {(initializing || standalone || route.length > 1) && route.length < allNodes.length && (
              <button
                type="button"
                className="proxy-route-add"
                disabled={busy || route.length >= allNodes.length}
                onClick={() =>
                  setRouteDraft([...route.slice(0, -1), "", route.at(-1)])
                }
              >
                <Plus size={14} />{tr("添加中转")}</button>
            )}
            {((!initializing && !standalone) || route.length > 1) && routePreview}
            <div className="proxy-route-actions">
              <span aria-live="polite">
                {routeChanged ? <><b>{previous || tr("尚未设置")} → {target}</b> · {tr("尚未生效")}
                  {status.vm_running && proxy.active && <small> 切换后网络将重新连接，终端保留。</small>}</>
                  : proxy.active ? standalone && previous
                    ? tr("已保存 {0}", previous) + " · " + tr(proxy.network_open ? "已联网" : status.vm_running ? "外网已关闭" : "环境未启动")
                    : tr(proxy.network_open ? "当前配置已应用" : "线路已保存，外网未开启")
                  : tr(standalone ? "选择节点后自动应用。" : "选择完成后应用代理")}
              </span>
              <div>
                {undoRoute}
                {standalone && safeRoute(fallback, proxy) && !routeChanged && !proxy.network_open &&
                  JSON.stringify(fallback) !== JSON.stringify(savedRoute) &&
                  <button type="button" disabled={busy} onClick={() => setRouteDraft([...fallback])}>{tr("恢复上次线路")} · {fallback.map(routeName).join(" → ")}</button>}
                {(!standalone || routeChanged && routeValid || Number(port) !== proxy.port) && <button
                  type="button"
                  className={routeChanged || !proxy.active ? "primary" : ""}
                  disabled={busy || !proxy.core_available || !routeValid}
                  onClick={() => applyRoute(route)}
                >
                  {pending === "route" ? (
                    <LoaderCircle size={14} className="spin" />
                  ) : !routeChanged && proxy.active ? (
                    <RefreshCw size={14} />
                  ) : (
                    <Check size={14} />
                  )}
                  {tr(standalone && routeChanged && proxy.active ? "确认切换线路" : routeChanged || !proxy.active ? "应用代理" : "重新应用")}
                </button>}
              </div>
            </div>
            {routeError}
            {error && (
              <div role="alert" className="error-message">
                <SafetyMessage message={error} />
              </div>
            )}
          </section>
          )}
          {!initializing && hasNodes && <>
          {!standalone && <h4>{tr("可用节点")}</h4>}
          <div className="proxy-toolbar">
            <label className="proxy-search">
              <Search size={15} />
              <input
                aria-label={tr("搜索节点")}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={tr("搜索节点、来源或协议")}
              />
            </label>
            <InlineSelect
              aria-label={tr("节点来源")}
              value={source}
              onValueChange={(next) => { setSource(next); setRegion(""); }}
            >
              <option value="">{tr("全部来源")}</option>
              {proxy.sources.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </InlineSelect>
            {regions.length > 1 && <InlineSelect aria-label={tr("节点地区")}
              value={selectedRegion?.code ?? ""} onValueChange={setRegion}>
              <option value="">{tr("全部地区")}</option>
              {regions.map(({ code, label, nodes }) =>
                <option key={code} value={code}>{label} ({nodes.length})</option>)}
            </InlineSelect>}
            <button
              className="proxy-test-all"
              disabled={pending !== "delay" && (busy || !proxy.running || !nodes.length)}
              aria-label={pending === "delay" ? tr("停止测速") : undefined}
              title={pending === "delay" ? tr("停止测速") : tr("检测 HTTP 往返延迟，通常不含建连开销，不代表网页首开耗时")}
              onClick={event => {
                if (event.altKey && !measuring.current) setByDelay(current => !current);
                else measure(timingSelection(nodes, delays, event.shiftKey));
              }}
            >
              <Activity size={16} />{tr(pending === "delay" ? "测速中…" : "全部测速")}</button>
          </div>
          <div className="proxy-node-list proxy-node-results">
            {nodes.map((n) => (
              <div
                className={`proxy-node ${n.id === route.at(-1) ? "selected" : ""}`}
                key={n.id}
              >
                <button
                  className="proxy-node-choice"
                  disabled={
                    busy ||
                    !proxy.core_available ||
                    route.slice(0, -1).includes(n.id)
                  }
                  title={
                    route.slice(0, -1).includes(n.id)
                      ? "此节点已用作中转"
                      : standalone ? tr("选择节点后自动应用。") : "选为最终出口，点击应用代理后生效"
                  }
                  onClick={() => updateHop(route.length - 1, n.id)}
                  aria-pressed={n.id === route.at(-1)}
                  aria-label={`选择节点 ${n.name}`}
                >
                  <span className="proxy-radio">
                    {n.id === route.at(-1) && <Check size={12} />}
                  </span>
                  <span>
                    <strong>{n.name}</strong>
                    <small>
                      {n.source} · {n.type.toUpperCase()}
                    </small>
                  </span>
                </button>
                <div className="proxy-node-details">
                  {savedRoute.includes(n.id) && (
                    <span className="proxy-node-role">
                      {n.id === proxy.selected ? proxy.network_open ? "当前出口" : "已保存出口" : "当前中转"}
                    </span>
                  )}
                  <span className="proxy-delay" title={delays[n.id]?.target ? tr("测速目标 {0}", delays[n.id].target) : undefined}>
                    {delays[n.id]?.label || "未测速"}
                  </span>
                </div>
                <button
                  className="proxy-test-node"
                  aria-label={`测速 ${n.name}`}
                  title={tr("检测此节点到 www.gstatic.com 的 HTTP 往返延迟，通常不含建连开销，不代表网页首开耗时")}
                  disabled={busy || !proxy.running}
                  onClick={() => measure([n.id])}
                >
                  <Activity size={15} />{tr("测速")}
                </button>
              </div>
            ))}
            {!nodes.length && (
              <p className="field-help">{tr("没有符合搜索条件的节点。")}</p>
            )}
          </div>
          </>}
        </section>
      )}
      {tab === "connections" && (
        <>
          <div className="proxy-metrics">
            <span>{tr("上传") + " "}<strong>{bytes(rates.up)}/s</strong>
              <small>{tr("累计") + " "}{bytes(connections.uploadTotal)}</small>
            </span>
            <span>{tr("下载") + " "}<strong>{bytes(rates.down)}/s</strong>
              <small>{tr("累计") + " "}{bytes(connections.downloadTotal)}</small>
            </span>
          </div>
          <p className="field-help">{tr("显示当前核心的连接与流量，包含 CCBox 自身检测请求；重启核心后累计值重置。")}</p>
          <div className="proxy-node-list">
            {connections.connections.map((c) => (
              <div className="proxy-connection" key={c.id}>
                <span>
                  {c.host}:{c.port}
                  <small>{c.network}</small>
                </span>
                <small>
                  ↑ {bytes(c.upload)} · ↓ {bytes(c.download)}
                </small>
              </div>
            ))}
            {!connections.connections.length && (
              <p className="proxy-empty">{tr("暂无活动连接")}</p>
            )}
          </div>
        </>
      )}
      {tab === "diagnostics" && (
        <>
          <p className="field-help">
            随附核心 {proxy.version || "未运行"}。以下为 CCBox
            状态摘要；含凭据风险的核心原始日志不向页面公开。
          </p>
          <div className="proxy-diagnostics" role="log">
            {logs.map((line, i) => (
              <div key={i}>{line}</div>
            ))}
          </div>
          <label>{tr("独立代理端口")}<input
              type="number"
              min="1024"
              max="65535"
              value={port}
              onChange={(e) => {
                portDirty.current = true;
                setPort(e.target.value);
              }}
            />
          </label>
          <div className="proxy-toolbar">
            <button
              disabled={busy || !selected}
              onClick={async () => {
                if (
                  Number(port) !== proxy.port &&
                  status.vm_running &&
                  !(await onConfirm({
                    title: "更换代理端口并重启环境？",
                    body: "端口变化需要重启环境，当前终端会结束。",
                    confirm: "更换并重启",
                  }))
                )
                  return;
                mutate("restart", { port: Number(port) });
              }}
            >
              <RefreshCw size={14} />{tr("应用端口并重启核心")}</button>
            <button
              disabled={busy || !proxy.running}
              onClick={() => mutate("stop")}
            >
              <Square size={14} />{tr("停止核心")}</button>
          </div>
          <p className="field-help">{tr("CCBox 不设置系统代理或主机 TUN。本机其他代理的 TUN 仍可能影响核心出站，需要结合实际路由验证。")}</p>
        </>
      )}
      {pending && (
        <p className="proxy-progress" role="status">
          <LoaderCircle size={14} className="spin" />
          {pending === "delay"
            ? "正在检测节点延迟…"
            : status.job?.message || "正在处理…"}
        </p>
      )}
      {error && !(showNodes && hasNodes) && (
        <div role="alert" className="error-message">
          <SafetyMessage message={error} />
        </div>
      )}
      {notice && (
        <p role="status" className="proxy-notice">
          <Check size={14} />
          {notice}
        </p>
      )}
    </div>
  );
}
