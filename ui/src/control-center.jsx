import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArrowUpRight, CheckCircle2, ChevronRight, CircleAlert, ClipboardList, CircleDashed,
  FolderLock, Globe2, LoaderCircle, Monitor, Power, Shield, ShieldAlert, ShieldCheck, SquareTerminal } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { assessment, connectionView, maskedExit, powerAction, selectedRoute } from "./control-center.mjs";
import { api } from "./api";
import { NetworkLatency } from "./network-latency";
import { SafetyMessage } from "./safety-message";

const actions = {
  first: "首次启动 CCBox 环境", start: "启动 CCBox 环境", activate: "打开工作台", lines: "配置网络与代理",
  check: "检测并恢复联网", restart: "重启并检查", stop: "停止环境",
};

const serviceNames = {
  start: {
    prepare: "准备环境", proxy: "启动代理", inspect: "检查环境状态", exit: "验证代理出口",
    setup: "准备系统镜像", services: "启动浏览器、编辑器与文件共享",
    environment: "启动环境", attach: "连接客机服务", network: "检查联网条件",
  },
  stop: {
    disconnect: "断开外网", memory: "备份记忆", watcher: "停止通知监听", browser: "关闭远程视图",
    terminals: "关闭终端会话", shares: "断开文件共享", environment: "停止环境", proxy: "停止代理",
  },
};

function stepResult({ id, state }) {
  if (id === "disconnect" && state === "warning") return tr("未确认");
  if (id === "memory" && state === "skipped") return tr("自动备份已关闭");
  return tr(({ running: "处理中", done: "已完成", skipped: "已跳过", warning: "未完成",
    partial: "部分未备份", failed: "失败", canceled: "已取消" })[state] || state);
}

function powerWarning(job) {
  const names = serviceNames[job?.kind];
  if (!names || job.running) return "";
  return (job.power?.steps || []).filter(step => ["warning", "partial", "failed"].includes(step.state))
    .map(step => tr(names[step.id] || step.id) + " · " + stepResult(step)).join(" / ");
}

function ServiceStatus({ status, disconnected, installing }) {
  const { job, vm_running: running } = status;
  const failed = serviceNames[job?.kind] && (job.error || job.power?.steps?.some(step => step.state === "failed"));
  const [label, state, Icon] = disconnected ? ["等待重新连接", "paused", CircleDashed] :
    installing || job?.running ? ["处理中", "running", LoaderCircle] :
    failed ? [job.kind === "stop" ? "停止未完成" : "启动未完成", "failed", CircleAlert] :
    running ? ["环境运行中", "done", CheckCircle2] :
    job?.kind === "stop" ? ["环境已停止", "paused", Power] : ["待启动", "paused", CircleDashed];
  return <section className="cc-path cc-progress" role="status" aria-label={tr("服务状态")}>
    <strong>{tr("服务状态")}</strong>
    <span className="cc-service-status" data-state={state}>
      <Icon size={16} className={state === "running" ? "spin" : ""} aria-hidden="true" />
      {tr(label)}
    </span>
  </section>;
}

function PowerProgress({ job, disconnected }) {
  const list = useRef(null);
  const names = serviceNames[job.kind];
  const steps = job.power?.steps || [];
  const title = tr(job.kind === "stop" ? "关闭服务" : "启动服务");
  // Follow newly reported steps without scrolling the page or resetting manual
  // scrolling on every status poll.
  useLayoutEffect(() => {
    const row = list.current;
    const markOverflow = () => {
      row.classList.toggle("cc-overflow-start", row.scrollLeft > 1);
      row.classList.toggle("cc-overflow-end", row.scrollLeft + row.clientWidth < row.scrollWidth - 1);
    };
    const follow = () => {
      row.scrollLeft = row.scrollWidth;
      markOverflow();
    };
    row.addEventListener("scroll", markOverflow);
    follow();
    const resize = new ResizeObserver(follow);
    resize.observe(row);
    return () => {
      resize.disconnect();
      row.removeEventListener("scroll", markOverflow);
    };
  }, [steps.length, disconnected]);

  return <section className="cc-path cc-progress" role="status" aria-label={title}>
    <strong>{title}</strong>
    <ol ref={list} tabIndex={0} aria-label={title}>
      {!steps.length && <li data-state={disconnected ? "paused" : "running"}>
        {!disconnected && <LoaderCircle className="spin" size={16} aria-hidden="true" />}
        {disconnected ? tr("等待重新连接") : <SafetyMessage message={job.message || tr("处理中")} />}
      </li>}
      {steps.map(step => {
        const { id, state } = step;
        const paused = disconnected && state === "running";
        const active = !paused && state === "running";
        const Icon = paused || state === "skipped" ? CircleDashed : active ? LoaderCircle :
          state === "done" ? CheckCircle2 : CircleAlert;
        const label = tr(names[id] || id);
        const result = paused ? tr("等待重新连接") : stepResult(step);
        return <li key={id} data-state={paused ? "paused" : state} title={label + " · " + result}>
          <Icon size={16} className={active ? "spin" : ""} aria-label={result} />
          {id === "services" ? tr("启动应用服务") : label}
          {!active && state !== "done" && <span>{result}</span>}
        </li>;
      })}
    </ol>
  </section>;
}

