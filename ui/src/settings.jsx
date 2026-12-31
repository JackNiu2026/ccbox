import { translate as tr } from "./message-catalog.mjs";
import { ArchivedSessions } from "./cli-sessions";
import { InlineSelect } from "./inline-select";
import { clientKeyboard, isRemoteClient, saveClientKeyboard } from "./client-context.mjs";
import { shortcut, usesControl } from "./platform.mjs";
import React, { useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import {
  Globe2,
  Clock3,
  FolderOpen,
  Check,
  LoaderCircle,
  RotateCcw,
  RefreshCw,
  ArrowLeftRight,
  ArrowLeft,
  Settings,
  Palette,
  UserRound,
  Archive,
  BookOpen,
  Info,
  Search,
  Power,
  Bell,
} from "lucide-react";
import { api } from "./api";
import "./settings.css";
import { SafetyMessage } from "./safety-message";
import { AppearanceSettings } from "./appearance-settings";
import { ProxySettings } from "./proxy-settings";
import { ExitPolicyFields } from "./exit-policy";
import { canonicalExitPolicy } from "./safety-state.mjs";
import { EnvironmentVersions } from "./environment-versions";
import { EnvironmentStorage } from "./environment-storage";
import { ColdMigration } from "./cold-migration";
import { MemoryBackup } from "./memory-backup.jsx";
import { memoryAvailable } from "./memory-backup.mjs";
import { EnvironmentDeviceReset } from "./environment-device-reset";
import { InterfaceLanguageControl } from "./interface-language-control";
import { EnvironmentCache } from "./environment-cache";
import { ResourceSettings } from "./resources";
import { DiagnosticSettings } from "./diagnostics.jsx";
import { MacOSLogin } from "./macos-login";
import { ScreenSharingChecks } from "./macos-screen-sharing";
import { AccountSettings } from "./account";
import { AboutSettings } from "./about-settings";
import { bindDetectedMacOSExit } from "./safety";
import { TerminalNotificationSettings } from "./terminal-notifications";
const sections = [
  ["account", "账户", UserRound],
  ["archived-sessions", "已归档会话", Archive],
  ["keyboard", "通用", Settings],
  ["appearance", "外观", Palette],
  ["terminal-notifications", "终端通知", Bell],
  ["network", "网络与代理", Globe2],
  ["region", "时区与语言", Clock3],
  ["project", "环境与恢复", RotateCcw],
  ["cold-migration", "冷迁移", ArrowLeftRight],
  ["memory", "记忆备份", BookOpen],
  ["about", "关于", Info],
];
// Display grouping only; every section keeps its id and content.
const sectionGroups = [
  ["个人", ["account", "archived-sessions"]],
  ["工作台", ["keyboard", "appearance", "terminal-notifications"]],
  ["网络", ["network"]],
  ["系统", ["region", "project", "cold-migration", "memory", "about"]],
];
export function PanelHeader({ title, headingId, backId, expandSidebar, onBack, disabled }) {
  return <header className="management-header">
    {expandSidebar}
    <h1 id={headingId} tabIndex={-1}>{tr(title)}</h1>
    <button id={backId} className="back-to-workspace" onClick={onBack} disabled={disabled}>
      <ArrowLeft size={16} />{tr("返回工作台")}</button>
  </header>;
}

function BrowserDisplaySetting({ ready, vncOnly, onChange }) {
  const [result, setResult] = useState(null);
  const [check, setCheck] = useState(0);
  useEffect(() => {
    let disposed = false;
    setResult(null);
    if (ready) {
      api("/environment/browser-display").then(
        data => { if (!disposed) setResult(data); },
        () => { if (!disposed) setResult({ mode: "unknown" }); },
      );
    }
    return () => { disposed = true; };
  }, [ready, check]);
  const reason = {
    forced: tr("本次启动已指定仅使用 VNC。"),
    driver: tr("当前 Linux 内核缺少 virtio_gpu 驱动。"),
    components: tr("Linux 环境缺少 GPU 显示组件。"),
    host: tr("本次启动未检测到主机 GPU 输出。"),
    device: tr("Linux 环境未检测到 GPU 渲染设备。"),
    startup: tr("GPU 显示服务未启用或未能启动。"),
    previous_failure: tr("上次 GPU 运行异常，已回退到 VNC。"),
  }[result?.reason];
  const state = !ready || result?.mode === "inactive" ? tr("环境就绪后可查看实际显示方式。")
    : !result ? tr("正在检测显示方式…")
    : result.mode === "gpu" ? tr("当前使用 GPU 输出")
    : result.mode === "vnc" ? tr("当前使用 VNC")
    : tr("暂时无法确认当前显示方式。");
  return <>
    <label>{tr("浏览器显示方式")}
      <InlineSelect inline aria-label={tr("浏览器显示方式")} value={vncOnly ? "vnc" : "auto"}
        onValueChange={value => onChange(value === "vnc")}>
        <option value="auto">{tr("自动（GPU 优先）")}</option>
        <option value="vnc">{tr("仅 VNC")}</option>
      </InlineSelect>
    </label>
    <div className="field-help browser-display-help">
      <div role="status">
        <strong>{state}</strong>
        {ready && result?.mode === "vnc" && reason && <span>{reason}</span>}
        {ready && <button type="button" className="icon-button" disabled={!result}
          aria-label={tr("重新检测显示方式")} title={tr("重新检测显示方式")}
          onClick={() => setCheck(n => n + 1)}><RefreshCw size={14} /></button>}
      </div>
      {tr("保存后，下次启动环境时生效。自动模式在 GPU 不可用时使用 VNC。")}
    </div>
  </>;
}

export function SettingsPanel({
  exitInfo,
  migrationJob,
  onMigrationJob,
  assistEnabled,
  onAssistChange,
  updates,
  current,
  status,
  onClose,
  onSaved,
  onConfirm,
  onStop,
  onQuit,
  initialSection = "keyboard",
  beforeLeaveRef,
  expandSidebar,
}) {
  const lines = initialSection === "lines";
  const migrationAvailable = status.local_vm_storage && !isRemoteClient() && status.guest_system !== "windows-remote";
  const [localKeyboard, setLocalKeyboard] = useState(() => clientKeyboard(current.keyboard));
  const [accountDirty, setAccountDirty] = useState(false);
  const [proxyDirty, setProxyDirty] = useState(false);
  const [resourceDirty, setResourceDirty] = useState(false);
  const [draft, setDraft] = useState({ ...current }),
    [section, setSection] = useState(lines ? "network" : initialSection),
    [sectionQuery, setSectionQuery] = useState(""),
    [probe, setProbe] = useState(null),
    [probing, setProbing] = useState(false),
    [probeFailed, setProbeFailed] = useState(false),
    [error, setError] = useState(""),
    [jobId, setJobId] = useState(""),
    [submitting, setSubmitting] = useState(false);
  const changed =
    JSON.stringify({
      ...draft,
      browser_home_url: undefined,
      exit_policy: canonicalExitPolicy(draft.exit_policy),
    }) !==
    JSON.stringify({
      ...current,
      browser_home_url: undefined,
      exit_policy: canonicalExitPolicy(current.exit_policy),
    });
  const environmentChanged = [
    "dns_url",
    "dns_fallback_urls",
    "dns_bootstrap_urls",
    "dns_public_fallback",
    "tls_client_hello_split",
    "timezone",
    "locale",
    "browser_language",
    "auto_timezone",
    "auto_language",
    "exit_policy",
  ].some((k) =>
    k === "exit_policy"
      ? JSON.stringify(canonicalExitPolicy(draft[k])) !==
        JSON.stringify(canonicalExitPolicy(current[k]))
      : JSON.stringify(draft[k]) !== JSON.stringify(current[k]),
  );
  const busy =
    Boolean(status.job?.running) || Boolean(status.storage_recovery?.required) || probing || submitting || Boolean(jobId);
  const exitCandidate = status.safety?.macos_exit_candidate?.ip;
  // Project folders of the other guest systems are always read directly.
  const linuxGuest = !/^(windows|macos)/.test(status.guest_system || "");
  const showBrowserDisplay = status.browser_display_supported && linuxGuest && !isRemoteClient();
  const update = (key, value) => {
    setDraft((p) => ({ ...p, [key]: value }));
    if (key.startsWith("dns_") || key === "tls_client_hello_split") setProbe(null);
    setError("");
  };
  const confirmDiscard = () => (!changed && !accountDirty && !proxyDirty && !resourceDirty) || onConfirm({
    title: "放弃尚未保存的修改？",
    body: typeof proxyDirty === "string" ? proxyDirty : "离开后不会保存本次编辑。",
    discard: true, confirm: "放弃并离开",
  });
  const canLeave = () => !submitting && (
    (status.job?.running && Boolean(jobId)) || confirmDiscard()
  );
  // Sidebar navigation and the back button must honor the same pending edits.
  useImperativeHandle(beforeLeaveRef, () => canLeave);
  const close = async () => {
    if (await canLeave()) onClose();
  };
  const quit = async () => {
    if (!(await confirmDiscard())) return;
    try { await onQuit(); }
    catch (error) { setError(error.message); }
  };
  useEffect(() => {
    if (jobId && status.job?.id === jobId && !status.job.running) {
      setJobId("");
      if (status.job.error || status.job.canceled) {
        if (status.job.settings_saved) onSaved();
        setError(status.job.error || status.job.message);
      } else {
        onSaved();
        if (!proxyDirty) onClose();
      }
    }
  }, [status.job, jobId]);
  const check = async () => {
    setProbing(true);
    setProbeFailed(false);
    setError("");
    try {
      const result = await api("/settings/probe", draft);
      setProbe(result);
      if (draft.auto_timezone)
        setDraft((previous) => ({ ...previous, timezone: result.timezone }));
      if (draft.auto_language && result.suggested_locale)
        setDraft((previous) => ({
          ...previous,
          locale: result.suggested_locale,
          browser_language: result.suggested_browser_language,
        }));
    } catch (e) {
      setError(e.message);
      setProbeFailed(true);
    } finally {
      setProbing(false);
    }
  };
  const save = async () => {
    if (busy) return;
    if (
      environmentChanged &&
      status.vm_running &&
      !(await onConfirm({
        title: "应用设置并重启环境？",
        body: "请先保存编辑器中的文件。当前终端会话会结束，浏览器的页面和登录状态将保留。",
        confirm: "保存并重启",
      }))
    )
      return;
    setError("");
    setSubmitting(true);
    try {
      const payload = { ...draft };
      delete payload.browser_home_url;
      const result = await api("/settings", payload);
      setJobId(result.id);
    } catch (e) {
      setError(e.message);
    } finally {
      setSubmitting(false);
    }
  };
  const zones = useMemo(
    () => [
      ...new Set([
        "Etc/UTC",
        current.timezone,
        ...(Intl.supportedValuesOf?.("timeZone") || []),
      ]),
    ],
    [],
  );
  const contentRef = useRef();
  useEffect(() => {
    contentRef.current?.scrollTo(0, 0);
  }, [section]);
  const currentLoc = probe || status.location;
  const closeRef = useRef(close);
  closeRef.current = close;
  useEffect(() => {
    const previous = document.activeElement;
    document.getElementById("settings-back")?.focus();
    const dismiss = (event) => {
      if (document.querySelector('[role="dialog"]')) return;
      if (event.type === "cage-close-modal" || event.key === "Escape") {
        event.preventDefault();
        closeRef.current();
      }
    };
    document.addEventListener("keydown", dismiss);
    document.addEventListener("cage-close-modal", dismiss);
    return () => {
      document.removeEventListener("keydown", dismiss);
      document.removeEventListener("cage-close-modal", dismiss);
      if (document.activeElement === document.body) previous?.focus?.();
    };
  }, []);
  return (
    <section className={lines ? "settings-page cc-lines" : "settings-page"} aria-label={tr(lines ? "线路管理" : "设置")}>
      <PanelHeader title={lines ? "线路管理" : "设置"} backId="settings-back"
        expandSidebar={expandSidebar} onBack={close} disabled={submitting} />
      {!lines && <aside className="settings-sidebar">
        <label className="settings-search">
          <Search size={15} aria-hidden="true" />
          <input type="search" placeholder={tr("搜索设置")} aria-label={tr("搜索设置")} value={sectionQuery} onChange={event => setSectionQuery(event.target.value)} />
        </label>
        <nav aria-label={tr("设置分组")}>
          {sectionGroups.map(([group, ids]) => {
            const items = sections.filter(([id, label]) => ids.includes(id) &&
              (id !== "cold-migration" || migrationAvailable) &&
              (id !== "memory" || memoryAvailable(status, isRemoteClient())) &&
              (!sectionQuery.trim() || tr(label).toLowerCase().includes(sectionQuery.trim().toLowerCase()) ||
                tr(group).toLowerCase().includes(sectionQuery.trim().toLowerCase()) ||
                (id === "keyboard" && showBrowserDisplay &&
                  [tr("浏览器显示方式"), "GPU", "VNC"].some(text => text.toLowerCase().includes(sectionQuery.trim().toLowerCase())))));
            if (!items.length) return null;
            return <div className="settings-nav-group" key={group} role="group" aria-label={tr(group)}>
              <span className="settings-nav-heading">{tr(group)}</span>
              {items.map(([id, label, Icon]) => (
                <button
                  key={id}
                  className={section === id ? "selected" : ""}
                  aria-current={section === id ? "page" : undefined}
                  onClick={async () => {
                    if (id !== section && accountDirty && !(await onConfirm({ title: "放弃尚未保存的修改？", body: "已保存的资料和密码保持不变。", confirm: "放弃修改" }))) return;
                    if (id !== section && proxyDirty && !(await onConfirm({ title: "放弃尚未应用的代理修改？", body: typeof proxyDirty === "string" ? proxyDirty : "离开后不会保存本次编辑。", discard: true, confirm: "放弃并离开" }))) return;
                    setSection(id);
                  }}
                >
                  <Icon size={17} />
                  {tr(label)}
                </button>
              ))}
            </div>;
          })}
        </nav>
        <div className="settings-sidebar-footer">
          <button className="settings-quit" onClick={quit} disabled={submitting}>
            <Power size={17} />{tr("退出 CCBox")}</button>
        </div>
      </aside>}
      <div className="settings-main">
        <div className={section === "archived-sessions" ? "settings-content settings-content--archives" : "settings-content"} ref={contentRef}>
          {section === "appearance" && <AppearanceSettings />}
          {section === "about" && <AboutSettings updates={updates} />}
          {section === "terminal-notifications" && <TerminalNotificationSettings />}
          {section === "archived-sessions" && <ArchivedSessions ready={status.ready && !busy} />}
          {section === "account" && <AccountSettings busy={busy} onDirty={setAccountDirty} onConfirm={onConfirm} />}
          {section === "memory" && memoryAvailable(status, isRemoteClient()) &&
            <MemoryBackup ready={status.ready && !busy} onConfirm={onConfirm} />}
          {section === "cold-migration" && migrationAvailable &&
            <ColdMigration status={status} busy={busy} onConfirm={onConfirm} onStop={onStop}
              lastJob={migrationJob} onJob={onMigrationJob} />}
          <fieldset className="settings-fields" disabled={busy && !(section === "project" && status.storage_recovery?.required)}>
            {section === "network" && (
              <>
                <ProxySettings
                  standalone={lines}
                  exitInfo={exitInfo}
                  onDirty={setProxyDirty}
                  status={status}
                  onConfirm={onConfirm}
                  onApplied={async () => {
                    setProbe(null);
                    const applied = await api("/settings");
                    if (JSON.stringify(canonicalExitPolicy(applied.exit_policy)) !==
                        JSON.stringify(canonicalExitPolicy(current.exit_policy))) {
                      setDraft(previous => ({ ...previous, exit_policy: applied.exit_policy }));
                    }
                    await onSaved();
                  }}
                />
                <details className="cc-network-options" open={lines ? undefined : true}>
                  <summary>{tr("DNS 与出口变化规则")}</summary>
                  <div className="cc-options-body">
                <label>{tr("加密 DNS")}<input
                    value={draft.dns_url}
                    onChange={(e) => update("dns_url", e.target.value)}
                    spellCheck="false"
                  />
                </label>
                <details>
                  <summary>高级 DNS 与 TLS</summary>
                  <label>备用加密 DNS（每行一个）
                    <textarea rows={3} value={(draft.dns_fallback_urls ?? []).join("\n")} onChange={(e) => update("dns_fallback_urls", e.target.value.split("\n"))} spellCheck={false} />
                  </label>
                  <label>节点引导 DNS（每行一个 IP 地址形式的 HTTPS 端点）
                    <textarea rows={3} value={(draft.dns_bootstrap_urls ?? []).join("\n")} onChange={(e) => update("dns_bootstrap_urls", e.target.value.split("\n"))} spellCheck={false} />
                  </label>
                  <label><input type="checkbox" checked={Boolean(draft.dns_public_fallback)} onChange={(e) => update("dns_public_fallback", e.target.checked)} />使用公共备用加密 DNS</label>
                  <label><input type="checkbox" checked={Boolean(draft.tls_client_hello_split)} onChange={(e) => update("tls_client_hello_split", e.target.checked)} />启用 TLS 握手兼容模式</label>
                </details>
                <div className="probe-line">
                  <button disabled={busy} onClick={check}>
                    {probing ? (
                      <LoaderCircle size={15} className="spin" />
                    ) : (
                      <Globe2 size={15} />
                    )}{tr("验证出口")}</button>
                  <span>{tr("通过当前节点查询 IP 和位置")}</span>
                </div>
                {currentLoc && (
                  <div className={`location-result ${probe ? "fresh" : ""}`}>
                    <span className="result-icon">
                      <Globe2 size={19} />
                    </span>
                    <div>
                      <strong>
                        {currentLoc.country} · {currentLoc.city}
                      </strong>
                      <code>{currentLoc.ip}</code>
                      <small>
                        {currentLoc.timezone} ·{" "}
                        {new Date(currentLoc.checked_at).toLocaleTimeString(
                          "zh-CN",
                          { hour: "2-digit", minute: "2-digit" },
                        )}{" "}
                        {probe ? "验证通过" : "当前环境 · 最近检测"}
                      </small>
                    </div>
                    {probe && <Check size={18} />}
                  </div>
                )}
                <p className="footnote">{tr("代理不可用时，CCBox 会停止对外联网。修改表单后需要重新验证。")}</p>
                <section className="network-exit-policy" aria-label={tr("IP 变化规则")}>
                  <ExitPolicyFields
                    value={draft.exit_policy}
                    onChange={(value) => update("exit_policy", value)}
                    observation={probe}
                    onProbe={check}
                    busy={busy}
                    probing={probing}
                  />
                  {exitCandidate && <button disabled={busy || changed || proxyDirty} onClick={async () => {
                    setError("");
                    setSubmitting(true);
                    try {
                      const accepted = await bindDetectedMacOSExit(exitCandidate, onConfirm);
                      if (accepted) setJobId(accepted.id);
                    } catch (error) { setError(error.message); }
                    finally { setSubmitting(false); }
                  }}>绑定检测到的固定出口 {exitCandidate}</button>}
                </section>
                  </div>
                </details>
              </>
            )}
            {section === "region" && (
              <>
                <div className="section-title">
                  <h3>{tr("时区与语言")}</h3>
                  <p>{tr("这些设置作用于 CCBox 内的系统、CLI 和浏览器。")}</p>
                </div>
                {!draft.auto_timezone && !draft.auto_language && (
                  <p className="field-help">{tr("时区和语言将使用下方手动选择的值。所有出口仍须查询国家或地区，确认不属于中国大陆；静态 IP 和不限地区也不能跳过此检查。")}</p>
                )}
                <label className="toggle-row">
                  <span>
                    <strong>{tr("跟随出口 IP 的时区")}</strong>
                    <small>{tr("在启动或应用设置时重新查询，不会静默重启正在运行的任务。")}</small>
                  </span>
                  <input
                    role="switch"
                    type="checkbox"
                    checked={draft.auto_timezone}
                    onChange={(e) => update("auto_timezone", e.target.checked)}
                  />
                </label>
                <label>
                  {draft.auto_timezone ? "将应用的时区" : "系统时区"}
                  <InlineSelect editable
                    aria-label={draft.auto_timezone ? "将应用的时区" : "系统时区"}
                    value={draft.timezone}
                    disabled={draft.auto_timezone}
                    onValueChange={(next) => update("timezone", next)}
                  >
                    {zones.map((zone) => (
                      <option key={zone} value={zone} />
                    ))}
                  </InlineSelect>
                </label>
                {draft.auto_timezone && (
                  <div className="inline-info">
                    <Clock3 size={16} />
                    <span>
                      {probe
                        ? `出口建议时区：${probe.timezone}，保存时应用。`
                        : "保存时经代理查询所在地；查询失败会保留原配置。"}
                    </span>
                    <button
                      className="text-button"
                      onClick={check}
                      disabled={busy}
                    >{tr("现在检测")}</button>
                  </div>
                )}
                <label className="toggle-row">
                  <span>
                    <strong>{tr("跟随出口地区的语言建议")}</strong>
                    <small>{tr("启动或应用设置时更新。多语言地区使用内置默认值；没有建议时保留已选语言。")}</small>
                  </span>
                  <input
                    role="switch"
                    type="checkbox"
                    checked={Boolean(draft.auto_language)}
                    onChange={(e) => update("auto_language", e.target.checked)}
                  />
                </label>
                {draft.auto_language && (
                  <div className="inline-info">
                    <Globe2 size={16} />
                    <span>
                      {currentLoc?.suggested_locale
                        ? `地区建议：${currentLoc.suggested_locale} / ${currentLoc.suggested_browser_language}`
                        : "检测出口后获取地区建议，也可以关闭自动并手动选择。"}
                    </span>
                    <button
                      className="text-button"
                      onClick={check}
                      disabled={busy}
                    >{tr("现在检测")}</button>
                  </div>
                )}
                <label>{tr("系统语言")}<InlineSelect
                    aria-label={tr("系统语言")}
                    value={draft.locale}
                    disabled={draft.auto_language}
                    onValueChange={(next) => update("locale", next)}
                  >
                    {[
                      ["en_US.UTF-8", "English (United States)"],
                      ["zh_CN.UTF-8", "简体中文"],
                      ["zh_TW.UTF-8", "繁體中文"],
                      ["ja_JP.UTF-8", "日本語"],
                      ["de_DE.UTF-8", "Deutsch"],
                      ["fr_FR.UTF-8", "Français"],
                    ].map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                    {![
                      "en_US.UTF-8",
                      "zh_CN.UTF-8",
                      "zh_TW.UTF-8",
                      "ja_JP.UTF-8",
                      "de_DE.UTF-8",
                      "fr_FR.UTF-8",
                    ].includes(draft.locale) && (
                      <option value={draft.locale}>{draft.locale}</option>
                    )}
                  </InlineSelect>
                </label>
                <label>{tr("网页首选语言")}<InlineSelect
                    aria-label={tr("网页首选语言")}
                    value={draft.browser_language}
                    disabled={draft.auto_language}
                    onValueChange={(next) => update("browser_language", next)}
                  >
                    {[
                      ["en-US", "English (United States)"],
                      ["zh-CN", "简体中文"],
                      ["zh-TW", "繁體中文"],
                      ["ja-JP", "日本語"],
                      ["de-DE", "Deutsch"],
                      ["fr-FR", "Français"],
                    ].map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                    {![
                      "en-US",
                      "zh-CN",
                      "zh-TW",
                      "ja-JP",
                      "de-DE",
                      "fr-FR",
                    ].includes(draft.browser_language) && (
                      <option value={draft.browser_language}>
                        {draft.browser_language}
                      </option>
                    )}
                  </InlineSelect>
                </label>
                <p className="footnote">
                  网页仍可按自己的规则选择语言。工作台界面使用中文。
                </p>
              </>
            )}
            {section === "keyboard" && (
              <>
                <div className="section-title">
                  <h3>{tr("通用")}</h3>
                  <p>管理工作台的按键习惯与日常操作。</p>
                </div>
                <InterfaceLanguageControl />
                <label>{tr("时间显示格式")}<InlineSelect inline
                    aria-label={tr("时间显示格式")}
                    value={draft.clock_12_hour ? "12" : "24"}
                    onValueChange={(next) => update("clock_12_hour", next === "12")}
                  >
                    <option value="24">{tr("24 小时制")}</option>
                    <option value="12">{tr("12 小时制（AM/PM）")}</option>
                  </InlineSelect>
                </label>
                <p className="field-help">{tr("默认使用 24 小时制。保存后更新工作台底部时钟，无需重启环境；12 小时制使用 AM/PM 区分上午和下午。")}</p>
                <label>{tr("Claude 终端启动命令")}<input
                    value={draft.claude_terminal_command ?? "claude"}
                    onChange={(e) => update("claude_terminal_command", e.target.value)}
                    placeholder="claude"
                    maxLength={4096}
                    spellCheck="false"
                    autoComplete="off"
                  />
                </label>
                <p className="field-help">{tr("选择“Claude 终端”后，在所选项目中运行此命令，例如 claude --continue。 留空使用 claude；保存后仅影响新建的 Claude 终端，退出 Claude 后可继续使用 shell。")}</p>
                {onAssistChange && <label className="toggle-row">
                  <span>
                    <strong>{tr("Claude 浏览器协作")}</strong>
                    <small>{tr("开启后新建 Claude 终端，在客机浏览器授权当前页。点击、输入、截图和文件操作需逐次确认。")}</small>
                  </span>
                  <input type="checkbox" role="switch" checked={assistEnabled}
                    onChange={event => onAssistChange(event.target.checked)} />
                </label>}
                {showBrowserDisplay &&
                  <BrowserDisplaySetting ready={status.ready} vncOnly={draft.browser_vnc_only}
                    onChange={value => update("browser_vnc_only", value)} />}
                {typeof current.balanced_display === "boolean" && <label className="toggle-row">
                  <span>
                    <strong>{tr("优先流畅")}</strong>
                    <small>{tr("降低浏览器和 Claude Desktop 的清晰度，Linux 环境同时减少 Claude Desktop 的动效。下次启动环境时生效。")}</small>
                  </span>
                  <input type="checkbox" role="switch" checked={draft.balanced_display}
                    onChange={(event) => update("balanced_display", event.target.checked)} />
                </label>}
                {typeof current.project_file_cache === "boolean" && linuxGuest && <label className="toggle-row">
                  <span>
                    <strong>{tr("项目文件缓存")}</strong>
                    <small>{tr("减少读取项目文件时与本机的往返。在本机上所做的改动最多 20 秒后在环境中可见，也可以在项目栏点“刷新项目文件”立即同步。下次启动环境时生效。")}</small>
                  </span>
                  <input type="checkbox" role="switch" checked={draft.project_file_cache}
                    onChange={(event) => update("project_file_cache", event.target.checked)} />
                </label>}
                <h4>{tr("键盘习惯")}</h4>
                <div className="choice-list">
                  {[
                    [
                      "mac",
                      "Mac 快捷键",
                      "使用 ⌘ 操作网页和编辑器。Linux、Windows 客机使用对应的 Ctrl 快捷键，macOS 客机保留 Command。",
                    ],
                    [
                      "native",
                      "客机原生快捷键",
                      "按客机系统的习惯使用 Control、Command 和其他组合键。",
                    ],
                  ].map(([value, title, help]) => (
                    <label
                      className={`choice ${(isRemoteClient() ? localKeyboard : draft.keyboard) === value ? "checked" : ""}`}
                      key={value}
                    >
                      <input
                        type="radio"
                        name="keyboard"
                        value={value}
                        checked={(isRemoteClient() ? localKeyboard : draft.keyboard) === value}
                        onChange={() => {
                          if (!isRemoteClient()) { update("keyboard", value); return; }
                          try { saveClientKeyboard(value); setLocalKeyboard(value); setError(""); }
                          catch { setError("未能保存本机键盘习惯，请检查本地存储空间。"); }
                        }}
                      />
                      <span>
                        <strong>{title}</strong>
                        <small>{help}</small>
                      </span>
                    </label>
                  ))}
                </div>
                <p className="field-help">{tr("终端使用") + " "}{usesControl ? "Ctrl+Shift+C / Ctrl+Shift+V" : "⌘C / ⌘V"}{" " + tr("复制粘贴；Ctrl+C 始终用于中断命令。")}{isRemoteClient() && "键盘习惯立即生效，仅保存在当前客户端，不修改云端设置。"}
                </p>
                <h4>{tr("工作台快捷键")}</h4>
                <div className="shortcut-list">
                  {[
                    ["打开项目", "⌘O"],
                    ["新建网页", "⌘T"],
                    ["新建终端", "⌘⇧↵"],
                    ["地址栏", "⌘L"],
                    ["关闭当前标签", "⌘W"],
                    ["切换标签", "⌘1–9"],
                    ["设置", "⌘,"],
                  ].map(([label, key]) => (
                    <div key={label}>
                      <span>{label}</span>
                      <kbd>{shortcut(key)}</kbd>
                    </div>
                  ))}
                </div>
              </>
            )}
            {section === "project" && (
              <>
                <div className="section-title">
                  <h3>{tr("环境与恢复")}</h3>
                  <p>{isRemoteClient() ? "项目位于云端，CCBox 中的改动会直接保存到云端文件。" : "本机与 CCBox 中的改动会双向同步。"}</p>
                </div>
                {status.environment_update_required && !status.storage_recovery?.required && <EnvironmentVersions status={status} onConfirm={onConfirm} />}
                {status.local_vm_storage && !isRemoteClient() && <EnvironmentStorage status={status} onConfirm={onConfirm} />}
                <div className="setting-summary-row">
                  <span>{tr("当前项目")}</span>
                  <strong title={current.workspace}>
                    {current.workspace || "尚未选择项目"}
                  </strong>
                </div>
                <p className="field-help">
                  {isRemoteClient() ? "点击侧栏“项目”标题旁的加号，可浏览并选择云端文件夹。" : "点击侧栏“项目”标题旁的加号，可选择其他本地文件夹。"}
                </p>
                <div className="project-explanation">
                  <FolderOpen size={22} />
                  <div>
                    <strong>{tr("所有项目共用一个 CCBox 环境")}</strong>
                    <p>{tr("明确打开的项目文件夹会共享到同一个环境。主机的 Claude 登录、SSH 密钥和个人配置不会自动导入。浏览器下载统一保存到 独立的下载暂存目录，可从下载面板查看或另存为。")}</p>
                  </div>
                </div>
                <p className="footnote">{tr("切换项目只改变新终端和文件编辑器的起始位置；已有终端、网页和登录态会保留。")}</p>
                {!status.environment_update_required && !status.storage_recovery?.required && <EnvironmentVersions status={status} onConfirm={onConfirm} />}
                {!status.storage_recovery?.required && <EnvironmentCache status={status} onConfirm={onConfirm} />}
                {status.guest_system === "macos" && <section aria-label="客机系统权限">
                  <h4>客机系统权限</h4>
                  <p className="field-help">在受限的客机系统设置窗口中完成授权，CCBox 会自动检查并重新连接项目。</p>
                  <div className="project-recovery-actions">
                    <MacOSLogin maintenance="projects" label="文件共享权限" disabled={!status.ready || busy} />
                    <MacOSLogin maintenance="screen" label="屏幕录制权限" disabled={!status.ready || busy} />
                    <MacOSLogin maintenance="input" label="辅助功能权限" disabled={!status.ready || busy} />
                  </div>
                </section>}
                {status.guest_system === "macos" && !isRemoteClient() && <MacOSScreenSharingSettings disabled={!status.ready || busy} onError={setError} />}
                {!status.storage_recovery?.required && <ResourceSettings status={status} onConfirm={onConfirm} onDirtyChange={setResourceDirty} />}
                {status.local_vm_storage && !isRemoteClient() && <EnvironmentDeviceReset status={status} onConfirm={onConfirm} />}
                <DiagnosticSettings status={status} />
                {status.can_restore && (
                  <button
                    className="text-button"
                    disabled={busy}
                    onClick={async () => {
                      if (
                        await onConfirm({
                          title: "恢复上一份配置？",
                          body: "会停止当前环境并恢复上次应用前的设置。已经结束的终端进程无法恢复。",
                          confirm: "恢复并重启",
                        })
                      ) {
                        try {
                          const result = await api("/restore", {});
                          setJobId(result.id);
                        } catch (e) {
                          setError(e.message);
                        }
                      }
                    }}
                  >
                    <RotateCcw size={14} />{tr("恢复上一份配置")}</button>
                )}
              </>
            )}
          </fieldset>
          {error && (
            <div role="alert" className="error-message">
              <SafetyMessage message={error} />
              {probeFailed && (draft.auto_timezone || draft.auto_language) && (
                <button
                  className="text-button"
                  disabled={busy}
                  onClick={() => {
                    setDraft((previous) => ({
                      ...previous,
                      auto_timezone: false,
                      auto_language: false,
                    }));
                    setProbeFailed(false);
                    setError("");
                    setSection("region");
                  }}
                >{tr("手动设置时区和语言")}</button>
              )}
            </div>
          )}
        </div>
        {(changed || (!lines && proxyDirty) || status.job?.running) && (
          <footer className="settings-footer">
            {" "}
            <>
              <span className="save-note">
                {status.job?.running
                  ? status.job.message
                  : !lines && proxyDirty
                    ? "代理修改待应用，请点击「应用代理」"
                    : changed
                    ? environmentChanged && status.vm_running
                      ? "网络和系统设置需要重启"
                      : "有尚未保存的修改"
                    : "没有未保存的修改"}
              </span>
              <button onClick={close}>{tr("返回工作台")}</button>
              <button
                className="primary"
                disabled={!changed || busy}
                onClick={save}
              >
                {busy ? (
                  <LoaderCircle size={15} className="spin" />
                ) : (
                  <Check size={15} />
                )}{" "}
                {tr(environmentChanged && status.vm_running
                  ? "保存并重启"
                  : "保存设置")}
              </button>
            </>
          </footer>
        )}
      </div>
    </section>
  );
}

function MacOSScreenSharingSettings({ disabled, onError }) {
  const [sharingBusy, setSharingBusy] = useState("");
  const [sharingStatus, setSharingStatus] = useState(null);
  async function run(action) {
    setSharingBusy(action);
    onError("");
    try {
      const result = await api("/environment/macos-screen-sharing", { action });
      if (action !== "open") setSharingStatus(result);
    } catch (error) {
      onError(error.message);
    } finally {
      setSharingBusy("");
    }
  }
  return (
    <section aria-label="客机屏幕共享">
      <h4>客机屏幕共享</h4>
      <p className="field-help">日常「打开客机屏幕共享」只在本机建立 SSH 环回转发，不给客机增加外网出口，因此不要求先断网。首次安装会在置备阶段启用服务，并在系统授权引导中检查是否真正可用；macOS 26 还需在「系统设置 → 通用 → 共享」中手动打开一次。之后若要重新启用服务或再次打开该设置页，必须先在工作台暂停外网。</p>
      <ScreenSharingChecks status={sharingStatus} />
      <div className="project-recovery-actions">
        <button
          type="button"
          className="text-button"
          disabled={disabled || Boolean(sharingBusy)}
          onClick={() => run("check")}
        >
          {sharingBusy === "check" ? <LoaderCircle size={14} /> : null}
          检查屏幕共享状态
        </button>
        <button
          type="button"
          className="text-button"
          disabled={disabled || Boolean(sharingBusy)}
          onClick={() => run("open")}
        >
          {sharingBusy === "open" ? <LoaderCircle size={14} /> : null}
          打开客机屏幕共享
        </button>
        <button
          type="button"
          className="text-button"
          disabled={disabled || Boolean(sharingBusy)}
          onClick={() => run("enable")}
        >
          {sharingBusy === "enable" ? <LoaderCircle size={14} /> : null}
          重新启用屏幕共享服务
        </button>
        <MacOSLogin maintenance="sharing" label="打开屏幕共享设置" disabled={disabled || Boolean(sharingBusy)} />
      </div>
    </section>
  );
}
