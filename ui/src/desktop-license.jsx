import React, { useEffect, useState, useCallback } from "react";
import { api, native, nativeAvailable } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import "./desktop-license.css";
import {remainingDays} from "./service-state.mjs";

const labels = {
  active: "此设备已激活",
  expired: "授权已到期",
  inactive: "此设备尚未激活",
  invalid: "授权无法验证",
};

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

export function DesktopLicenseForm({ license, onActivated }) {
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const days = remainingDays(license);
  const active = license.state === "active";
  // A signed-in account shows its own term; the device grant inside it is
  // shorter and renews in the background.
  const shown = license.account && license.account_expires ? license.account_expires : license.expires;
  const expiry = shown ? new Intl.DateTimeFormat(undefined, {
    dateStyle: "long", timeStyle: "short",
  }).format(new Date(shown * 1000)) : "";

  async function activate(event) {
    event.preventDefault();
    if (pending || !code.trim()) return;
    setPending(true);
    setError("");
    setSuccess("");
    try {
      const updated = await api("/desktop-license", { code: code.trim() });
      setCode("");
      setSuccess("授权已更新。");
      onActivated(updated);
    } catch (error) {
      setError(error.message);
    } finally {
      setPending(false);
    }
  }

  return <form className="desktop-license-form" onSubmit={activate}>
    <div className="desktop-license-state">
      <strong>{tr(labels[license.state])}</strong>
      {days !== null && <p>{tr("剩余 {0} 天", days)}</p>}
      {expiry && <p>{tr("有效期至 {0}", expiry)}</p>}
      <p>{license.account
        ? tr("激活码兑换到线上账户 {0}，{1}；该账户登录的其他电脑同样可用。", license.account, tr(active ? "在当前到期时间后增加 30 天" : "开通 30 天"))
        : tr(active ? "提前续期会在当前到期时间后增加 30 天。" : "输入激活码，为此设备开通 30 天。")}</p>
    </div>
    <label htmlFor="desktop-license-code">{tr("激活码")}</label>
    <input id="desktop-license-code" type="text" value={code} maxLength={64} spellCheck={false}
      autoComplete="off" autoCapitalize="characters" disabled={pending}
      onChange={event => setCode(event.target.value)} />
    {error && <p role="alert">{error}</p>}
    {success && <p role="status">{tr(success)}</p>}
    <button className="primary" type="submit" disabled={pending || !code.trim()}>
      {tr(pending ? "正在验证…" : active ? "续期 30 天" : "激活此设备")}
    </button>
    <details className="cc-service-block"><summary>{tr("续费、换机与售后")}</summary>
      <p>{tr("通过原购买渠道查询订单或续费，再在此处兑换激活码。")}</p>
      <p>{tr("换机请使用原 CCBox 账户登录。在账户设置中管理设备，保留原环境的磁盘与配置。")}</p>
      {nativeAvailable() && <button type="button" onClick={()=>native("appReference",{kind:"support"}).catch(e=>setError(e.message))}>{tr("退款试算与申请")}</button>}
    </details>
    <details><summary>{tr("换机所需的设备编号")}</summary><code>{license.device}</code></details>
  </form>;
}

export function DesktopLicenseSettings() {
  const { license, error, retry, setLicense } = useDesktopLicense();
  return <section aria-label={tr("授权")}>
    <h3>{tr("授权")}</h3>
    {error ? <><p role="alert">{error}</p><button onClick={retry}>{tr("重试")}</button></>
      : !license ? <p role="status">{tr("正在读取授权状态…")}</p>
      : license.state === "disabled" ? <p>{tr("当前构建无需激活。")}</p>
      : <DesktopLicenseForm license={license} onActivated={setLicense} />}
  </section>;
}

export function LicenseReminder({ onOpen }) {
  const {license,retry} = useDesktopLicense();
  const [closed,setClosed] = useState("");
  const days = remainingDays(license);
  const threshold = days === null || days > 7 ? 0 : days <= 1 ? 1 : days <= 3 ? 3 : 7;
  const key = "ccbox:term:" + (license?.account_expires || license?.expires) + ":" + threshold;
  useEffect(() => {
    const refresh = () => { if (!document.hidden) retry(); };
    const timer = setInterval(refresh, 3600000);
    return ()=>clearInterval(timer);
  }, [retry]);
  if (!threshold || closed === key) return null;
  try { if (localStorage.getItem(key)) return null; } catch { /* memory only */ }
  return <div className="cc-term" role="status">
    <button type="button" onClick={onOpen}>{tr("授权剩余 {0} 天 · 查看续费",days)}</button>
    <button type="button" aria-label={tr("关闭")} onClick={()=>{
      setClosed(key);try {localStorage.setItem(key,"1");}catch { /* memory only */ }
    }}>×</button>
  </div>;
}