function AppLink({ icon: Icon, title, subtitle, onClick, disabled, ...props }) {
  return <button type="button" className="cc-app-link" onClick={onClick}
    disabled={disabled} aria-label={tr("打开") + " " + tr(title)} {...props}>
    <span className="cc-app-icon"><Icon size={22} /></span>
    <span><strong>{tr(title)}</strong><small>{tr(subtitle)}</small></span>
    <ArrowUpRight size={16} />
  </button>;
}

const checkHelp = {
  guest_settings:"确认独立系统的时区与语言设置", filesystem_boundary:"检查共享范围和主机私有目录隔离",
  egress_policy:"检查环境外网是否经指定出口", management_boundary:"确认客机无法使用主机管理接口",
  udp_policy:"检查 UDP 流量是否符合网络策略", ipv6_policy:"检查 IPv6 流量是否符合网络策略",
  proxy_transport:"验证终端能否经当前线路通信", dns_transport:"检查域名解析是否使用指定通道",
  browser_settings:"检查浏览器报告的语言与时区", fail_closed:"确认代理中断时不会转为直连",
  exit_consistency:"比较各通道使用的出口地址",
};
const descriptions = {
  waiting: "待检测", active: "检测中", passed: "通过", failed: "未通过",
  unknown: "未确认", stale: "待复检",
};

function Assessment({ status, options, timezone, onDetails, onLines, onRetry, recovery }) {
  const { rows, checking, healthy, run, duration } = assessment(status, options);
  const list = useRef(null);
  const follow = useRef(true);
  const stopFollowing = () => { follow.current = false; };
  // A poll may deliver several results together. Reveal only confirmed passes,
  // one at a time. Failures are always shown immediately.
  const passed = rows.filter(row => row.state === "passed").map(row => row.id);
  const [shown, setShown] = useState(() => ({ run, ids: checking ? [] : passed }));
  const shownIds = run === shown.run ? shown.ids : [];
  const next = checking && passed.find(id => !shownIds.includes(id));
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
  const problem = rows.find(row => row.state === "failed");
  const blocked = status.vm_running && (problem || (!checking && (status.safety?.error || status.network_error)));
  const count = checking ? passed.filter(id => shownIds.includes(id)).length : passed.length;
  const focus = problem?.id || current;
  const checked = Math.max(...rows.map(row => Date.parse(row.checkedAt)));
  const checkedTime = finished && Number.isFinite(checked) ? new Date(checked).toLocaleTimeString() : "";

  useEffect(() => {
    follow.current = true;
    list.current.scrollTop = 0;
  }, [run]);
  useEffect(() => {
    if (!focus || !follow.current) return;
    const box = list.current;
    const item = box.children[rows.findIndex(row => row.id === focus)];
    if (!item) return;
    const { top, bottom } = item.getBoundingClientRect();
    const bounds = box.getBoundingClientRect();
    if (bottom > bounds.bottom) box.scrollTop += bottom - bounds.bottom;
    else if (top < bounds.top) box.scrollTop += top - bounds.top;
  }, [focus, run]);

  const Badge = finished ? ShieldCheck : failed ? ShieldAlert : checking || next ? LoaderCircle : Shield;
  const summary = options.disconnected ? tr("等待重新连接") :
    failed ? rows.filter(row => row.state === "failed").length + " " + tr("项未通过") :
    checking ? tr("检测中") + " · " + count + " / " + rows.length :
    !status.vm_running ? tr("启动后检查") + " " + rows.length + " " + tr("项") :
    !run ? tr("恢复联网后复检") + " " + rows.length + " " + tr("项") :
    finished ? count + " / " + rows.length + " " + tr("通过") : tr("等待确认") + " · " + count + " / " + rows.length;
  return <section className="cc-surface cc-assessment" aria-label={tr("环境检测")}>
    <header>
      <h2 id="cc-assessment-title">
        <Badge className={finished ? "cc-shield" : failed ? "cc-failure" : checking || next ? "spin" : ""}
          size={23} aria-hidden="true" />
        {tr("环境检测")}
        <small role="status" aria-atomic="true">{summary}{checkedTime && " · " + tr("上次检查 {0}", checkedTime)}
          {finished && duration !== null && " · " + tr("耗时 {0} 秒", (duration / 1000).toFixed(1))}</small>
      </h2>
      <button type="button" className="cc-inspect" onClick={onDetails} aria-haspopup="dialog">
        <ClipboardList size={15}/>{tr("检查详情")}
      </button>
    </header>
    {recovery && (!blocked || recovery !== "check") &&
      <button type="button" className="cc-inspect" onClick={onRetry}>{tr(actions[recovery])}</button>}
    {blocked && !checking && !options.disconnected && <div className="cc-recovery" role="alert">
      <div><strong>{problem ? tr(problem.title) + " · " + tr("未通过") : tr("网络需要检查")}</strong>
        <p>{problem?.remedy ? <SafetyMessage message={problem.remedy} /> : tr("请查看检查详情，处理后重新检测。")}</p></div>
      {recovery === "check" && <button type="button" onClick={onRetry}>{tr("重新检测")}</button>}
      {(!problem || ["proxy_transport", "dns_transport", "exit_consistency", "fail_closed"].includes(problem.id)) &&
        <button type="button" onClick={onLines}>{tr("更换线路")}</button>}
    </div>}
    <ol ref={list} className="cc-check-list" tabIndex={0} aria-label={tr("环境检测清单")}
      onWheel={stopFollowing} onTouchStart={stopFollowing} onPointerDown={stopFollowing} onKeyDown={stopFollowing}>
      {rows.map(({ id, title, state, remedy, checkedAt }) => {
        const result = id === current ? "active" :
          checking && state === "passed" && !shownIds.includes(id) ? "waiting" : state;
        const Icon = result === "passed" ? ShieldCheck : result === "failed" ? CircleAlert :
          result === "active" ? LoaderCircle : CircleDashed;
        return <li key={id} title={remedy || tr(checkHelp[id] || title)} className="cc-check" data-result={result}>
          <span>{tr(title)}</span>
          <span>{id === "guest_settings" && timezone && <small>{timezone}</small>}
            {result === "passed" && Number.isFinite(Date.parse(checkedAt)) && <small title={tr("检查时间")}>{new Date(checkedAt).toLocaleTimeString()}</small>}
            {tr(descriptions[result])}<Icon className={result === "active" ? "spin" : ""} size={17} aria-hidden="true"/>
          </span>
        </li>;
      })}
    </ol>
  </section>;
}

