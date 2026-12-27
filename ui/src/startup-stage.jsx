import React, { createContext, useContext, useEffect, useLayoutEffect, useState } from "react";
import { LoaderCircle } from "lucide-react";
import { native, nativeAvailable } from "./api";
import { DiagnosticSettings } from "./diagnostics.jsx";
import { translate as tr, useInterfaceLanguage } from "./interface-language.mjs";
import logo from "./logo.svg";

// The active gate owns the message only. Keep the existing boot screen and
// slow-connection timer mounted across Suspense, account and workspace reads.
const Registration = createContext(null);
export function StartupSurface({ children }) {
  const [stage, register] = useState(null);
  return <Registration.Provider value={register}>
    {stage && <StartupConnection {...stage} />}
    {children}
  </Registration.Provider>;
}

export function StartupStage({ message, fatal, retrying }) {
  const register = useContext(Registration);
  useLayoutEffect(() => {
    if (!register) return;
    const stage = {message, fatal, retrying};
    register(stage);
    // A stale cleanup must not hide a newer stage or an error.
    return () => register(current => current === stage ? null : current);
  }, [register, message, fatal, retrying]);
  return register ? null : <StartupConnection message={message} fatal={fatal} retrying={retrying} />;
}

function StartupConnection({ fatal, retrying, message = "正在连接工作区…" }) {
  useInterfaceLanguage();
  const [slow, setSlow] = useState(false);
  const [diagnostics, setDiagnostics] = useState(false);
  const [reconnecting, setReconnecting] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), 8000);
    return () => clearTimeout(timer);
  }, []);

  const reconnect = async () => {
    if (reconnecting) return;
    setReconnecting(true);
    try {
      if (nativeAvailable()) await native("reconnect");
      else location.reload();
    } catch {
      location.reload();
    } finally {
      setReconnecting(false);
    }
  };
  const problem = fatal || retrying || slow;
  return <div className="boot-screen">
    <img className="brand-mark" src={logo} alt="" />
    <h1>{problem ? tr("连接 CCBox 工作台") : "CCBox"}</h1>
    {problem ? <>
      <p role="status">{fatal || (retrying ? tr("暂时无法连接 CCBox，正在自动重试。") : tr("连接时间较长，请检查 CCBox 是否正在运行。"))}</p>
      <button className="primary" onClick={reconnect} disabled={reconnecting}>{tr("重新连接")}</button>
      <details className="cc-diagnostic-help" onToggle={event => setDiagnostics(event.currentTarget.open)}>
        <summary>{tr("日志与诊断")}</summary>
        {diagnostics && <DiagnosticSettings />}
      </details>
    </> : <p role="status"><LoaderCircle size={16} className="spin" />{tr(message)}</p>}
  </div>;
}
