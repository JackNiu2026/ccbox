import React, { useEffect, useRef, useState } from "react";
import { ArrowUpRight, ChevronRight, CircleAlert, ClipboardList, CircleDashed,
  Globe2, LoaderCircle, Monitor, Power, Shield, ShieldAlert, ShieldCheck, SquareTerminal } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { assessment, connectionView, maskedExit, selectedRoute } from "./control-center.mjs";
import { NetworkLatency } from "./network-latency";
import { SafetyMessage } from "./safety-message";
import claudeLogo from "./claude-logo.svg";

const actions = {
  start: "启动 CCBox 环境", activate: "打开工作台", lines: "配置网络与代理",
  check: "检测并恢复联网", restart: "重启并检查", pause: "暂停联网",
};

function AppLink({ icon: Icon, title, subtitle, onClick, disabled, ...props }) {
  return <button type="button" className="cc-app-link" onClick={onClick}
    disabled={disabled} aria-label={tr("打开") + " " + tr(title)} {...props}>
    <span className="cc-app-icon"><Icon size={22} /></span>
    <span><strong>{tr(title)}</strong><small>{tr(subtitle)}</small></span>
    <ArrowUpRight size={16} />
  </button>;
}

const descriptions = {
  waiting: "待检测", active: "检测中", passed: "通过", failed: "未通过",
  unknown: "未确认", stale: "待复检",
};

function Assessment({ status, options, timezone, onDetails }) {
  const { rows, checking, healthy, run } = assessment(status, options);
  const list = useRef(null);
  const follow = useRef(true);
  const stopFollowing = () => { follow.current = false; };
  // A poll may deliver several results together. Reveal only confirmed passes,
  // one at a time. Failures are always shown immediately.
  const passed = rows.filter(row => row.state === "passed").map(row => row.id);
  const [shown, setShown] = useState(() => ({ run, ids: checking ? [] : passed }));
  const shownIds = run === shown.run ? shown.ids : [];
  const next = passed.find(id => !shownIds.includes(id));
  useEffect(() => {
    if (!next) return;
    const timer = setTimeout(() => setShown(previous => ({
      run, ids: [...(previous.run === run ? previous.ids : []), next],
    })), 180);
    return () => clearTimeout(timer);
  }, [next, run]);
  const current = next || (checking && rows.find(row => row.state === "waiting")?.id);
  const finished = healthy && !next;
  const failed = rows.some(row => row.state === "failed");
  const count = passed.filter(id => shownIds.includes(id)).length;

  useEffect(() => {
    follow.current = true;
    list.current.scrollTop = 0;
  }, [run]);
  useEffect(() => {
    if (!current || !follow.current) return;
    const box = list.current;
    const item = box.children[rows.findIndex(row => row.id === current)];
    if (!item) return;
    const { top, bottom } = item.getBoundingClientRect();
    const bounds = box.getBoundingClientRect();
    if (bottom > bounds.bottom) box.scrollTop += bottom - bounds.bottom;
    else if (top < bounds.top) box.scrollTop += top - bounds.top;
  }, [current, run]);

  const Badge = finished ? ShieldCheck : failed ? ShieldAlert : checking || next ? LoaderCircle : Shield;
  return <section className="cc-surface cc-assessment" aria-label={tr("环境检测")}>
    <header>
      <h2 id="cc-assessment-title">
        <Badge className={finished ? "cc-shield" : failed ? "cc-failure" : checking || next ? "spin" : ""}
          size={23} aria-hidden="true" />
        {tr("环境检测")}
        <small role="status" aria-atomic="true">{count} / {rows.length}<span> {tr("通过")}</span></small>
      </h2>
      <button type="button" className="cc-inspect" onClick={onDetails} aria-haspopup="dialog">
        <ClipboardList size={15}/>{tr("检查详情")}
      </button>
    </header>
    <ol ref={list} className="cc-check-list" tabIndex={0} aria-label={tr("环境检测清单")}
      onWheel={stopFollowing} onTouchStart={stopFollowing} onPointerDown={stopFollowing} onKeyDown={stopFollowing}>
      {rows.map(({ id, title, state }) => {
        const result = id === current ? "active" :
          state === "passed" && !shownIds.includes(id) ? "waiting" : state;
        const Icon = result === "passed" ? ShieldCheck : result === "failed" ? CircleAlert :
          result === "active" ? LoaderCircle : CircleDashed;
        return <li key={id} className="cc-check" data-result={result}>
          <span>{tr(title)}</span>
          <span>{id === "guest_settings" && timezone && <small>{timezone}</small>}
            {tr(descriptions[result])}<Icon className={result === "active" ? "spin" : ""} size={17} aria-hidden="true"/>
          </span>
        </li>;
      })}
    </ol>
  </section>;
}