export function ControlCenter({ status, proxy, settings, view, options, guest,
  startDisabled, installing, onEditSetup, onStop, onSwitch, onLines, onSafety, onBrowser, onDesktop, onCode, onShares,
  browserAvailable, resumeWeb, codeAvailable, desktopAvailable,
  expandSidebar, children }) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const lock = useRef(false);
  const { disconnected } = options;
  const [desktop, setDesktop] = useState(null);
  const inspectDesktop = status.ready && !disconnected && desktopAvailable && !status.job?.running;
  useEffect(() => {
    let live = true;
    setDesktop(null);
    if (inspectDesktop) api("/claude-desktop").then(info => {
      if (live && typeof info?.installed === "boolean") setDesktop(info);
    }).catch(() => {}); // Optional label only. Opening Desktop performs the authoritative check.
    return () => { live = false; };
  }, [inspectDesktop, status.guest_system]);
  const { connected, ready } = view;
  // The initialization gate owns its job, including the interval before
  // the workbench receives its first status poll. Never submit a second start.
  const action = installing ? (onStop && !disconnected ? "stop" : null) : powerAction(status, view, disconnected);
  const recovery = !installing && !pending && status.vm_running && !status.job?.running &&
    ["check", "restart", "lines"].includes(view.action) ? view.action : null;
  const canWork = status.ready && !status.job?.running && !disconnected;
  const line = selectedRoute(proxy);
  const exit = connected && !status.network_error ? maskedExit(status.safety?.exit_ip || status.location?.ip) : "";
  const location = exit && (!status.safety?.exit_ip || status.safety.exit_ip === status.location?.ip)
    ? [status.location?.country, status.location?.city].filter(Boolean).join(" · ") : "";
  const waiting = disconnected ? "等待重新连接" : !canWork ? "等待环境就绪" : "";
  const working = pending || status.job?.running || (!action && !disconnected);
  const cancelStart = action === "stop" && status.job?.running && status.job.kind === "start";
  const stopping = status.job?.running && status.job.kind === "stop";
  const switchLabel = pending ? "正在处理…" : installing && action === "stop" ? "停止安装" : cancelStart ? "取消启动" : actions[action] || view.label;
  const progress = status.job?.running && serviceNames[status.job.kind];
  const warning = !disconnected && powerWarning(status.job);
  const hint = disconnected ? "请重新连接工作台，确认外网状态"
    : progress ? "" : status.job?.running ? status.job.message
    : action === "lines" ? "导入订阅或节点后即可启动"
    : action === "first" ? "首次启动时选择线路并创建独立环境"
    : action === "start" ? "打开开关，启动环境并检查网络"
    : ready ? "环境运行中 · 网络检查通过" : status.network_error || status.safety?.error ||
      (view.action === "check" ? "环境仍在运行，文件和终端仍可使用" : "");
  async function toggle(target) {
    if (lock.current || !target) return;
    const current = connectionView(status, options);
    if (!installing && (target === action ? powerAction(status, current, disconnected) : current.action) !== target) {
      setError("网络状态已变化，请确认后重试");
      return;
    }
    lock.current = true;
    setPending(true);
    setError("");
    try { await (target === "stop" ? onStop() : onSwitch(target)); }
    catch (e) { setError(e.message); }
    finally { lock.current = false; setPending(false); }
  }

  return <section className="cc-home" aria-label={tr("工作台首页")}>
    <div className="cc-home-inner">
      {expandSidebar}
      <div className="cc-surface cc-overview" data-connected={ready} data-state={ready ? "ready" : connected ? "pending" : working ? "busy" : "offline"}>
        <div className="cc-hero">
          <div className="cc-lead">
            <div className="cc-signal" role="status">
              <strong><i />{tr(view.label)}</strong>
              {warning ? <span className="cc-power-warning" role="alert">{warning}</span> :
                hint && <span><SafetyMessage message={hint} /></span>}
            </div>
            <h1>{tr(view.title)}</h1>
            <div className="cc-chips">
              {onEditSetup && <button type="button" onClick={onEditSetup}>{tr("更改环境设置")}</button>}
              {action !== "lines" && (!onEditSetup || line) && <button className="cc-route-link" title={line || tr("选择线路")} onClick={onLines}>
                <Globe2 size={15} /><b>{location || line || tr(proxy?.active ? "自备线路" : "选择线路")}</b>
                {location && line && <span>{line}</span>}<ChevronRight size={13} />
              </button>}
              {exit && <span>{tr("出口")} <b dir="ltr">{exit}</b></span>}
              {connected && <NetworkLatency key={proxy?.selected + ":" + proxy?.revision}
                selected={proxy?.selected} revision={proxy?.revision} enabled={ready && !status.job?.running} />}
            </div>
          </div>
          <button type="button" className="cc-power" onClick={() => toggle(action)}
            aria-pressed={Boolean(status.vm_running)} aria-label={tr(switchLabel)} title={tr(switchLabel)}
            disabled={!action || pending || (action === "start" && startDisabled)}>
            <span className="cc-track"><span>{working ? <LoaderCircle className="spin" size={19}/> : <Power size={19}/>}</span></span>
            <b>{tr(stopping ? "停止中" : action === "stop" && !pending ? switchLabel : working ? "处理中" :
              action === "start" && guest?.pending ? "继续安装" :
              ["lines", "first", "start"].includes(action) ? "一键启动" : switchLabel)}</b>
          </button>
        </div>
        {error && <p className="cc-notice" role="alert"><SafetyMessage message={error} /></p>}
        {progress ? <PowerProgress job={status.job} disconnected={disconnected} /> :
          <ServiceStatus status={status} disconnected={disconnected} installing={installing} />}
      </div>
      {children}
      <div className="cc-apps" role="group" aria-label={tr("快捷启动")}>
        <AppLink icon={Globe2} title="Claude 网页版" subtitle={waiting || (!ready ? "等待网络检测通过" : !browserAvailable ? "当前系统不支持" : resumeWeb ? "继续浏览" : "在内置浏览器打开")}
          disabled={!ready || !canWork || !browserAvailable} onClick={onBrowser}/>
        <AppLink icon={Monitor} title="Claude Desktop" subtitle={waiting || (!desktopAvailable ? "当前系统不支持" : !desktop ? "安装或打开桌面应用" : desktop.running ? "返回桌面应用" : desktop.installed ? "打开桌面应用" : "安装桌面应用")}
          disabled={!canWork || !desktopAvailable} onClick={onDesktop}/>
        {onShares ? <AppLink icon={FolderLock} title="共享文件管理" subtitle="管理项目与本机文件夹权限"
          disabled={disconnected || status.job?.running} onClick={onShares}/> :
        <AppLink icon={SquareTerminal} title="Claude Code" subtitle={waiting || (!codeAvailable ? "暂不可用" : "在项目中开始编程")}
          disabled={!canWork || !codeAvailable} onClick={onCode}/>}
      </div>
      <Assessment onLines={onLines} onRetry={() => toggle(recovery)} recovery={recovery} status={status} timezone={settings.timezone} onDetails={onSafety}
        options={{ disconnected, starting: pending && action === "start" }} />
    </div>
  </section>;
}
