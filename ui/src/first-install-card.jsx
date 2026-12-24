import React from "react";
import { ArrowRight, Check, CircleAlert, PackageOpen } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { routeSubscriptionExpired, setupFailureMessage } from "./onboarding-state.mjs";
import { SafetyMessage } from "./safety-message";
import { SetupProgress } from "./setup-progress";

const stages = ["系统镜像", "网络线路", "软件安装", "环境检测"];

// Count confirmed milestones, not elapsed time. Individual downloads retain
// their own byte counters. The final network checks have a separate checklist.
function InstallationMeter({ job, checking }) {
  const step = job.power?.steps?.at(-1)?.id;
  const phase = job.setup_progress?.phase;
  const reached = checking ? 7 : step === "attach" ? 6 :
    step === "services" || phase === "services" ? 5 :
    phase === "tools" ? 4 : phase === "packages" ? 3 :
    phase === "image" || step === "setup" || step === "environment" ? 2 : 1;
  // A later optional package can emit another packages event.
  const [done, setDone] = React.useState(reached);
  if (reached > done) setDone(reached);
  return <div className="cc-install-total">
    <span>{tr("安装总进度")}</span>
    <div className="setup-meter" role="progressbar" aria-label={tr("安装总进度")}
      aria-valuemin={0} aria-valuemax={7} aria-valuenow={done}>
      <span style={{width: `${100 * done / 7}%`}}/>
    </div>
    <b>{done} / 7</b>
  </div>;
}

export function FirstInstallCard({ job, installing, resume, needsRoute, proxy, onLines, checking, disabled, onAction, onDetails }) {
  const start = job?.kind === "start";
  const stopping = job?.kind === "stop" && job.running;
  const active = installing || (start && job.running) || stopping;
  const failure = !active && start && !job.canceled && job.error;
  const interrupted = resume || (start && job.canceled) || job?.kind === "stop";
  const progress = start && !checking && job.setup_progress;
  const routeStep = start && job.power?.steps?.find(step =>
    ["proxy", "exit"].includes(step.id) && ["running", "failed"].includes(step.state));
  const expired = !active && !needsRoute && !progress && (!failure || routeStep) && routeSubscriptionExpired(proxy);
  const checkRoute = expired || (failure && routeStep?.id === "exit");
  const current = checking ? 3 : !progress && (needsRoute || expired || routeStep) ? 1 : 2;
  const title = stopping ? "正在停止安装" : active && checking ? "正在检测环境" : active ? "正在安装环境" : failure ? "环境安装未完成" :
    interrupted ? "继续安装环境" : "首次环境安装";
  const description = expired ? tr("上次更新显示当前线路的订阅已到期。请刷新订阅或更换线路。") :
    checkRoute ? tr("无法验证线路出口。请检查当前线路或切换节点后重试。") :
    failure ? setupFailureMessage(failure, tr) :
    active && checking ? tr("软件已安装，正在检查环境和网络。") :
    active ? job?.message || tr("正在准备独立环境") :
    tr(needsRoute ? "系统镜像已就绪，配置网络线路后即可继续安装。" :
      interrupted ? "已保留安装进度，可以继续安装。" : "线路已配置，开始安装客机软件和开发工具。");
  const button = needsRoute ? "配置网络线路" : failure ? "重试安装" : interrupted ? "继续安装" : "开始安装";
  const Icon = failure ? CircleAlert : PackageOpen;
  return <section className={`cc-surface cc-install-card${active ? " cc-first-install" : ""}`} aria-label={tr("首次环境安装")}>
    <div className="cc-install-head">
      <span className="cc-install-icon" data-error={Boolean(failure)}><Icon size={23} strokeWidth={1.65}/></span>
      <div className="cc-install-copy">
        <h2 aria-live="polite">{tr(title)}</h2>
        {(!active || !progress) && <div className="cc-install-copy-text" role={failure ? "alert" : undefined}>
          <SafetyMessage message={description} />
        </div>}
      </div>
      {!active && <button className="cc-install-action" type="button" disabled={disabled} onClick={onAction}>
        {tr(button)}<ArrowRight size={16} aria-hidden="true"/>
      </button>}
    </div>
    {active && start && <InstallationMeter key={job.id} job={job} checking={checking} />}
    {active && progress && <SetupProgress job={job} embedded onDetails={onDetails} />}
    {(active && !progress || failure || checkRoute || (start && job.canceled)) && <div className="cc-install-info">
      {checkRoute && <button type="button" className="text-button" onClick={onLines}>{tr("检查线路")}</button>}
      {(start || job?.log) && <button type="button" className="text-button" onClick={onDetails}>{tr("操作详情")}</button>}
    </div>}
    <ol className="cc-install-steps" aria-label={tr("安装阶段")}>
      {stages.map((label, index) => <li key={label} data-done={index < current} aria-current={index === current ? "step" : undefined}>
        <span>{index < current ? <Check size={13} strokeWidth={2.5}/> : index + 1}</span>{tr(label)}
      </li>)}
    </ol>
  </section>;
}
