import React, { useCallback, useEffect, useRef, useState } from "react";
import { ArrowDownToLine, RefreshCw } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { native, nativeAvailable } from "./api";

const activePhases = new Set(["checking", "downloading", "downloaded", "verifying", "installing"]);
const checkInterval = 15 * 60 * 1000;
const retryInterval = 5 * 60 * 1000;
const reminderKey = "ccbox:update-reminder";

function readReminder() {
  try { return JSON.parse(localStorage.getItem(reminderKey)); }
  catch { return null; }
}

function openInstaller(version) {
  return native("appReference", { kind: "update-installer", version });
}

export function useAppUpdates() {
  const [automatic, setAutomatic] = useState(() => {
    try { return localStorage.getItem("ccbox:update-auto") !== "off"; } catch { return true; }
  });
  // Native status is a startup snapshot. Linux does not persist a check
  // result there, so changing the timer must not replace the selected version.
  const autoRef = useRef(automatic);
  const [lastChecked, setLastChecked] = useState(null);
  const [requesting, setRequesting] = useState(false);
  const [state, setState] = useState({ phase: "idle", message: "" });
  const [startupFailure, setStartupFailure] = useState("");
  const [retryClock, setRetryClock] = useState(Date.now);
  const retryAt = Date.parse(state.retryAt || "");
  const coolingDown = state.phase === "failed" && retryAt > Date.now();
  const current = useRef(state);
  current.current = state;
  const requestPending = useRef(false);
  const lastCheck = useRef(0);
  const available = nativeAvailable();
  const run = useCallback(async (operation) => {
    if (!available || requestPending.current || activePhases.has(current.current.phase)) return;
    if (["check", "install"].includes(operation) && Date.parse(current.current.retryAt || "") > Date.now()) return;
    requestPending.current = true;
    setRequesting(true);
    if (operation === "check") lastCheck.current = Date.now();
    const version = operation === "install" ? current.current.latestVersion : undefined;
    if (operation === "install") setState(previous => ({ ...previous, phase: "checking" }));
    try {
      const next = await native("appUpdate", { operation, version });
      if (next?.phase) {
        setState(next);
        if (operation === "check" && next.phase !== "checking") setLastChecked(Date.now());
      }
    } catch (error) {
      setState(previous => ({ ...previous, phase: "failed", message: error.message, retryable: true }));
    } finally { requestPending.current = false; setRequesting(false); }
  }, [available]);

  useEffect(() => {
    if (!coolingDown) return;
    const timer = setTimeout(() => setRetryClock(Date.now()), Math.min(60000, retryAt - Date.now()));
    return () => clearTimeout(timer);
  }, [coolingDown, retryAt, retryClock]);

  useEffect(() => {
    if (!available) return;
    let live = true;
    const receive = event => {
      if (event.detail?.phase) {
        if (["manual", "available", "current"].includes(event.detail.phase)) setLastChecked(Date.now());
        setState(event.detail);
      }
    };
    const check = () => {
      if (!autoRef.current || document.visibilityState === "hidden" || window.cageWindowVisible === false) return;
      const phase = current.current.phase;
      const interval = ["failed", "waiting"].includes(phase) ? retryInterval : checkInterval;
      const deadline = phase === "failed" && Number.isFinite(Date.parse(current.current.retryAt || ""))
        ? Date.parse(current.current.retryAt) : lastCheck.current + interval;
      if (["idle", "current", "failed", "waiting", "available", "manual"].includes(phase) && Date.now() >= deadline) void run("check");
    };
    window.addEventListener("cage-app-update", receive);
    window.addEventListener("focus", check);
    window.addEventListener("cage-window-visibility", check);
    document.addEventListener("visibilitychange", check);
    (async () => {
      try {
        const next = await native("appUpdate", { operation: "status" });
        if (!live) return;
        if (next?.phase === "failed") setStartupFailure(next.message || "上次应用更新未完成");
        if (next?.phase) { current.current = next; setState(next); }
        if (autoRef.current && (!next || ["idle", "current", "failed", "waiting", "manual"].includes(next.phase))) void run("check");
      } catch (error) {
        if (live) setState({ phase: "failed", message: error.message, retryable: true });
      }
    })();
    const timer = setInterval(check, 60 * 1000);
    return () => {
      live = false;
      clearInterval(timer);
      window.removeEventListener("cage-app-update", receive);
      window.removeEventListener("focus", check);
      window.removeEventListener("cage-window-visibility", check);
      document.removeEventListener("visibilitychange", check);
    };
  }, [available, run]);
  useEffect(() => {
    if (!startupFailure) return;
    const timer = setTimeout(() => setStartupFailure(""), 8000);
    return () => clearTimeout(timer);
  }, [startupFailure]);
  const toggleChecks = enabled => {
    autoRef.current = enabled;
    setAutomatic(enabled);
    if (enabled && !current.current.latestVersion) void run("check");
    try { localStorage.setItem("ccbox:update-auto", enabled ? "on" : "off"); } catch { /* this window only */ }
  };
  return { state, run, available, startupFailure, coolingDown, requesting, lastChecked, automatic, toggleChecks };
}