export function ControlCenter({ status, proxy, settings, view, options, guest,
  startDisabled, onSwitch, onLines, onSafety, onBrowser, onDesktop, onCode,
  onWorkspace, browserAvailable, codeAvailable, desktopAvailable, workspaceLabel,
  expandSidebar, children }) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const lock = useRef(false);
  const { disconnected } = options;
  const { connected, action, ready } = view;
  const canWork = status.ready && !status.job?.running && !disconnected;
  const line = selectedRoute(proxy);
  const exit = connected && !status.network_error ? maskedExit(status.safety?.exit_ip || status.location?.ip) : "";
  const location = exit && (!status.safety?.exit_ip || status.safety.exit_ip === status.location?.ip)
    ? [status.location?.country, status.location?.city].filter(Boolean).join(" · ") : "";
  const working = pending || (!action && !disconnected);
  const switchLabel = pending ? "正在处理…" : actions[action] || view.label;
  const hint = disconnected ? "请重新连接工作台，确认外网状态"
    : status.job?.running ? status.job.message
    : action === "lines" ? "导入订阅或节点后即可启动"
    : action === "start" ? "打开开关，启动环境并检查网络"
    : action === "pause" && ready ? "网络检查通过" : status.network_error || status.safety?.error ||
      (action === "check" ? "文件和终端仍可使用" : "");
  async function toggle() {
    if (lock.current || !action) return;
    // Don't invert an expired authorization while waiting for the next status poll.
    if (connectionView(status, options).action !== action) {
      setError("网络状态已变化，请确认后重试");
      return;
    }
    lock.current = true;
    setPending(true);
    setError("");
    try { await onSwitch(action); }
    catch (e) { setError(e.message); }
    finally { lock.current = false; setPending(false); }
  }

  return <section className="cc-home" aria-label={tr("工作台首页")}>
    <div className="cc-home-inner">
      {expandSidebar}
      <div className="cc-surface cc-overview" data-connected={connected}>
        <div className="cc-hero">
          <div className="cc-lead">
            <div className="cc-signal" role="status">
              <strong><i />{tr(view.label)}</strong>
              <span>{hint && <SafetyMessage message={hint} />}</span>
            </div>
            <h1>{tr(view.title)}</h1>
            <div className="cc-chips">
              <button className="cc-route-link" title={line || tr("选择线路")} onClick={onLines}>
                <Globe2 size={15} /><b>{location || line || tr(proxy?.active ? "自备线路" : "选择线路")}</b>
                {location && line && <span>{line}</span>}<ChevronRight size={13} />
              </button>
              {exit && <span>{tr("出口")} <b dir="ltr">{exit}</b></span>}
              {connected && <NetworkLatency key={proxy?.selected + ":" + proxy?.revision}
                selected={proxy?.selected} revision={proxy?.revision} enabled={ready && !status.job?.running} />}
            </div>
          </div>
          <button type="button" className="cc-power" onClick={toggle}
            aria-pressed={connected} aria-label={tr(switchLabel)} title={tr(switchLabel)}
            disabled={!action || pending || (action === "start" && startDisabled)}>
            <span className="cc-track"><span>{working ? <LoaderCircle className="spin" size={19}/> : <Power size={19}/>}</span></span>
            <b>{tr(working ? "处理中" : action === "start" ? guest?.pending ? "继续安装" : "一键启动" :
              action === "lines" ? "配置线路" : action === "check" ? "恢复联网" : action === "pause" ? "已连接" : switchLabel)}</b>
          </button>
        </div>
        {error && <p className="cc-notice" role="alert"><SafetyMessage message={error} /></p>}
        <div className="cc-path">
          <button onClick={onWorkspace} disabled={!canWork}>
            <img src={claudeLogo} alt=""/>{tr(workspaceLabel)}<ChevronRight size={15}/>
          </button>
          <div aria-label={tr("连接路径")}><span>{tr("独立环境")}</span><i/><span>{tr("自备线路")}</span><i/><span>Claude</span></div>
        </div>
      </div>
      {children}
      <div className="cc-apps" role="group" aria-label={tr("快捷启动")}>
        <AppLink icon={Globe2} title="Claude 网页版" subtitle="在内置浏览器打开"
          disabled={!ready || !canWork || !browserAvailable} onClick={onBrowser}/>
        <AppLink icon={Monitor} title="Claude Desktop" subtitle="安装或打开桌面应用"
          disabled={!canWork || !desktopAvailable} onClick={onDesktop}/>
        <AppLink icon={SquareTerminal} title="Claude Code" subtitle="在项目中开始编程"
          disabled={!canWork || !codeAvailable} onClick={onCode}/>
      </div>
      <Assessment status={status} timezone={settings.timezone} onDetails={onSafety}
        options={{ disconnected, starting: pending && ["start", "check"].includes(action) }} />
    </div>
  </section>;
}
