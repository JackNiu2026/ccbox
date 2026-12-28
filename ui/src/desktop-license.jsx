import React, { useEffect, useState, useCallback } from "react";
import { api, native, nativeAvailable } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import "./desktop-license.css";
import { Modal } from "./modal";
import { OnlineAccountSettings, useAccount } from "./account";
import { claimRenewalReminder, remainingDays, renewalThreshold, termExpiry } from "./service-state.mjs";

const labels = {
  trial: "免费试用中",
  eligible: "环境就绪后开始计时",
  trial_expired: "试用已结束",
  unavailable: "此账户或设备无法再次试用",
  active: "此设备已激活",
  expired: "授权已到期",
  trial_offline: "暂时无法确认试用资格，请检查网络后重试",
  inactive: "此设备尚未激活",
  invalid: "授权无法验证",
};

function trialLabel(minutes) {
  if (!Number.isInteger(minutes) || minutes <= 0) return tr("免注册试用 · 环境就绪后计时");
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  const duration = hours && rest ? tr("{0} 小时 {1} 分钟", hours, rest) :
    hours ? tr("{0} 小时", hours) : tr("{0} 分钟", rest);
  return tr("免费试用 {0} · 环境就绪后计时", duration);
}

export function useDesktopLicense(enabled = true) {
  const [license, setLicense] = useState(null);
  const [error, setError] = useState("");
  const [attempt, retry] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    setError("");
    api("/desktop-license", undefined, "GET", {}, { signal: controller.signal })
      .then(setLicense)
      .catch(error => {
        if (!controller.signal.aborted) setError(error.message);
      });
    return () => controller.abort();
  }, [enabled, attempt]);
  const reload = useCallback(() => retry(count=>count+1), []);
  return { license, error, retry:reload, setLicense };
}

export function DesktopLicenseForm({ license, onActivated, onPending }) {
  const { account } = useAccount();
  const [linking, setLinking] = useState(false);
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const days = remainingDays(license);
  const active = license.state === "active";
  // A signed-in account shows its own term; the device grant inside it is
  // shorter and renews in the background.
  const shown = termExpiry(license);
  const expiry = shown ? new Intl.DateTimeFormat(undefined, {
    dateStyle: "long", timeStyle: "short",
  }).format(new Date(shown * 1000)) : "";

  async function activate(event) {
    event.preventDefault();
    if (pending || !code.trim()) return;
    setPending(true);
    onPending?.(true);
    setError("");
    setSuccess("");
    try {
      const updated = await api("/desktop-license", { code: code.trim() });
      setCode("");
      setSuccess(tr("授权已更新。"));
      onActivated(updated);
      window.dispatchEvent(new Event("ccbox-activated"));
    } catch (error) {
      setError(error.message);
    } finally {
      setPending(false);
      onPending?.(false);
    }
  }

  if (linking) return <div className="desktop-license-form">
    <OnlineAccountSettings afterTrial={license.state === "trial_expired"} onLinked={async () => {
      onActivated(await api("/desktop-license"));
      setLinking(false);
    }} />
    <button type="button" className="quiet-button" onClick={() => setLinking(false)}>{tr("返回授权")}</button>
  </div>;
  return <form className="desktop-license-form" onSubmit={activate}>
    <div className="desktop-license-state">
      <strong>{license.state === "eligible" ? trialLabel(license.trial_minutes) : tr(labels[license.state])}</strong>
      {days !== null && <p>{tr("剩余 {0} 天", days)}</p>}
      {expiry && <p>{tr("有效期至 {0}", expiry)}</p>}
      <p>{license.account
        ? tr("激活码兑换到线上账户 {0}，{1}；该账户登录的其他电脑同样可用。", license.account, tr(active ? "按激活码时长延长现有授权" : "按激活码时长开通"))
        : tr(active ? "提前续期时，激活码的时长会加到当前到期时间之后。" : "输入激活码为此设备开通授权，时长以激活码为准。")}</p>
    </div>
    {account?.online_enabled && !license.account && <button type="button" className="quiet-button"
      disabled={pending} onClick={() => setLinking(true)}>{tr("登录或注册 CCBox 账户")}</button>}
    <label htmlFor="desktop-license-code">{tr("激活码（7 天或 30 天）")}</label>
    <input id="desktop-license-code" autoFocus={Boolean(onPending)} type="text" value={code} maxLength={64} spellCheck={false}
      autoComplete="off" autoCapitalize="characters" disabled={pending}
      onChange={event => setCode(event.target.value)} />
    {error && <p role="alert">{error}</p>}
    {success && <p role="status">{tr(success)}</p>}
    <button className="primary" type="submit" disabled={pending || !code.trim()}>
      {tr(pending ? "正在验证…" : active ? "使用激活码续期" : "激活此设备")}
    </button>
    <details className="cc-service-block"><summary>{tr("续费、换机与售后")}</summary>
      <p>{tr("通过原购买渠道查询订单或续费，再在此处兑换激活码。")}</p>
      <p>{tr("换机请使用原 CCBox 账户登录。在账户设置中管理设备，保留原环境的磁盘与配置。")}</p>
      {nativeAvailable() && <button type="button" onClick={()=>native("appReference",{kind:"support"}).catch(e=>setError(e.message))}>{tr("退款试算与申请")}</button>}
    </details>
    <details><summary>{tr("换机所需的设备编号")}</summary><code>{license.device}</code></details>
  </form>;
}

