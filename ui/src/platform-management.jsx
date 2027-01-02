import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Download, RefreshCw } from "lucide-react";
import { api } from "./api";
import { clientStorageKey } from "./client-context.mjs";
import { platformLinks, platformStorageKey, providerNames, visiblePlatforms } from "./client-view-state.mjs";
import { LauncherArt } from "./launcher-art";
import { translate as tr } from "./message-catalog.mjs";
import "./platform-management.css";

// Only reconcile a request we submitted for this environment. A guest may
// already contain preinstalled apps, which must not opt the user in.
function resume(key, job) {
  try {
    const saved = JSON.parse(sessionStorage.getItem(key + ":job"));
    if (job?.id && saved?.id === job.id && ["install","remove"].includes(saved.action) && platformLinks.some(p => p.id === saved.provider)) return saved;
  } catch { /* Storage may be restricted. */ }
  return null;
}

function readSelection(key) {
  try {
    const saved = JSON.parse(localStorage.getItem(key));
    return platformLinks.map(link => link.id).filter(id => Array.isArray(saved) && saved.includes(id));
  } catch { return []; }
}

export function usePlatformLibrary({status, system, active, available, confirm, notify}) {
  const key = clientStorageKey(platformStorageKey(status, system));
  const [selected, setSelected] = useState([]);
  const [claudeHidden, setClaudeHidden] = useState(false);
  const [desktop, setDesktop] = useState(null);
  const [revision, refresh] = React.useReducer(value => value + 1, 0);
  const [install, setInstall] = useState(null);
  const current = useRef(key);
  const selection = useRef(selected);
  const job = status?.job;
  const mac = system === "macos";
  const unsupported = system === "windows-remote";
  const canInstall = !mac && !system?.startsWith("windows");
  useLayoutEffect(() => {
    current.current = key;
    try { setClaudeHidden(localStorage.getItem(key + ":hide-claude") === "true"); }
    catch { setClaudeHidden(false); }
    selection.current = readSelection(key);
    setSelected(selection.current);
    setDesktop(null);
    setInstall(resume(key, job));
    return () => { current.current = null; };
  }, [key]);

  const select = (id, enabled) => {
    if (current.current !== key) return;
    const next = selection.current.filter(item => item !== id);
    if (enabled) next.push(id);
    selection.current = next;
    setSelected(next);
    try { localStorage.setItem(key, JSON.stringify(next)); }
    catch { notify(tr("无法保存侧栏设置，本次选择仅在当前窗口生效。")); }
  };

  // The default shortcut is independent of the last confirmed installation
  // used by offline account management.
  const toggleShortcut = (id, enabled) => {
    if (id !== "claude") return select(id,enabled);
    if (current.current !== key) return;
    setClaudeHidden(!enabled);
    try { localStorage.setItem(key + ":hide-claude", String(!enabled)); }
    catch { notify(tr("无法保存侧栏设置，本次选择仅在当前窗口生效。")); }
  };

  // Only a fresh, authoritative read can retire an old shortcut. During
  // installation the previous catalog may still say the app is missing.
  const reconcile = row => {
    if (!row || row.pending || row.unavailable || typeof row.installed !== "boolean") return;
    const recorded = selection.current.includes(row.provider);
    // The default Desktop can also be installed from its own toolbar.
    if (row.provider === "claude" && row.installed && !recorded) select("claude",true);
    else if (recorded && !row.installed) select(row.provider,false);
  };
  const clearJob = () => {
    try { sessionStorage.removeItem(key + ":job"); } catch { /* In-memory only. */ }
    setInstall(null);
  };
  const track = (provider, action, id) => {
    if (key !== current.current) return;
    const request = {provider, action, id};
    try { sessionStorage.setItem(key + ":job", JSON.stringify(request)); } catch { /* In-memory only. */ }
    if (provider === "claude") {
      setDesktop(null);
      setInstall({...request, previous: job?.id});
      return;
    }
    // The AI client hook reconciles missed status updates via its job receipt.
    return result => {
      if (current.current !== key) return;
      clearJob();
      if (result === "complete") select(provider, action === "install");
    };
  };

  // Claude Desktop uses its own API. Keep tracking a submitted install even
  // after leaving this page. Never launch the application to check its state.
  const finished = install && install.id && job?.id === install.id && !job.running;
  const checkInstall = Boolean(finished && install.provider === "claude" && !job.error && !job.canceled);
  const inspect = available && !unsupported && !job?.running && (active || checkInstall);
  useEffect(() => {
    if (!inspect) return;
    let live = true;
    const options = {signal:AbortSignal.timeout(15000)};
    const request = mac ? api("/macos/claude/window", {action:"status"}, "POST", {}, options)
      : api("/claude-desktop", undefined, "GET", {}, options);
    request.then(info => {
      if (!live) return;
      if (typeof info?.installed !== "boolean" || info.error) return setDesktop({unavailable:true});
      reconcile({provider:"claude", installed:info.installed});
      setDesktop(info);
    }).catch(() => { if (live) setDesktop({unavailable:true}); });
    return () => { live = false; };
  }, [inspect, mac, key, revision, job?.id, checkInstall]);

  useEffect(() => {
    if (!install?.id) return;
    if (finished) {
      if (checkInstall && !desktop) return;
      if (!job.error && !job.canceled && (!checkInstall || desktop.installed)) {
        select(install.provider, install.action === "install");
        if (checkInstall) toggleShortcut("claude",true);
      }
      clearJob();
    } else if (job?.id !== install.previous && job?.id !== install.id) {
      clearJob();
    } else if (job?.id !== install.id) {
      const timer = setTimeout(clearJob, 15000);
      return () => clearTimeout(timer);
    }
  }, [install, finished, desktop, job?.id, job?.error, job?.canceled, checkInstall, key]);

  const download = async () => {
    if (!available || !canInstall || install || job?.running || !await confirm({
      title:tr("下载并安装 Claude Desktop？"),
      body:tr("将在当前环境安装 Claude Desktop，安装成功后自动添加到侧栏。"),
      confirm:tr("下载并安装"),
    }) || key !== current.current) return;
    setInstall({previous:job?.id});
    try {
      const result = await api("/claude-desktop/install", {}, "POST", {}, {signal:AbortSignal.timeout(20000)});
      if (key !== current.current) return;
      if (!result?.id) throw new Error(tr("任务状态已变化，请检查客户端。"));
      track("claude", "install", result.id);
    } catch (e) {
      if (key !== current.current) return;
      setInstall(null);
      notify(e.message);
    }
  };
  const visible = rows => visiblePlatforms(selected, rows, claudeHidden);
  return {key, desktop, reconcile, track, unsupported, canInstall, available, toggleShortcut, selected, visible, download, refresh, installing:Boolean(install)};
}

