import React from "react";
import { SafetyMessage } from "./safety-message";
import { translate as tr } from "./message-catalog.mjs";
import { setupFailureMessage } from "./onboarding-state.mjs";
import { ArrowDownToLine, Box, Layers3, PackageOpen, SlidersHorizontal } from "lucide-react";
import "./setup-progress.css";

const stages = [
  ["image", "系统镜像", ArrowDownToLine],
  ["packages", "系统软件", Layers3],
  ["tools", "开发工具", PackageOpen],
  ["services", "环境服务", SlidersHorizontal],
];

function bytes(value) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++; }
  return `${Number(value.toFixed(unit && value < 100 ? 1 : 0))} ${units[unit]}`;
}

function duration(seconds) {
  const parts = [Math.floor(seconds / 60) % 60, seconds % 60];
  if (seconds >= 3600) parts.unshift(Math.floor(seconds / 3600));
  return parts.map(value => String(value).padStart(2, "0")).join(":");
}

const quietLimit = 60;

export function InstallMeter({ job, heading, disconnected, percent = null, meter }) {
  const activity = job.install_activity;
  const quiet = activity?.quiet;
  const waiting = quiet >= quietLimit;
  const feedback = disconnected ? tr("连接已中断，等待重新连接以确认安装状态") :
    waiting ? tr("已有 {0} 未收到新反馈，可查看操作详情", duration(quiet)) :
    !activity ? "" : quiet > 0 ? tr("{0} 秒前收到安装反馈", quiet) : tr("刚刚收到安装反馈");
  return <>
    <div role="progressbar" aria-label={heading}
      aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent ?? undefined}
      aria-valuetext={percent !== null ? `${percent}%，${meter}` : meter || undefined}
      className={`setup-meter${percent !== null ? "" : disconnected || waiting ? " setup-meter-waiting" : " setup-meter-active"}`}>
      <span style={percent !== null ? { width: `${percent}%` } : undefined} />
    </div>
    {feedback && <div className="setup-activity" data-waiting={disconnected || waiting}>
      {!disconnected && activity && <span>{tr("已用时 {0}", duration(activity.elapsed))}</span>}
      <span>{feedback}</span>
    </div>}
  </>;
}

export function SetupProgress({ job, onDetails, onStop, onRetry, disconnected, submitting, embedded = false }) {
  const { phase, label, received, total, bytes_per_second, operation } = job.setup_progress;
  const native = job.kind === "guest-install";
  const windows = native && job.setup_progress.system === "windows-11";
  const stage = stages.find(([key]) => key === phase);
  const booting = operation === "boot";
  const Icon = booting ? Box : stage?.[2] || Box;
  const hasBytes = Number.isFinite(received) && received >= 0;
  const knownSize = hasBytes && Number.isFinite(total) && total > 0 && received <= total;
  const showSpeed = !disconnected && !(job.install_activity?.quiet >= quietLimit) &&
    operation !== "verify" && Number.isFinite(bytes_per_second) && bytes_per_second > 0;
  const minutes = knownSize && showSpeed && total > received
    ? Math.ceil((total - received) / bytes_per_second / 60) : 0;
  const percent = knownSize ? Math.floor(received / total * 100) : null;
  const failed = Boolean(job.error);
  const waitingForWindows = windows && operation === "oobe";
  const canContinue = failed || (waitingForWindows && !job.running);
  const meter = knownSize ? `${bytes(received)} / ${bytes(total)}` : hasBytes ? `已接收 ${bytes(received)}` : "";
  const heading = operation === "package-lock" && job.setup_progress.lock_seconds > 0
    ? tr("正在等待软件包锁，已等待 {0} 秒", job.setup_progress.lock_seconds)
    : tr(failed && booting ? "Linux 基础环境启动失败" : label || stage?.[1] || "正在准备环境");
  const bootHelp = "请查看操作详情，或导出诊断包以确认启动失败的原因。";
  const localizedBootHelp = tr(bootHelp);
  const localizedError = setupFailureMessage(job.error, tr);
  const errorText = booting && localizedError === job.error && localizedBootHelp !== bootHelp
    ? localizedBootHelp : localizedError;
  return <section className={`setup-progress${failed ? " setup-progress-failed" : ""}`} aria-label={tr("环境安装进度")}>
    {!embedded && job.kind !== "setup" && <ol className="setup-stages" aria-label={tr("安装阶段")}>
      {stages.map(([key, name]) => <li key={key} aria-current={key === phase ? "step" : undefined}>{tr(key === "image" && booting ? "系统启动" : native && key === "image" ? "安装材料" : native && key === "packages" ? "系统安装" : name)}</li>)}
    </ol>}
    <div className="setup-transfer">
      <div className="setup-transfer-heading">
        <span className="setup-transfer-icon"><Icon size={19} aria-hidden="true" /></span>
        <div className="setup-transfer-description">
          <h2>{heading}{operation === "prefetch" && job.setup_progress.package_count > 0 && ` (${job.setup_progress.package_index}/${job.setup_progress.package_count})`}</h2>
          {minutes > 0 && !failed && <span className="setup-transfer-bytes">{tr("预计还需 {0} 分钟", minutes)} · </span>}
          {meter && <span className="setup-transfer-bytes">{meter}</span>}
          {hasBytes && showSpeed && <span className="setup-transfer-bytes"> · {bytes(bytes_per_second)}/s</span>}
        </div>
        {knownSize && <strong className="setup-transfer-number">{percent}<small>%</small></strong>}
      </div>
      {!failed && !waitingForWindows && job.running && <InstallMeter job={job} heading={heading}
        disconnected={disconnected} percent={percent} meter={meter} />}
      {windows && operation === "account" && <p className="setup-transfer-hint">为虚拟 Windows 设置新的本地管理员名称和密码。安装后用此账户登录客机，并在继续安装时再次输入。</p>}
      {waitingForWindows && <p className="setup-transfer-hint">在虚拟机连接（VMConnect）窗口选择 Windows 版本、磁盘和区域，使用安装前设置的本地管理员登录桌面，再回到 CCBox 继续。本轮 PowerShell 创建窗口会自动关闭。</p>}
      {windows && operation === "credentials" && <p className="setup-transfer-hint">确认客机已登录桌面，在 PowerShell 安装窗口输入客机管理员账户。请保持该窗口开启，等待组件安装结束。</p>}
      {windows && ["media", "tools", "services"].includes(operation) && <p className="setup-transfer-hint">请保持 PowerShell 安装窗口开启，CCBox 完成组件安装后会自动关闭。</p>}
      {failed && <>
        <p className="setup-transfer-error" role="alert"><SafetyMessage message={errorText} /></p>
        <p className="setup-transfer-hint">{tr(booting ? "可在原安装目录继续，无需删除已下载的镜像。" : "可手动继续安装，已保存的下载会尝试续传。")}</p>
      </>}
    </div>
    <div className="setup-transfer-actions">
      <button className="text-button" type="button" onClick={onDetails}>{tr("操作详情")}</button>
      {canContinue
        ? <button type="button" className="primary" onClick={onRetry} disabled={disconnected || submitting}>{tr(waitingForWindows && !failed ? "已进入桌面，继续安装" : "继续安装")}</button>
        : onStop && <button type="button" onClick={onStop} disabled={disconnected || submitting}>{tr("停止安装")}</button>}
    </div>
  </section>;
}
