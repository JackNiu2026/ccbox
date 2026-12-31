import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { api } from "./api";
import { actionConfirmation, actionDone, actionProgress, virtualizationActions } from "./virtualization-state.mjs";
import "./virtualization-notice.css";

// Reuse the same host check for the picker and blocked installation attempts.
export function VirtualizationNotice({ onReady, blocked = "" }) {
  const [report, setReport] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [pendingConfirm, setPendingConfirm] = useState("");
  const [message, setMessage] = useState("");
  const [attempt, setAttempt] = useState(0);
  const notice = useRef(null);

  // A long proxy form can push the newly inserted recovery actions off screen.
  useLayoutEffect(() => {
    if (blocked) notice.current?.scrollIntoView({ block: "nearest" });
  }, [blocked, report, error, pendingConfirm]);

  useEffect(() => {
    if (attempt < 0) return;
    let active = true;
    setReport(null);
    setError("");
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(new Error("系统检测超时，请重新检测或导出诊断包。")), 30000);
    api("/environment/virtualization", undefined, "GET", {}, { signal: controller.signal }).then((next) => {
      if (!active) return;
      setReport(next);
      onReady(Boolean(next.ready));
    }).catch((failure) => {
      if (!active) return;
      // Remote or older backends have no check; the install path still has one.
      if (!blocked && (failure.status === 403 || failure.status === 404)) {
        setReport({ unavailable: true });
        onReady(true);
      }
      else setError(failure.message);
    }).finally(() => clearTimeout(timeout));
    return () => { active = false; clearTimeout(timeout); controller.abort(); };
  }, [attempt, onReady, blocked]);

  async function run(action) {
    setPendingConfirm("");
    setBusy(action);
    setError("");
    setMessage("");
    try {
      const result = await api("/environment/virtualization", { action });
      if (action === "enable") {
        setReport(result);
        onReady(Boolean(result.ready));
        setMessage(result.ready ? "虚拟化已就绪，可以继续安装。" : "");
      } else {
        setMessage(actionDone[action]);
      }
    } catch (failure) {
      setError(failure.message);
    } finally {
      setBusy("");
    }
  }

  function recheck() {
    setMessage("");
    setPendingConfirm("");
    setAttempt((value) => value + 1);
  }

  if (report?.unavailable) return null;
  if (error && !report) {
    return <div ref={notice} className="guest-install-fields virtualization-notice" role="alert">
      {blocked && <strong>{blocked}</strong>}
      <small>无法检查这台电脑的虚拟化：{error}</small>
      <div><button type="button" onClick={recheck}>重新检测</button></div>
    </div>;
  }
  if (!report) return <div className="guest-install-fields" ref={notice} role="status">
    <small>正在检查这台电脑的虚拟化…</small>
    <button type="button" onClick={() => { setError("检测已取消，可重新检测。"); setAttempt(-1); }}>取消检测</button>
  </div>;
  if (report.ready) return <>
    <small className="guest-install-fields virtualization-ready" role="status">✓ 这台电脑的虚拟化已就绪</small>
    {report.warnings?.map(warning => <small key={warning} className="guest-install-fields virtualization-warning" role="status">{warning}</small>)}
  </>;

  const firmware = report.firmware;
  const actions = virtualizationActions(report);
  return <div ref={notice} className="guest-install-fields virtualization-notice" role="alert" aria-live="polite">
    <strong>{report.summary}</strong>
    {report.steps?.length > 0 && <ol>{report.steps.map((step) => <li key={step}>{step}</li>)}</ol>}
    {firmware && <div className="virtualization-firmware">
      <small><b>{firmware.vendor ? `${firmware.vendor}电脑进入 BIOS：` : "进入 BIOS："}</b>{firmware.keys}</small>
      <small><b>要开启的选项：</b>{firmware.option}</small>
      {firmware.location && <small><b>常见位置：</b>{firmware.location}</small>}
      {firmware.windows?.map((path) => <small key={path}><b>不确定按键时：</b>{path}</small>)}
    </div>}
    {report.detail && <small className="virtualization-detail">{report.detail}</small>}
    {pendingConfirm ? <div className="virtualization-confirm">
      <small>{actionConfirmation[pendingConfirm]}</small>
      <div>
        <button type="button" className="primary" onClick={() => run(pendingConfirm)}>确定重启</button>
        <button type="button" onClick={() => setPendingConfirm("")}>取消</button>
      </div>
    </div> : <div>
      {actions.map(({ action, label, primary }) => <button key={action} type="button" className={primary ? "primary" : undefined}
        disabled={Boolean(busy)} onClick={() => actionConfirmation[action] ? setPendingConfirm(action) : run(action)}>
        {busy === action ? actionProgress[action] : label}
      </button>)}
      <button type="button" disabled={Boolean(busy)} onClick={recheck}>重新检测</button>
    </div>}
    {message && <small role="status" className="virtualization-message">{message}</small>}
    {error && <small role="alert" className="virtualization-error">{error}</small>}
  </div>;
}