export function PlatformManager({ai, library}) {
  const busy = ai.busy || library.installing;
  const shortcuts = library.visible(ai.rows);
  return <section className="platform-manager">
    <header>
      <p>{tr("Claude 默认显示在侧栏，其他平台安装后显示。移除入口会保留应用和账号资料。")}</p>
      <button disabled={!library.available || busy} onClick={() => { library.refresh(); void ai.refresh(); }}>
        <RefreshCw size={15}/>{tr("刷新")}</button>
    </header>
    {!library.available ? <p role="status">{tr("请先启动 CCBox 环境")}</p> :
      ai.error ? <p role="status">{ai.error}</p> : !ai.online && <p role="status">{tr("请先连接线路，再下载客户端。")}</p>}
    {platformLinks.map(({id,name}) => {
      const claude = id === "claude";
      const row = claude ? library.desktop : ai.rows.find(item => item.provider === id);
      const label = providerNames[id] || name;
      const added = shortcuts.includes(id);
      const shortcutButton = <button disabled={busy} onClick={() => library.toggleShortcut(id,!added)}>
        {tr(added ? "从侧栏移除" : "添加到侧栏")}</button>;
      const plan = row?.plan?.id && !row.plan.removeOnly && row.plan;
      let message, action;
      if (!library.available) message = tr("等待环境就绪");
      else if (claude ? library.unsupported : ai.disabled || (!ai.enabled && !ai.probing && !ai.error))
        message = tr("当前系统不支持");
      else if (row?.unavailable || (!claude && ai.error)) message = tr("暂时无法核实此应用，请稍后刷新。");
      else if (!row) message = tr("正在读取…");
      else if (row.external) message = tr("检测到自行安装的应用，CCBox 不接管此安装。");
      else if (row.pending) {
        message = tr("上次安装未完成，核实并修复后才能使用。");
        const disabled = busy || !ai.online || Boolean(row.session);
        action = <>
          <button disabled={disabled} onClick={() => ai.maintain(row,"check")}>{tr(plan ? "重新检查" : "检查安装包")}</button>
          {plan && <button className="primary" disabled={disabled}
            onClick={() => ai.maintain(row,!row.installed ? "install" : plan.canUpdate ? "update" : "repair")}>
            {tr(!row.installed ? "下载并安装" : plan.canUpdate ? "更新应用" : "修复应用")}</button>}
        </>;
      } else if (row.installed) {
        message = [tr("已安装"), row.version, added && tr("已添加到侧栏")].filter(Boolean).join(" · ");
        action = shortcutButton;
      } else if (claude && !library.canInstall) message = tr("请先在当前系统中安装 Claude Desktop。");
      else {
        message = plan ? [plan.version,plan.summary].filter(Boolean).join(" · ") : tr("未安装");
        const disabled = busy || !ai.online || Boolean(row.session);
        action = <>
          {plan && <button disabled={disabled} onClick={() => ai.maintain(row,"check")}>{tr("重新检查")}</button>}
          <button className="primary" disabled={disabled}
            onClick={claude ? library.download : () => ai.maintain(row,plan ? "install" : "check")}>
            <Download size={15}/>{tr(plan ? "下载并安装" : "下载")}</button>
        </>;
      }
      if (claude && !row?.installed) action = <>{shortcutButton}{action}</>;
      else if (added && !action && (!row || row.unavailable || !library.available)) action = shortcutButton;
      return <article key={id} aria-label={label}>
        <LauncherArt kind={id}/>
        <div className="platform-detail"><h2>{label}</h2><p>{message}</p></div>
        {action && <div className="platform-actions">{action}</div>}
      </article>;
    })}
  </section>;
}
