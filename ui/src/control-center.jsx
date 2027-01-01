import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { CheckCircle2, ChevronRight, CircleAlert, ClipboardList, CircleDashed,
  ArrowUpRight, Globe2, LoaderCircle, Power, Shield, ShieldAlert, ShieldCheck } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { assessment, componentUpdateBlocked, connectionView, exitAddress, powerAction, selectedRoute } from "./control-center.mjs";
import { api } from "./api";
import { NetworkLatency } from "./network-latency";
import { LauncherArt } from "./launcher-art";
import { HomeExit } from "./exit-info.jsx";
import { useDesktopUpdate } from "./desktop-update";
import { useWindowVisibility } from "./window-visibility";
import { SafetyMessage } from "./safety-message";
import { FirstInstallCard } from "./first-install-card";
import { ProxySettings } from "./proxy-settings";

const actions = {
  first: "首次启动 CCBox 环境", start: "启动 CCBox 环境", activate: "打开工作台", lines: "配置网络与代理",
  check: "检测并恢复联网", restart: "重启并检查", stop: "停止环境",
};

const serviceNames = {
  start: {
    prepare: "准备环境", proxy: "启动代理", inspect: "检查环境状态", exit: "验证代理出口",
    setup: "安装环境组件", services: "启动浏览器、编辑器与文件共享",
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

function AppLink({ kind, title, subtitle, onClick, disabled, disabledReason }) {
  return <button type="button" className="cc-app-link" onClick={onClick}
    disabled={disabled} aria-label={tr("打开") + " " + tr(title)} aria-description={tr(disabled && disabledReason ? disabledReason : subtitle)}>
    <LauncherArt kind={kind} />
    <span><strong>{tr(title)}</strong><small>{tr(subtitle)}</small></span>
    <ArrowUpRight className="cc-launch-arrow" size={17} aria-hidden="true" />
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

function Assessment({ alerts, status, options, timezone, onDetails, onLines, onRetry, recovery }) {
  const { rows, checking, waiting, healthy, run, duration } = assessment(status, options);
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
  const blocked = status.vm_running && !componentUpdateBlocked(status) && (problem || (!checking && (status.safety?.error || status.network_error)));
  const count = checking ? passed.filter(id => shownIds.includes(id)).length : passed.length;
  const checked = Math.max(...rows.map(row => Date.parse(row.checkedAt)));
  const checkedTime = finished && Number.isFinite(checked) ? new Date(checked).toLocaleTimeString() : "";

  const Badge = finished ? ShieldCheck : failed ? ShieldAlert : checking || next ? LoaderCircle : Shield;
  const summary = options.disconnected ? tr("等待重新连接") :
    waiting ? tr("待检测") + " · 0 / " + rows.length :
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
    <div className="cc-assessment-body" tabIndex={0} role="group" aria-labelledby="cc-assessment-title">
      {alerts}
      {recovery && (!blocked || recovery !== "check") &&
        <button type="button" className="cc-inspect" onClick={onRetry}>{tr(actions[recovery])}</button>}
      {blocked && !checking && !options.disconnected && <div className="cc-recovery" role="alert">
        <div><strong>{problem ? tr(problem.title) + " · " + tr("未通过") : tr("网络需要检查")}</strong>
          <p>{problem?.remedy ? <SafetyMessage message={problem.remedy} /> : tr("请查看检查详情，处理后重新检测。")}</p></div>
        {recovery === "check" && <button type="button" onClick={onRetry}>{tr("重新检测")}</button>}
        {(!problem || ["proxy_transport", "dns_transport", "exit_consistency", "fail_closed"].includes(problem.id)) &&
          <button type="button" onClick={onLines}>{tr("更换线路")}</button>}
      </div>}
      <ol className="cc-check-list" aria-label={tr("环境检测清单")}>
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
    </div>
  </section>;
}

export function ControlCenter({ alerts, status, proxy, settings, view, options, guest, exitInfo,
  startDisabled, installing, onEditSetup, onStop, onSwitch, onLines, onSafety, onBrowser, onDesktop, onCode,
  browserAvailable, codeAvailable, desktopAvailable, linuxDesktop, ai,
  homeInstall, installJob, onInstallDetails, onConfirm, expandSidebar, children }) {
  const [editRoute, setEditRoute] = useState(false);
  const routePanel = useRef(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const lock = useRef(false);
  const { disconnected } = options;
  const [desktopVersion, setDesktopVersion] = useState(null);
  const inspectDesktop = linuxDesktop && desktopAvailable && status.ready && status.vm_running && !disconnected && !status.job?.running;
  useEffect(() => {
    let live = true;
    setDesktopVersion(null);
    if (inspectDesktop) api("/claude-desktop").then(info => {
      if (live && info?.installed) setDesktopVersion(info.version);
    }).catch(() => {}); // Desktop can still check when opened.
    return () => { live = false; };
  }, [inspectDesktop, status.guest_system]);
  const { connected, ready } = view;
  // Warm the version cache silently. Only the Desktop toolbar presents updates.
  const windowVisible = useWindowVisibility();
  useDesktopUpdate(desktopVersion, inspectDesktop && windowVisible);
  // The initialization gate owns its job, including the interval before
  // the workbench receives its first status poll. Never submit a second start.
  const action = installing ? (onStop && !disconnected ? "stop" : null) : powerAction(status, view, disconnected);
  const recovery = !installing && !pending && status.vm_running && !status.job?.running &&
    ["check", "restart", "lines"].includes(view.action) ? view.action : null;
  const canWork = status.ready && !status.job?.running && !disconnected;
  // Opening the desktop also provides offline access and installation recovery.
  const canOpenDesktop = status.vm_running && !status.job?.running && !disconnected && desktopAvailable;
  const line = selectedRoute(proxy);
  // The address, location and score must describe the same verified exit.
  const showExit = status.exit_management && exitInfo && (exitInfo.live || ready);
  const startSteps = installJob?.kind === "start" ? installJob.power?.steps || [] : [];
  const checkingInstall = startSteps.some(step => step.id === "network" && step.state !== "skipped");
  const routeVerified = homeInstall && !disconnected && status.exit_management && installJob?.running &&
    startSteps.some(step => step.id === "exit" && step.state === "done") &&
    status.location?.ip && status.location.ip === status.safety?.exit_ip && !status.safety?.error;
  const preview = routeVerified ? exitAddress(status.location.ip) : "";
  const address = status.exit_management ? exitInfo?.live?.ip : status.safety?.exit_ip || status.location?.ip;
  const exit = connected && !status.network_error ? exitAddress(address) : "";
  const loc = preview || status.location?.ip === address ? status.location : exitInfo?.quality;
  const location = (exit || preview) && [...new Set([loc?.country, loc?.city || loc?.region].filter(Boolean))].join(" · ");
  const waiting = disconnected ? "等待重新连接" : !canWork ? "等待环境就绪" : "";
  const working = pending || status.job?.running || (!action && !disconnected);
  const cancelStart = action === "stop" && status.job?.running && status.job.kind === "start";
  const stopping = status.job?.running && status.job.kind === "stop";
  const installActive = installing || (homeInstall && installJob?.kind === "start" && installJob.running);
  const canConfigure = homeInstall && !installActive && !stopping;
  const inlineRoute = canConfigure && (editRoute || (options.setupProxy && Boolean(proxy)));
  useEffect(() => {
    if (!canConfigure) setEditRoute(false);
  }, [canConfigure]);
  function configureRoute() {
    setEditRoute(true);
    requestAnimationFrame(() => routePanel.current?.scrollIntoView({block: "nearest"}));
  }
  const switchLabel = pending ? "正在处理…" : installActive && action === "stop" ? "停止安装" : cancelStart ? "取消启动" : actions[action] || view.label;
  const resume = status.home_installation === "resume";
  const installAction = options.firstLaunch ? "first" : options.setupProxy ? "lines" : "start";
  const progress = status.job?.running && serviceNames[status.job.kind];
  const maintenance = componentUpdateBlocked(status);
  const warning = !disconnected && !maintenance && powerWarning(status.job);
  const hint = disconnected ? "请重新连接工作台，确认外网状态"
    : maintenance ? "请先更新环境组件，再检查网络"
    : progress ? "" : status.job?.running ? status.job.message
    : action === "lines" ? "导入订阅或节点后即可启动"
    : action === "first" ? "首次启动时选择线路并创建独立环境"
    : action === "start" ? "打开开关，启动环境并检查网络"
    : ready ? "环境运行中 · 网络检查通过" : status.network_error || status.safety?.error ||
      (view.action === "check" ? "环境仍在运行，文件和终端仍可使用" : "");
  async function toggle(target) {
    if (lock.current || !target) return;
    if (canConfigure && (target === "lines" || target === "first" && options.setupProxy ||
        inlineRoute && (target === "first" || target === "start"))) return configureRoute();
    const current = connectionView(status, options);
    const resumeGuest = resume && target === "start" && !options.setupProxy && !status.job?.running && !disconnected;
    if (!installing && !resumeGuest && (target === action ? powerAction(status, current, disconnected) : current.action) !== target) {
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
      {!homeInstall && <div className="cc-surface cc-overview" data-connected={ready} data-state={ready ? "ready" : connected ? "pending" : working ? "busy" : "offline"}>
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
              {exit && <button type="button" onClick={onLines}>{tr("出口 IP")} <b dir="ltr">{exit}</b></button>}
              {connected && <NetworkLatency key={proxy?.selected + ":" + proxy?.revision}
                selected={proxy?.selected} revision={proxy?.revision} enabled={ready && !status.job?.running} />}
            </div>
          </div>
          {showExit && <HomeExit info={exitInfo} onOpen={onLines} />}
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
      </div>}
      {homeInstall && <div className="cc-install-banner">
        <h1>{tr(installActive ? "正在准备你的环境" : "准备启动 CCBox")}</h1>
        {onEditSetup && !installActive && <button type="button" onClick={onEditSetup}>{tr("更改环境设置")}</button>}
        {preview && <span>{tr("出口 IP")} <b dir="ltr">{preview}</b></span>}
        {error && <p role="alert"><SafetyMessage message={error}/></p>}
      </div>}
      {homeInstall ? <FirstInstallCard first={options.firstLaunch} job={installJob} installing={installing} resume={resume}
        proxy={proxy} onLines={configureRoute} checking={checkingInstall} disconnected={disconnected}
        onStop={action === "stop" && !pending ? () => toggle("stop") : null}
        needsRoute={options.setupProxy} onDetails={onInstallDetails} onAction={() => toggle(installAction)}
        disabled={pending || disconnected || Boolean(status.job?.running) ||
          (installAction === "start" && startDisabled && !(resume && status.vm_running))}>
        {inlineRoute && <div ref={routePanel} className="cc-route-setup">
          <ProxySettings initializing status={status} onConfirm={onConfirm}
            onApplied={() => setEditRoute(true)}
            nextDisabled={pending || disconnected || (startDisabled && !(resume && status.vm_running))}
            nextReason={disconnected ? tr("工作台连接已中断，请重新连接。") : startDisabled ? tr("请检查上方的系统要求，完成环境检查后继续。") : ""}
            onNext={async applied => {
              if (lock.current) return;
              lock.current = true;
              setPending(true);
              setError("");
              try {
                await onSwitch(options.firstLaunch ? "first" : "start", applied);
                setEditRoute(false);
              } finally { lock.current = false; setPending(false); }
            }} />
        </div>}
      </FirstInstallCard>
      : <div className={ai?.rows.length ? "cc-apps cc-apps-expanded" : "cc-apps"} role="group" aria-label={tr("快捷启动")}>
        <AppLink kind="web" title="Claude 网页版" subtitle="在浏览器中对话" onClick={onBrowser}
          disabled={!ready || !canWork || !browserAvailable}
          disabledReason={waiting || (!browserAvailable ? "当前系统不支持" : "等待网络检测通过")} />
        <AppLink kind="desktop" title="Claude 桌面版" subtitle="打开桌面应用" onClick={onDesktop}
          disabled={!canOpenDesktop} disabledReason={!desktopAvailable ? "当前系统不支持" : waiting} />
        <AppLink kind="code" title="Claude Code" subtitle="在终端中编程" onClick={onCode}
          disabled={!canWork || !codeAvailable} disabledReason={waiting || "暂不可用"} />
        {ai?.rows.map(row => {
          const action = row.external || row.unavailable || row.pending || ai.disabled ? "管理" : !row.installed ? "安装" : row.session ? "回到窗口" : row.target ? "打开" : "添加账号";
          const subtitle = row.unavailable ? tr("暂时无法核实此应用，请稍后刷新。") : row.target ? tr("{0} · {1}", tr(action), row.target.label) : tr(action);
          return <button key={row.provider} className="cc-app-link" type="button" title={subtitle}
            disabled={row.unavailable || (ai.busy && !row.session)} onClick={() => row.session || (row.installed && ai.online && !row.external)
              ? ai.open(row) : ai.manage(row.provider)}>
            <LauncherArt kind={row.provider} />
            <span><strong>{row.name}</strong><small>{subtitle}</small></span>
            <ArrowUpRight className="cc-launch-arrow" size={17} aria-hidden="true" />
          </button>;
        })}
      </div>}
      {children}
      {(!homeInstall || checkingInstall) ? <Assessment alerts={alerts} onLines={onLines} onRetry={() => toggle(recovery)} recovery={recovery} status={status} timezone={settings.timezone} onDetails={onSafety}
        options={{ disconnected, starting: pending && action === "start" }} /> : alerts}
    </div>
  </section>;
}
