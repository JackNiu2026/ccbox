import React from "react";
import { ArrowRight, Check, CircleAlert, LoaderCircle, PackageOpen } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { routeSubscriptionExpired, setupFailureMessage } from "./onboarding-state.mjs";
import { SafetyMessage } from "./safety-message";
import { InstallMeter, SetupProgress } from "./setup-progress";

const stages = ["准备系统", "网络线路", "软件安装", "环境检测"];

export function InstallSteps({ current }) {
  return <ol className="cc-install-steps" aria-label={tr("安装阶段")}>
    {stages.map((label, index) => <li key={label} data-done={index < current} aria-current={index === current ? "step" : undefined}>
      <span>{index < current ? <Check size={13} /> : index + 1}</span>{tr(label)}
    </li>)}
  </ol>;
}

export function FirstInstallCard({ job, installing, resume, needsRoute, proxy, onLines, checking, disconnected, disabled, onAction, onDetails, onStop, first, children }) {
  const start = job?.kind === "start";
  const stopping = job?.kind === "stop" && job.running;
  const active = installing || (start && job.running) || stopping;
  const failure = !active && start && !job.canceled && job.error;
  const interrupted = resume || (start && job.canceled) || job?.kind === "stop";
  const progress = (start || job?.kind === "setup") && !checking && job.setup_progress;
  const routeStep = start && job.power?.steps?.find(step =>
    ["proxy", "exit"].includes(step.id) && ["running", "failed"].includes(step.state));
  const expired = !active && !needsRoute && !progress && (!failure || routeStep) && routeSubscriptionExpired(proxy);
  const checkRoute = expired || (failure && routeStep?.id === "exit");
  const current = children ? 1 : checking ? 3 : !progress && (needsRoute || expired || routeStep) ? 1 : 2;
  const title = stopping ? "正在停止安装" : active && checking ? "正在检测环境" : active ? "正在安装环境" : failure ? "环境安装未完成" :
    interrupted ? "继续安装环境" : "首次环境安装";
  const description = expired ? tr("上次更新显示当前线路的订阅已到期。请刷新订阅或更换线路。") :
    checkRoute ? tr("无法验证线路出口。请检查当前线路或切换节点后重试。") :
    failure ? setupFailureMessage(failure, tr) :
    active && checking ? tr("软件已安装，正在检查环境和网络。") :
    active ? job?.message || tr("正在准备独立环境") :
    tr(needsRoute ? "系统镜像已就绪，配置网络线路后即可继续安装。" :
      interrupted ? "已保留安装进度，可以继续安装。" : "线路已配置，开始安装客机软件和开发工具。");
  const button = needsRoute ? "配置网络线路" : failure ? "重试安装" : interrupted ? "继续安装" : first ? "首次启动 CCBox 环境" : "开始安装";
  const busy = active && !disconnected;
  const Icon = failure ? CircleAlert : busy ? LoaderCircle : PackageOpen;
  return <section className={`cc-surface cc-install-card${active ? " cc-first-install" : ""}`} aria-label={tr("首次环境安装")}>
    <InstallSteps current={current} />
    <div className="cc-install-head">
      <span className="cc-install-icon" data-error={Boolean(failure)}>
        <Icon aria-hidden="true" className={busy ? "spin" : undefined} size={23} strokeWidth={busy ? 2.3 : 1.65}/>
      </span>
      <div className="cc-install-copy">
        <h2 aria-live="polite">{tr(children ? "配置网络线路" : title)}</h2>
        {(!active || !progress) && <div className="cc-install-copy-text" role={failure ? "alert" : undefined}>
          {children ? tr("导入 Clash、FlClash 等客户端使用的订阅，选择节点后点击「下一步」继续安装。之后可在「线路」中调整。") : <SafetyMessage message={description} />}
        </div>}
      </div>
      {active && !stopping && onStop && <button type="button" onClick={onStop}>{tr("停止安装")}</button>}
      {!active && !children && <button className="cc-install-action" type="button" disabled={disabled} onClick={onAction}>
        {tr(button)}<ArrowRight size={16} aria-hidden="true"/>
      </button>}
    </div>
    {children}
    {active && progress && <SetupProgress job={job} embedded disconnected={disconnected} onDetails={onDetails} />}
    {active && !progress && !checking && !stopping && job?.running &&
      <InstallMeter job={job} heading={tr(title)} disconnected={disconnected} />}
    {(active && !progress || failure || checkRoute || (start && job.canceled)) && <div className="cc-install-info">
      {checkRoute && !children && <button type="button" className="text-button" onClick={onLines}>{tr("检查线路")}</button>}
      {(start || job?.running || job?.log) && <button type="button" className="text-button" onClick={onDetails}>{tr("操作详情")}</button>}
    </div>}
  </section>;
}