export function RedeemDialog({ onClose, onUpdated }) {
  const { license, error, retry, setLicense } = useDesktopLicense();
  const [pending, setPending] = useState(false);
  return <Modal title={tr("兑换激活码")} onClose={pending ? undefined : onClose}>
    <div className="modal-body cc-redeem">
      {error ? <><p role="alert">{error}</p><button onClick={retry}>{tr("重试")}</button></>
        : !license ? <p role="status">{tr("正在读取授权状态…")}</p>
        : license.state === "disabled" ? <p>{tr("当前构建无需激活。")}</p>
        : <DesktopLicenseForm license={license} onPending={setPending} onActivated={updated => {
          setLicense(updated);
          onUpdated?.();
        }} />}
    </div>
  </Modal>;
}

function useTrialSeconds(license) {
  const [seconds, setSeconds] = useState(null);
  useEffect(() => {
    if (license?.state !== "trial") return;
    const end = performance.now() + license.remaining * 1000;
    const tick = () => setSeconds(Math.max(0, Math.ceil((end - performance.now()) / 1000)));
    tick();
    const timer = setInterval(tick, 1000);
    return () => clearInterval(timer);
  }, [license]);
  return seconds;
}

function trialClock(seconds) {
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60].map(n => String(n).padStart(2, "0")).join(":");
}

export function LicenseSummary({ license, accountExpiry, now }) {
  const seconds = useTrialSeconds(license);
  if (!license) return <strong>{tr("正在读取授权状态…")}</strong>;
  if (license.state === "disabled") return <strong>{tr("当前构建无需激活。")}</strong>;
  const expiry = accountExpiry ?? termExpiry(license);
  if (expiry > now) {
    const days = Math.ceil((expiry - now) / 86400);
    return <>
      <strong>{tr("授权剩余 {0} 天", days)}</strong>
      <small>{tr("有效期至 {0}", new Date(expiry * 1000).toLocaleDateString())}</small>
    </>;
  }
  if (license.state === "trial" && seconds !== null)
    return <strong>{seconds ? tr("试用剩余 {0}", trialClock(seconds)) : tr("试用已结束")}</strong>;
  if (license.state === "eligible") return <strong>{trialLabel(license.trial_minutes)}</strong>;
  return <strong>{tr(expiry ? labels.expired : labels[license.state])}</strong>;
}

export function LicenseReminder({ onOpen }) {
  const {license,retry} = useDesktopLicense();
  const [notice, setNotice] = useState(null);
  useEffect(() => {
    const check = () => {
      if (document.hidden) return;
      const now = Date.now();
      const days = renewalThreshold(license, now);
      const expiry = termExpiry(license);
      if (claimRenewalReminder(license, now)) {
        setNotice({ expiry, days });
      } else {
        setNotice(current => current?.expiry === expiry && current?.days === days ? current : null);
      }
    };
    check();
    const timer = setInterval(check, 60000);
    return () => clearInterval(timer);
  }, [license]);
  useEffect(() => {
    const refresh = () => { if (!document.hidden) retry(); };
    const timer = setInterval(refresh, 3600000);
    window.addEventListener("ccbox-activated", retry);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      clearInterval(timer);
      window.removeEventListener("ccbox-activated", retry);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [retry]);
  if (!notice || notice.expiry !== termExpiry(license)) return null;
  return <div className="cc-term" role="status">
    <button type="button" onClick={() => { setNotice(null); onOpen(); }}>{tr("授权剩余 {0} 天 · 查看续费",notice.days)}</button>
    <button type="button" aria-label={tr("关闭")} onClick={() => setNotice(null)}>×</button>
  </div>;
}

export function TrialIndicator({first, onOpen}) {
  const {license, error, retry} = useDesktopLicense();
  const seconds = useTrialSeconds(license);
  useEffect(() => {
    window.addEventListener("ccbox-activated", retry);
    const refresh = () => { if (!document.hidden) retry(); };
    document.addEventListener("visibilitychange", refresh);
    const timer = setInterval(refresh, 60000);
    return () => {
      clearInterval(timer);
      window.removeEventListener("ccbox-activated", retry);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [retry]);
  if (license?.state === "trial_offline" || (first && error))
    return <button className="cc-trial-time urgent" onClick={retry}>{tr("试用资格暂时无法确认 · 重试")}</button>;
  if (!license) return null;
  if (license.state === "trial_expired" || license.state === "trial" && seconds === 0)
    return <button role="alert" className="cc-trial-time urgent" onClick={onOpen}>{tr("试用已结束 · 立即激活")}</button>;
  if (license.state === "trial" && seconds !== null) {
    const time = trialClock(seconds);
    return <button className={"cc-trial-time" + (seconds <= 1800 ? " urgent" : "")} onClick={onOpen}>
      {seconds <= 600 ? tr("请保存工作 · 剩余 {0}",time) : tr("试用剩余 {0} · 激活",time)}
    </button>;
  }
  if (first && (license.state === "eligible" || license.state === "inactive"))
    return <button className="cc-trial-time" onClick={onOpen}>{trialLabel(license.trial_minutes)}</button>;
  return null;
}