// Older bridges may retain an earlier error or release note on retry.
function downloadLabel(state) {
  switch (state.message) {
    case "正在下载增量补丁":
    case "正在重建并校验宿主程序":
    case "增量更新未完成，正在下载完整宿主包":
    case "连接中断，正在从已下载的位置继续":
      return tr(state.message);
    default:
      return tr("正在下载更新");
  }
}

export function UpdateCenter({ updates }) {
  const [error, setError] = useState("");
  if (!updates?.available) return null;
  const { state, run, lastChecked, requesting, automatic, toggleChecks, coolingDown } = updates;
  const manual = state.phase === "manual";
  const busy = requesting || activePhases.has(state.phase);
  return <div className="cc-service-block">
    <h4>{tr("版本更新")}</h4>
    <p role="status">{state.phase === "downloading" ? downloadLabel(state) : busy ? tr("正在处理…") : tr(state.message || "未检查")}</p>
    {lastChecked && <small>{tr("上次检查 {0}", new Date(lastChecked).toLocaleString())}</small>}
    <label className="check-line"><input type="checkbox" checked={automatic} disabled={busy} onChange={e=>toggleChecks(e.target.checked)} /> {tr("自动检查新版本")}</label>
    <div className="cc-service-actions">
      <button type="button" disabled={busy || coolingDown} onClick={()=>{setError("");void run("check");}}>{tr("检查更新")}</button>
      {state.latestVersion && (manual || state.phase === "available") &&
        <button type="button" className="primary" disabled={busy} onClick={()=>manual ? openInstaller(state.latestVersion).catch(e=>setError(e.message)) : run("install")}>
          {tr(manual ? "下载安装包" : "立即升级")} · {state.latestVersion}</button>}
      {manual && state.verifiedLinux && state.latestVersion && <button type="button" disabled={busy} onClick={()=>run("install")}>{tr("验签并打开系统安装器")}</button>}
      <button type="button" onClick={()=>native("appReference",{kind:"changelog"}).catch(e=>setError(e.message))}>{tr("更新日志")}</button>
    </div>
    {state.latestVersion && <small>{tr("升级前请保存工作并停止环境。")}</small>}
    {error && <p role="alert">{error}</p>}
  </div>;
}

export function AppUpdateButton({ updates }) {
  const { state, run, available, startupFailure, coolingDown } = updates;
  const busy = activePhases.has(state.phase);
  const failed = state.phase === "failed";
  // A platform that installs packages itself reports "manual" with the newer
  // version; the button then opens the release page instead of installing.
  const manual = state.phase === "manual";
  const visible = state.latestVersion && ["available", "ready", "failed", "manual", ...activePhases].includes(state.phase);
  const announcedFailure = useRef("");
  const [failure, setFailure] = useState("");
  useEffect(() => {
    if (failed && visible && state.message && announcedFailure.current !== state.message) {
      announcedFailure.current = state.message;
      setFailure(state.message);
    }
    if (!failed) { announcedFailure.current = ""; setFailure(""); }
  }, [failed, visible, state.message]);
  useEffect(() => {
    if (!failure) return;
    const timer = setTimeout(() => setFailure(""), 8000);
    return () => clearTimeout(timer);
  }, [failure]);
  if (!available || (!visible && !startupFailure)) return null;
  const downloading = state.phase === "downloading";
  const percent = state.totalBytes > 0
    ? Math.max(0, Math.min(100, Math.floor((state.receivedBytes || 0) / state.totalBytes * 100)))
    : null;
  const label = downloading ? `${downloadLabel(state)}${percent === null ? "" : ` ${percent}%`}`
    : state.phase === "verifying" || state.phase === "downloaded" ? "正在验证更新"
    : state.phase === "installing" ? "正在安装更新，完成后自动重启"
    : state.phase === "checking" ? "正在准备更新"
    : coolingDown ? "等待重试更新" : failed ? "重试更新" : state.verifiedLinux ? "验签并打开系统安装器" : manual ? "查看新版本" : "下载更新";
  const hint = coolingDown ? `${state.message || "更新源请求受限"}，可于 ${new Date(state.retryAt).toLocaleString()} 后重试`
    : failed ? `${state.message || "更新未完成"}，点击重试`
    : busy || state.verifiedLinux ? tr(label)
    : manual ? `新版本 ${state.latestVersion} 已发布。${state.message || ""}点击下载安装包。`
    : `更新至 ${state.latestVersion}。请先保存工作，点击后将自动停止环境、安装并重启。`;
  const circumference = 2 * Math.PI * 15;
  return (
    <>
      {visible && <button
        className={`app-update-button${busy ? " busy" : ""}${failed ? " failed" : ""}`}
        aria-label={tr(label)}
        title={hint}
        disabled={busy || coolingDown}
        onClick={() => {
          setFailure("");
          if (manual && !state.verifiedLinux) void openInstaller(state.latestVersion).catch(error => setFailure(error.message));
          else void run("install");
        }}
      >
        {busy ? (
          <>
            <svg className={`app-update-ring${downloading && percent !== null ? "" : " indeterminate"}`}
              viewBox="0 0 36 36" role="progressbar" aria-label={downloading ? "更新下载进度" : label}
              aria-valuemin={0} aria-valuemax={100} aria-valuenow={downloading && percent !== null ? percent : undefined}>
              <circle className="app-update-ring-track" cx="18" cy="18" r="15" />
              <circle className="app-update-ring-value" cx="18" cy="18" r="15"
                strokeDasharray={circumference} strokeDashoffset={circumference * (1 - (downloading && percent !== null ? percent / 100 : 0.25))} />
            </svg>
            {downloading && percent !== null && <span className="app-update-percent">{percent}%</span>}
          </>
        ) : failed ? <RefreshCw size={20} /> : <ArrowDownToLine size={20} />}
      </button>}
      {(failure || startupFailure) && <div className="app-update-error" role="alert">{failure || startupFailure}{visible ? coolingDown ? "。请等待更新源恢复后重试。" : "。可点击更新按钮重试。" : ""}</div>}
    </>
  );
}

export function AppUpdateNotice({ updates }) {
  const { available, state, run } = updates;
  const [reminder, setReminder] = useState(readReminder);
  const [failure, setFailure] = useState(null);
  const version = state.latestVersion;
  const manual = state.phase === "manual";
  if (!available || !version || (!manual && state.phase !== "available") ||
      (reminder?.version === version && reminder.until > Date.now())) return null;

  function remindLater() {
    const next = { version, until: Date.now() + 24 * 60 * 60 * 1000 };
    setReminder(next);
    try { localStorage.setItem(reminderKey, JSON.stringify(next)); }
    catch { /* The current window can still dismiss the notice. */ }
  }

  function install() {
    if (manual && !state.verifiedLinux) {
      void openInstaller(version).then(remindLater, error => setFailure({ version, message: error.message }));
    } else {
      void run("install");
    }
  }

  return <aside className="app-update-notice" aria-label={tr("CCBox 版本更新")}>
    <div role="status">
      <strong>{tr("CCBox {0} 可更新",version)}</strong>
      <p>{tr(manual ? "保存工作、停止环境并退出 CCBox 后，用新版安装包在原位置升级。" : "请先保存工作。升级时会停止当前环境并重启 CCBox。")}</p>
    </div>
    {failure?.version === version && <p role="alert">{failure.message}</p>}
    <div className="app-update-notice-actions">
      <button type="button" onClick={remindLater}>{tr("明天提醒")}</button>
      <button type="button" className="primary" onClick={install}>{tr(state.verifiedLinux ? "验签并打开系统安装器" : manual ? "下载安装包" : "立即升级")}</button>
    </div>
  </aside>;
}
