import { translate as tr } from "./message-catalog.mjs";
import { StartupStage } from "./startup-stage.jsx";
import { VirtualizationNotice } from "./virtualization-notice";
import { hostJobFailure, virtualizationBlock } from "./virtualization-state.mjs";
import React, { useCallback, useEffect, useRef, useState } from "react";
import { ChevronLeft, LoaderCircle, ShieldCheck } from "lucide-react";
import { api, native } from "./api";
import { isRemoteClient } from "./client-context.mjs";
import { MacOSAccountGate, useAccount } from "./account";
import { GuestSystemPicker, HostCloneSummary, validGuestChoice } from "./guest-system-picker";
import { InitializationStorage } from "./initialization-storage";
import { storageDefault } from "./control-center.mjs";
import { InitializationDNS } from "./initialization-dns";
import { GuestProfileOptions, guestOptionsForSystem } from "./guest-profile";
import { ProxySettings } from "./proxy-settings";
import { SetupProgress } from "./setup-progress";
import { DiagnosticSettings } from "./diagnostics.jsx";
import { DesktopLicenseForm, useDesktopLicense } from "./desktop-license";
import { MacOSFirstSetup } from "./macos-first-setup";
import { InitializationProjectApproval } from "./macos-project-approval";
import { InitializationChecks, InitializationDetails } from "./initialization-checks";
import { MacOSLogin } from "./macos-login";
import { Modal } from "./modal";
import { SafetyMessage } from "./safety-message";
import { bindDetectedMacOSExit } from "./safety";
import { isHostNetworkDetectionFailure, needsProxySetup } from "./onboarding-state.mjs";
import { networkState } from "./safety-state.mjs";
import { useSSHNavigation } from "./remote-hosts";
import "./initialization.css";

import { InterfaceLanguageControl } from "./interface-language-control";

import { InstallSteps } from "./first-install-card";

export function InitializationGate({ children, renderFirstHome }) {
  const { account } = useAccount();
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [attempt, retry] = useState(0);
  const reloadSetup = useCallback(() => { setState(null); retry(value => value + 1); }, []);
  const remote = isRemoteClient();
  const needsSetup = Boolean(state?.required || account?.initial_mac_setup);
  const [paymentRequired, setPaymentRequired] = useState(false);
  const activation = useDesktopLicense(!remote && needsSetup && paymentRequired);
  useEffect(() => {
    if (remote) return;
    let live = true;
    setError("");
    (async () => {
      const next = await api("/environment/initialization");
      if (!next.storage_missing && next.required && !next.tracked && !next.started && !account?.initial_mac_setup) await api("/environment/initialization", { action: "begin" });
      if (live) setState(next);
    })().catch(error => { if (live) setError(error.message); });
    return () => { live = false; };
  }, [remote, attempt, account?.initial_mac_setup]);
  if (remote) return children();
  if (paymentRequired && needsSetup && (activation.error || !activation.license || !["active", "disabled"].includes(activation.license.state))) {
    return renderFirstHome({panel: <section className="cc-install-card">
      <h1>{tr("激活 CCBox")}</h1>
      {activation.error ? <><p role="alert">{activation.error}</p><button className="primary" onClick={activation.retry}>{tr("重试")}</button></>
        : activation.license ? <DesktopLicenseForm license={activation.license} onActivated={activation.setLicense} />
        : <p role="status">{tr("正在读取授权状态…")}</p>}
      <button type="button" onClick={() => setPaymentRequired(false)}>{tr(state?.lite ? "返回安装" : "返回工作台")}</button>
    </section> });
  }
  if (account?.initial_mac_setup) return renderFirstHome({ panel: <MacOSAccountGate inline><MacOSFirstSetup /></MacOSAccountGate> });
  if (error) return renderFirstHome({ panel: <section className="initialization-content"><h1>{tr("继续准备 CCBox")}</h1><p role="alert"><SafetyMessage message={error} /></p><button className="primary" onClick={() => retry(value => value + 1)}>{tr("重新连接")}</button><DiagnosticSettings /></section> });
  if (!state) return <StartupStage message="正在读取环境状态" />;
  if (state.storage_missing) return renderFirstHome({ panel: <MissingStorageSetup initial={state.storage_location} onReady={reloadSetup} /> });
  function requireLicense(selected) {
    if (selected !== undefined) setState(previous => ({ ...previous, cli_chosen: true, defer_cli: !selected }));
    setPaymentRequired(true);
    activation.retry();
  }
  return state.required ? <Initialization initial={state} renderFirstHome={renderFirstHome} onLicenseRequired={requireLicense}
    onComplete={() => setState({ required: false })} /> : children(state);
}

// The host separately checks physical paths, aliases and overlapping folders.
function recoveryPathKey(path) {
  return /^[a-z]:[\\/]/i.test(path) ? path.replaceAll("\\", "/").replace(/\/+$/, "").toLowerCase() : path;
}

function MissingStorageSetup({ initial, onReady }) {
  const [storage, setStorage] = useState(() => initial?.missing && initial.directory
    ? { location: initial, directory: storageDefault(initial) } : null);
  const [attempt, retry] = useState(0);
  const [busy, setBusy] = useState(storage ? "" : "正在检查原目录…");
  const [message, setMessage] = useState("");
  const [confirming, setConfirming] = useState(false);
  const alive = useRef(true);
  const original = storage?.location.directory;
  const destination = storage?.directory.trim();
  const canReplace = !busy && storage?.location.missing && original && destination &&
    recoveryPathKey(destination) !== recoveryPathKey(original);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; };
  }, []);
  // Older controllers only return storage_missing. Use one read path for
  // that fallback, manual checks and the receipt after a successful change.
  useEffect(() => {
    if (!attempt && initial?.missing && initial.directory) return;
    let live = true;
    api("/environment/storage", undefined, "GET", {}, { signal: AbortSignal.timeout(15000) }).then(location => {
      if (!live) return;
      if (!location.directory) {
        setMessage(location.recovery?.error || "暂时无法确认存储位置，请稍后重试。");
      } else if (location.missing) {
        setStorage(previous => previous?.location.directory === location.directory
          ? { ...previous, location } : { location, directory: storageDefault(location) });
        if (attempt) setMessage("仍未找到原目录。请恢复原路径后重试，或选择新的空文件夹。");
      } else onReady();
    }).catch(error => { if (live) setMessage(error.message); })
      .finally(() => { if (live) setBusy(""); });
    return () => { live = false; };
  }, [attempt, initial, onReady]);
  function recheck() {
    setMessage("");
    setBusy("正在检查原目录…");
    retry(value => value + 1);
  }
  async function replace() {
    if (!canReplace) return;
    setConfirming(false);
    setMessage("");
    setBusy("正在保存存储位置…");
    try {
      const job = await api("/environment/storage", { directory: destination, previous: original, missing: true, migrate: false });
      if (!job.id) throw new Error("未能确认存储任务，请重新检查。");
      while (alive.current) {
        const { job: current } = await api("/status", undefined, "GET", {}, { signal: AbortSignal.timeout(15000) });
        if (current?.id !== job.id || current.kind !== "storage") throw new Error("任务状态已变化，请重新检查。");
        if (current.error || current.canceled) throw new Error(current.error || "操作已取消。");
        if (!current.running) break;
        await new Promise(resolve => setTimeout(resolve, 300));
      }
      if (alive.current) recheck();
    } catch (error) {
      if (alive.current) { setMessage(error.message); setBusy(""); }
    }
  }
  return <section className="cc-install-card">
    <InstallSteps current={0} />
    <div className="initialization-title"><h1>{tr("选择环境存储位置")}</h1>
      <p>{tr("未找到上次使用的环境。如果需要保留原客机，请恢复原目录后重新检查。")}</p></div>
    {original && <p className="initialization-notice">{tr("原存储位置")} <code>{original}</code></p>}
    {storage && <InitializationStorage value={storage} onChange={setStorage} disabled={Boolean(busy) || confirming} />}
    <p>{tr("选择新目录后将重新安装客机。原路径记录会保留，旧客机内的文件和登录状态不会自动迁移。")}</p>
    {busy && <p role="status">{tr(busy)}</p>}
    {message && <p role="alert"><SafetyMessage message={tr(message)} /></p>}
    <footer className="initialization-actions">
      <button type="button" disabled={Boolean(busy)} onClick={recheck}>{tr("重新检查原目录")}</button>
      <button type="button" className="primary" disabled={!canReplace} onClick={() => setConfirming(true)}>{tr("使用新目录")}</button>
    </footer>
    {confirming && <Modal title={tr("确认使用新的空目录？")} onClose={() => setConfirming(false)} footer={<>
      <button data-safe-action onClick={() => setConfirming(false)}>{tr("取消")}</button>
      <button className="primary" onClick={replace}>{tr("确认使用")}</button></>}>
      <div className="modal-body"><p>{tr("新环境将保存在这里，原客机数据不会迁移。")}</p><code>{destination}</code></div>
    </Modal>}
  </section>;
}

function isRejectedProxyExit(message) {
  return typeof message === "string" && /检测出口(?:命中中国大陆 IP 网段|位于中国大陆)/.test(message);
}

function Initialization({ initial, onComplete, onLicenseRequired, renderFirstHome }) {
  const { account, refresh } = useAccount();
  const navigation = useSSHNavigation();
  const lite = Boolean(initial.lite);
  const [step, setStep] = useState(initial.started || account?.guest_system ? "install" : lite ? "system" : "home");
  const [status, setStatus] = useState(null);
  const [proxy, setProxy] = useState(null);
  const [choice, setChoice] = useState(initial.started ? undefined : {guest_system:"debian-13"});
  const [installCLI, setInstallCLI] = useState(Boolean(initial.cli_chosen && !initial.defer_cli));
  const automatic = useRef(!lite && !initial.started && !account?.guest_system);
  const completed = useRef(false);
  const [guestProfile, setGuestProfile] = useState(null);
  const [storage, setStorage] = useState(null);
  const [pending, setPending] = useState(null);
  const optionalCLI = initial.full && (!initial.started || initial.cli_chosen) && !initial.prepared && !pending && !account?.guest_system && choice?.guest_system === "debian-13" && !choice.clone;
  const [macRecovery, setMacRecovery] = useState(null);
  const [recoveryError, setRecoveryError] = useState("");
  const [submitting, setSubmitting] = useState("");
  const [error, setError] = useState("");
  const [connectionError, setConnectionError] = useState("");
  const [details, setDetails] = useState(false);
  const [help, setHelp] = useState(false);
  const [dialog, setDialog] = useState(null);
  const [approvalWorkspace, setApprovalWorkspace] = useState("");
  const [requestBlock, setHostBlock] = useState("");
  const [verifiedFailure, setVerifiedFailure] = useState(null);
  const [hostCheck, setHostCheck] = useState(0);
  const [proxyDirty, setProxyDirty] = useState(false);
  const alive = useRef(true);
  const pollNow = useRef(null);
  const mediaID = useRef("");
  const [handoffConfirmed, setHandoffConfirmed] = useState(false);
  const activation = useRef(false);
  const actionPending = useRef(false);
  const restored = useRef(false);
  const firstHome = step === "home";
  const liteSetup = lite && !initial.prepared && !initial.started && !account?.guest_system && !pending;
  const needsRoute = step === "proxy" || step === "install";
  const job = status?.job || {};
  const media = step === "media";
  const mediaJob = media && job.kind === "setup" && Boolean(job.id) && job.id === mediaID.current;
  const mediaReady = mediaJob && Boolean(status?.home_installation) && !job.running && !job.error && !job.canceled;
  useEffect(() => {
    if ((mediaReady || handoffConfirmed) && !completed.current) {
      completed.current = true;
      onComplete();
    }
  }, [mediaReady, handoffConfirmed, onComplete]);
  const busy = Boolean(submitting || job.running);
  const failureType = status?.local_vm_storage && !status?.vm_running ? hostJobFailure(job) : "";
  const failedHost = failureType === "virtualization" && ["install", "media", "proxy"].includes(step);
  const failureKey = failedHost ? JSON.stringify([job.id, job.error]) : null;
  const hostBlock = requestBlock || (failedHost && verifiedFailure !== failureKey ? job.error : "");
  const onHostReady = useCallback(ready => {
    if (ready) {
      setVerifiedFailure(failureKey);
      setHostBlock("");
    }
  }, [failureKey]);
  const network = networkState(status);
  const exitCandidate = status?.guest_system === "macos" && status.safety?.macos_exit_candidate?.ip;
  const needsExitRestart = status?.guest_system === "macos" && status.safety?.error === "已保存固定出口。请重启 macOS 客机，登录后重新检测。";
  const ready = Boolean(status?.ready && status.vm_running && !busy && !job.error && !needsExitRestart && network.mode === "open");
  const confirm = options => new Promise(resolve => setDialog({ ...options, resolve }));
  const settleDialog = value => { dialog?.resolve(value); setDialog(null); };

  useEffect(() => {
    alive.current = true;
    if (firstHome) return () => { alive.current = false; };
    let polling = false, cancelled = false;
    // The workbench owns periodic status reads. Manual retries can request a fresh snapshot.
    async function poll(snapshot) {
      if (polling || cancelled) return;
      polling = true;
      try {
        const expected = mediaID.current;
        const next = snapshot || await api("/status", undefined, "GET", {}, { signal: AbortSignal.timeout(15000) });
        if (cancelled || expected !== mediaID.current) return;
        if (next.job?.kind === "setup") {
          if (expected && expected !== next.job.id) return;
          if (next.job.running) mediaID.current = next.job.id;
        }
        setStatus(next);
        setConnectionError("");
        const signal = AbortSignal.timeout(15000);
        // A fast setup or lost POST response can leave us without a job ID.
        // Only the initialization endpoint checks the current disk and media.
        if (lite && step === "system" && !mediaID.current && !actionPending.current &&
            next.home_installation === "pending" && !next.job?.running && !next.job?.error && !next.job?.canceled) {
          const current = await api("/environment/initialization", undefined, "GET", {}, { signal });
          if (cancelled || mediaID.current || actionPending.current) return;
          if (current.required === false && !current.storage_missing) {
            setHandoffConfirmed(true);
            return;
          }
        }
        const results = await Promise.allSettled([
          needsRoute ? api("/proxy", undefined, "GET", {}, { signal }) : Promise.resolve(null),
          account?.guest_system ? Promise.resolve(null) : api("/environment/guest-systems", undefined, "GET", {}, { signal }),
        ]);
        if (cancelled) return;
        if (results[0].status === "fulfilled") setProxy(results[0].value);
        else setConnectionError(results[0].reason.message);
        if (results[1].status === "fulfilled") {
          const install = results[1].value;
          if (install?.pending?.system === "macos" && !install?.activate) {
            try { setMacRecovery(await api("/macos/install-recovery", undefined, "GET", {}, { signal })); setRecoveryError(""); }
            catch (error) { if (alive.current) { setMacRecovery(null); setRecoveryError(error.message); } }
          } else { setMacRecovery(null); setRecoveryError(""); }
          setPending(install?.pending || null);
          if (!restored.current) {
            restored.current = true;
            if (initial.started && !initial.prepared && !account?.guest_system && !install?.pending && !next.job?.running && !next.job?.setup_progress && !next.ready) {
              if (initial.full && initial.cli_chosen) {
                setChoice({guest_system:"debian-13"});
                automatic.current = true;
                setStep("home");
              } else setStep("system");
            }
          }
          if (install?.activate && !activation.current) {
            activation.current = true;
            setStep("install");
            try {
              await api("/environment/guest-systems/activate", {});
              await native("reconnect");
            } catch (error) {
              activation.current = false;
              if (alive.current) setError(error.message);
            }
          }
        } else setConnectionError(results[1].reason.message);
        if (next.job?.running && next.job.kind === "setup") setStep("media");
        if (next.job?.running && ["start", "guest-install", "safety"].includes(next.job.kind)) setStep("install");
      } catch (error) { if (!cancelled) setConnectionError(error.message); }
      finally {
        polling = false;
      }
    }
    pollNow.current = poll;
    return () => { cancelled = true; alive.current = false; pollNow.current = null; };
  }, [account?.guest_system, firstHome, needsRoute, step, lite]);

  async function run(operation, message = "正在处理…") {
    if (actionPending.current) return;
    actionPending.current = true;
    setSubmitting(message); setError("");
    try { await operation(); }
    catch (error) {
      if (!alive.current) return;
      const blocked = virtualizationBlock(error);
      if (blocked) {
        if (step === "system") {
          // Host state may have changed since the picker checked it.
          setChoice(current => current && { ...current, host_ready: false });
          setHostCheck(value => value + 1);
        } else setHostBlock(blocked);
        return;
      }
      if (error.status === 402) onLicenseRequired(optionalCLI ? installCLI : undefined);
      setError(error.message);
    }
    finally { actionPending.current = false; if (alive.current) { setSubmitting(""); pollNow.current?.(); } }
  }
  function startOptions() {
    if (account?.guest_system) return {};
    if (pending) return { guest_system: pending.system };
    const preferences = guestProfile ? { guest_profile: guestOptionsForSystem(guestProfile, choice?.guest_system) } : {};
    if (!choice) return job.setup_progress?.system ? { guest_system: job.setup_progress.system } : preferences;
    return { guest_system: choice.guest_system, media: choice.media, sha256: choice.sha256, clone_key: choice.clone_key, editor_terms: choice.editor_terms, ...preferences };
  }
  async function install(applied) {
    if (needsProxySetup(null, status, applied?.selected ? applied : proxy)) { setError("请先选择并应用代理节点。"); setStep("proxy"); return; }
    await run(async () => {
      await api("/environment/initialization", { action: "install", defer_cli: optionalCLI ? !installCLI : undefined });
      const accepted = await api("/start", startOptions());
      setVerifiedFailure(null);
      if (!alive.current) return;
      setStep("install");
      setStatus(current => ({ ...current, job: { ...accepted, running: true, kind: accepted.kind || "start", message: accepted.message || "正在准备客机环境…" } }));
    }, "正在提交安装请求…");
  }
  async function stop() {
    if (!await confirm({ title: "停止当前安装？", body: "安装进度、已下载文件和虚拟磁盘会保留。你可以在此界面继续安装。", confirm: "停止安装" })) return;
    await run(async () => { const accepted = await api("/stop", {}); setStatus(current => ({ ...current, job: { ...accepted, running: true } })); });
  }
  async function enter() {
    await run(async () => { await api("/environment/initialization", { action: "complete" }); await refresh(); if (alive.current) onComplete(); }, "正在确认环境已就绪…");
  }
  async function waitForJob(accepted, kind) {
    if (!accepted.id) throw new Error("操作未返回任务编号，请核对状态后重试。");
    while (alive.current) {
      const next = await api("/status");
      if (!alive.current) break;
      setStatus(next);
      const current = next.job;
      if (current?.id !== accepted.id || current.kind !== kind) throw new Error("操作状态已变化，请核对状态后重试。");
      if (current.error || current.canceled) throw new Error(current.error || "操作已取消，请核对状态后重试。");
      if (!current.running) return next;
      await new Promise(resolve => setTimeout(resolve, 300));
    }
    throw new Error("初始化页面已关闭，操作未继续。");
  }
  async function saveInitializationDNS(dns) {
    if (actionPending.current) return false;
    if (status?.vm_running && !await confirm({ title: "保存设置并重启环境？", body: "请先保存正在编辑的内容。项目文件和浏览器资料会保留。", confirm: "保存设置" })) return false;
    let saved = false;
    await run(async () => {
      await waitForJob(await api("/settings", dns), "settings");
      saved = true;
    }, "正在保存加密 DNS…");
    return saved;
  }
  async function bindExit() {
    await run(async () => {
      const accepted = await bindDetectedMacOSExit(exitCandidate, confirm);
      if (!accepted) return;
      await waitForJob(accepted, "settings");
    });
  }
  async function restart() {
    await run(async () => {
      const running = status.vm_running;
      if (!await confirm({ title: running ? "重启虚拟 Mac 并检查？" : "启动客机并重新检测？", body: "请先保存文件。当前终端会话会结束，浏览器登录和项目文件会保留。重新检测通过前，外网保持关闭。", confirm: running ? "重启并检查" : "启动并检测" })) return;
      const current = await api("/status");
      if (!alive.current) return;
      if (current.job?.running) throw new Error("其他操作仍在进行，请等待完成后重试。");
      if (current.vm_running) {
        const stopped = await waitForJob(await api("/stop", {}), "stop");
        if (stopped.vm_running) throw new Error("客机尚未停止，请核对状态后重试。");
      }
      if (!alive.current) return;
      const accepted = await api("/start", {});
      if (!accepted.id) throw new Error("启动请求未返回任务编号，请核对状态后重试。");
      setStatus(current => ({ ...current, job: { ...accepted, running: true, kind: "start", message: accepted.message || "正在启动并检查客机…" } }));
    });
  }
  async function checkNetwork() {
    await run(async () => {
      const accepted = await api("/safety/check", {});
      setStatus(current => ({ ...current, job: { ...accepted, running: true, kind: "safety", message: "正在检查代理出口和环境隔离…" } }));
    });
  }
  async function back() {
    if (step === "proxy" && proxyDirty && !await confirm({ title: "放弃尚未应用的代理修改？", body: typeof proxyDirty === "string" ? proxyDirty : "已应用的线路会保留，未保存的编辑将丢失。", discard: true, confirm: "放弃并离开" })) return;
    setProxyDirty(false);
    const previous = step === "install" ? "proxy" : pending || account?.guest_system ? "install" : lite ? "system" : "home";
    if (previous === "home" || previous === "system") setHostBlock("");
    setStep(previous);
  }
  async function prepareMedia() {
    const accepted = await api("/environment/initialization", { action: "prepare-media", ...startOptions() });
    if (!accepted.id) throw new Error(tr("未能确认镜像准备任务，请重试。"));
    mediaID.current = accepted.id;
    setStatus(current => ({ ...current, home_installation: "", job: accepted }));
    setVerifiedFailure(null);
    setStep("media");
  }
  async function nextFromSystem() {
    await run(async () => {
      const directory = storage.directory.trim();
      if (directory !== storage.location.directory) {
        await waitForJob(await api("/environment/storage", { directory, previous: storage.location.directory, migrate: false }), "storage");
        const location = await api("/environment/storage");
        if (!location.directory) throw new Error("无法确认已保存的存储目录，请重新读取后重试。");
        if (!alive.current) return;
        setStorage({ location, directory: location.directory });
      }
      if (liteSetup) await prepareMedia();
      else setStep(lite ? "proxy" : "home");
    }, "正在保存存储目录…");
  }
  const failed = Boolean(job.error || error || hostBlock);
  const hostNetworkFailed = isHostNetworkDetectionFailure(job.error) || isHostNetworkDetectionFailure(error);
  const rejectedExit = !busy && !needsExitRestart && network.mode !== "open" &&
    [job.error, error, status?.safety?.error, status?.network_error].some(isRejectedProxyExit);
  const networkPending = Boolean(status?.ready && status.vm_running && network.mode !== "open");
  const progress = !rejectedExit && !status?.ready && job.setup_progress ? { ...job, setup_progress: job.setup_progress } : null;
  const title = step === "system" ? "快速设置 CCBox" : step === "proxy" ? "选择你的线路" : ready ? "CCBox 已准备就绪" : !busy && networkPending ? "环境已启动，等待联网检查" : failed || rejectedExit ? "继续完成环境安装" : busy ? "正在准备你的环境" : "安装并检查客机环境";
  useEffect(() => {
    if (step !== "install" || !automatic.current || completed.current || !ready || connectionError || error) return;
    completed.current = true;
    void enter();
  }, [step, ready, connectionError, error]);

  if (step === "install" && automatic.current && busy && !failed && !pending && !account?.guest_system) {
    return <>
      {renderFirstHome({ monitor: pollNow, installing:true, disconnected: Boolean(connectionError), job, details: () => setDetails(true),
        stop: !submitting && job.running && job.kind !== "stop" && !connectionError ? stop : null })}
      {details && <Modal title={tr("初始化操作详情")} onClose={() => setDetails(false)}><InitializationDetails status={status} /></Modal>}
      {dialog && <Modal title={tr(dialog.title)} onClose={() => settleDialog(false)} footer={<>
        <button onClick={() => settleDialog(false)}>{tr("返回继续编辑")}</button>
        <button className="primary" onClick={() => settleDialog(true)}>{tr(dialog.confirm)}</button>
      </>}><div className="modal-body"><p>{tr(dialog.body)}</p></div></Modal>}
    </>;
  }
  // Keep advanced setup and native guest recovery available without
  // requiring a first-time user to walk through them.

  if (firstHome) return renderFirstHome({
    fresh: !initial.prepared,
    content: optionalCLI && <label className="cc-first-tools">
      <input type="checkbox" checked={installCLI} onChange={event => setInstallCLI(event.target.checked)} />
      {tr("联网检查通过后安装 Claude Code（可选）")}
    </label>,
    edit: () => { automatic.current = false; setStorage(null); setStep("system"); },
    start: async (applied, fromWorkbench) => {
      setError("");
      if ((automatic.current || fromWorkbench) && !needsProxySetup(null, status, applied)) {
        automatic.current = true;
        setStep("install");
        return install(applied);
      }
      setStep("proxy");
    },
  });
  // Debian and Windows guests do not share the macOS guest credentials.
  if (account?.macos_account_host && !account.macos_credentials_ready &&
      (account.guest_system === "macos" || pending?.system === "macos" ||
        (step === "proxy" && choice?.guest_system === "macos"))) {
    return renderFirstHome({ panel: <MacOSAccountGate inline onBack={pending || account.guest_system ? undefined : back} /> });
  }
  const retryMedia = () => run(prepareMedia, "正在继续安装…");
  let heading = title;
  let description;
  if (media) {
    heading = busy || mediaReady ? "正在准备你的环境" : "继续完成环境安装";
    description = mediaReady ? "系统镜像已校验" : busy ? "正在校验内置系统镜像。完成后将自动进入网络配置。"
      : job.error ? "镜像准备失败，请按下方提示处理后继续安装。" : "镜像准备已暂停，点击继续安装可重试。";
  } else if (liteSetup) {
    heading = "欢迎使用 CCBox";
    description = "首次安装使用内置的 Debian 13。确认存储位置后，导入 Clash、FlClash 等订阅并选择节点。";
  } else if (step === "system") {
    description = lite ? "确认系统和存储位置，配置线路后将下载并安装所需组件。"
      : "确认存储位置后，在工作台配置网络并继续安装。";
  } else if (step === "proxy") {
    description = "首次启动需要一条线路。导入自己的订阅或节点，选好并应用后再启动环境。";
  } else {
    description = ready ? "系统、开发组件和网络检查均已完成，可以开始使用。"
      : "下载、安装、必要授权和检查都在这里完成。中断后可以继续原任务。";
  }
  const stage = step === "system" || media ? 0 : step === "proxy" ? 1 : networkPending || ready ? 3 : 2;
  const panel = <div className="cc-install-setup">
    <div className="cc-install-banner">
      <h1 aria-live="polite">{tr(heading)}</h1>
      <InterfaceLanguageControl />
    </div>
    <section className="cc-install-card">
      <InstallSteps current={stage} />
      <div className="initialization-title"><p>{tr(description)}</p></div>
      {connectionError && <div className="initialization-notice" role="alert"><SafetyMessage message={connectionError} /><button onClick={() => pollNow.current?.()}>{tr("重新连接")}</button></div>}
      {!status ? <p role="status"><LoaderCircle size={18} className="spin" />{tr("正在读取安装状态…")}</p> : <>
        <div className="initialization-stage" key={step}>
          {step === "system" && <>
            <GuestSystemPicker system={choice} onChange={setChoice} initializing bundled={liteSetup || initial.full} preserveOnUnmount deferMatch hostCheck={hostCheck} />
            <InitializationStorage value={storage} onChange={setStorage} disabled={busy} bundled={liteSetup || initial.full} debian={choice?.guest_system === "debian-13" && !choice.clone} />
            <GuestProfileOptions value={guestProfile} onChange={setGuestProfile} disabled={busy} system={choice?.guest_system} />
          </>}
          {!hostBlock && (step === "install" || media) && failureType && <p className="initialization-notice" role="alert">{
            failedHost ? "虚拟化检查已通过，但虚拟机启动失败。请查看操作详情中的错误代码，检查可用内存和磁盘空间。仍失败时请导出诊断包。" :
            failureType === "memory" ? "虚拟机内存分配失败。关闭占用内存较大的程序，检查系统可提交内存后继续安装。" :
            "磁盘空间不足。请检查系统盘和环境所在磁盘的可用空间，保留原有环境和磁盘文件。"
          }</p>}
          {media && !hostBlock && (mediaReady ? <p role="status">{tr("系统镜像已校验")}</p> :
            mediaJob && job.setup_progress && !job.canceled ? <SetupProgress job={job} onDetails={() => setDetails(true)} onStop={job.running ? stop : undefined} onRetry={retryMedia} disconnected={Boolean(connectionError)} submitting={submitting} /> :
            <div className="initialization-operation" role="status">
              {busy && <LoaderCircle className="spin" size={20} />}
              <p>{job.error || (busy ? job.message : tr("安装已停止，已下载的文件会保留。"))}</p>
              {!busy && <button className="primary" disabled={Boolean(connectionError)} onClick={retryMedia}>{tr("继续安装")}</button>}
            </div>)}
          {step === "proxy" && <>
            <ProxySettings initializing status={status} onConfirm={confirm} onDirty={setProxyDirty} onApplied={async () => { setProxy(await api("/proxy")); pollNow.current?.(); }} />
            {proxy?.active && <InitializationDNS applied={Boolean(proxy?.active && proxy?.running && !proxy?.route_error)} busy={busy} onSave={saveInitializationDNS} />}
            {choice?.clone && !needsProxySetup(null, status, proxy) && <HostCloneSummary pending={choice.pending} onChange={setChoice} />}
          </>}
          {step === "install" && !hostBlock && (ready ? <div className="initialization-ready"><ShieldCheck size={36} /><h2>{tr("环境已就绪")}</h2><p>{tr("独立客机已安装，工具、文件和登录状态会持续保存。以后打开 CCBox 可直接进入工作台。")}</p></div> : <>
            {exitCandidate && <section className="initialization-notice" aria-label="确认固定出口"><p>客机终端、浏览器和代理已测得一致出口。请确认是否将它绑定为固定出口。</p><button disabled={busy || Boolean(connectionError)} onClick={bindExit}>绑定检测到的固定出口 {exitCandidate}</button></section>}
            {needsExitRestart && <section className="initialization-notice" aria-label="固定出口已保存"><p>固定出口已保存。重启客机并重新检测后才能进入工作台。</p><button className="primary" disabled={busy || Boolean(connectionError)} onClick={restart}>{status.vm_running ? "重启客机并重新检测" : "启动客机并重新检测"}</button></section>}
            {rejectedExit && <div className="initialization-notice" role="alert">
              <p>{tr("当前代理出口被检测为中国大陆，CCBox 外网保持关闭。更换并应用符合要求的代理节点后，可继续原安装。")}</p>
              <button className="primary" disabled={Boolean(connectionError)} onClick={() => { setError(""); setStep("proxy"); }}>{tr("更换 CCBox 代理节点")}</button>
            </div>}
            {!rejectedExit && (progress ? <SetupProgress embedded job={progress} onDetails={() => setDetails(true)} onStop={stop} onRetry={needsExitRestart ? restart : install} disconnected={Boolean(connectionError)} submitting={submitting} /> : (busy || status.guest_system !== "macos" || !networkPending) && <div className="initialization-operation" role="status">{busy && <LoaderCircle size={22} className="spin" />}<p>{(job.message !== "已完成" && job.message) || (job.error ? "本次启动未完成，请按下方提示处理。" : status.vm_running ? "请完成客机连接和网络检查。" : "准备继续原安装，已有文件和磁盘会保留。")}</p>{!busy && !job.error && !needsExitRestart && <button className="primary" disabled={Boolean(connectionError)} onClick={install}>{status.ready ? "重新启动并检查" : "继续安装"}</button>}{busy && <button onClick={stop} disabled={submitting}>{tr("停止安装")}</button>}</div>)}
            {pending?.system === "macos" && macRecovery?.available && <section className="initialization-notice" aria-label="恢复 macOS 组件安装">
              <h2>继续安装 macFUSE</h2>
              <p>macOS 27 需要你在客机中完成一次管理员授权，这是正常流程。客机磁盘和安装进度已保留。请按以下顺序操作：</p>
              <ol>
                <li>启动恢复客机。</li>
                <li>打开恢复画面，先登录安装时创建的客机普通账户。</li>
                <li>点击「打开 Apple Installer」继续安装。</li>
                <li>安装器要求管理员认证时，用户名填 cagesetup，密码与你登录 CCBox 的账户密码相同。</li>
                <li>系统弹出允许访问系统配置文件的提示时，选择允许。</li>
              </ol>
              <p>安装过程中关闭恢复画面会取消本次作业；取消不会丢失已有进度，重新启动客机后再试。反复失败时，可使用页面底部的「日志与诊断」查看记录。</p>
              {!macRecovery.running && <button disabled={busy} onClick={() => run(() => api("/macos/install-recovery", { action: "start" }))}>启动恢复客机</button>}
              {macRecovery.running && <MacOSLogin initialSetup installRecovery label="打开恢复画面" setupHint="先登录安装时创建的客机普通账户，再点击「打开 Apple Installer」。管理员认证用户名填 cagesetup，密码与 CCBox 账户相同；系统提示时选择允许。" setupStatus="安装完成后返回 CCBox 继续置备。" setupActions={<button disabled={busy} onClick={() => run(() => api("/macos/install-recovery", { action: "resume" }))}>打开 Apple Installer</button>} onSettings={() => setHelp(true)} />}
            </section>}
            {pending?.system === "macos" && macRecovery && !macRecovery.available && macRecovery.can_prepare && <section className="initialization-notice" aria-label="macOS 安装恢复">
              <p>检测到未完成的 macOS 安装；macOS 27 需要你在客机中完成一次管理员授权，这是正常流程。后续恢复将沿用原客机磁盘。准备完成后，这里会出现继续安装的指引。</p>
              <button disabled={busy} onClick={() => run(async () => { await api("/macos/install-recovery", { action: "prepare" }); pollNow.current?.(); })}>准备恢复入口</button>
            </section>}
            {pending?.system === "macos" && macRecovery && !macRecovery.available && !macRecovery.can_prepare && <section className="initialization-notice" aria-label="macOS 恢复入口不可用">
              <p>检测到未完成的 macOS 安装；macOS 27 需要你在客机中完成一次管理员授权，这是正常流程。恢复入口尚未就绪，可能仍在准备中。可查看操作详情了解进度，或继续原安装；现有数据会保留。</p>
              <button disabled={busy} onClick={() => setDetails(true)}>{tr("查看操作详情")}</button>
              <button className="primary" disabled={busy || Boolean(connectionError)} onClick={install}>继续原安装</button>
            </section>}
            {pending?.system === "macos" && recoveryError && <section className="initialization-notice" role="alert" aria-label="恢复状态读取失败">
              <p>暂时无法读取 macOS 安装恢复状态，安装进度不受影响。</p>
              <p><SafetyMessage message={recoveryError} /></p>
              <button disabled={busy} onClick={() => pollNow.current?.()}>重新检查</button>
            </section>}
            {job.error && !rejectedExit && !progress && !(status.guest_system === "macos" && networkPending) && <div className="initialization-notice" role="alert"><SafetyMessage message={job.error} />{!networkPending && !needsExitRestart && <button className="primary" disabled={busy || Boolean(connectionError)} onClick={install}>{tr("继续安装")}</button>}</div>}
            {status.guest_system === "macos" && status.vm_running && !status.ready && !busy && <section className="initialization-notice"><h2>连接虚拟 Mac</h2><p>{status.environment_update_error || "客机已经启动，尚未建立工作台连接。请先检查客机是否停在登录画面。"}</p><MacOSLogin onSessionClosed={() => pollNow.current?.()} /><button disabled={Boolean(connectionError)} onClick={install}>重新连接并检查</button></section>}
            {status.ready && network.mode !== "open" && !busy && !needsExitRestart && !rejectedExit && <>
              {status.guest_system === "macos" && <InitializationChecks status={status} busy={Boolean(connectionError)} onWorkspace={setApprovalWorkspace} onCheck={checkNetwork} onStart={install} onRestart={restart} onUpdate={() => run(() => api("/environment/update", {}))} onDiagnostics={() => setHelp(true)} />}
              <div className="initialization-network"><p>{status.safety?.error || job.error || status.network_error || "客机已经连接，请完成网络和隔离检查。"}</p><button disabled={Boolean(connectionError)} onClick={checkNetwork}>{tr("运行网络与隔离检查")}</button></div>
            </>}
            {hostNetworkFailed && <p>恢复主机网络后点击「继续安装」，已下载的安装文件会保留。</p>}
            {!failureType && !hostNetworkFailed && !rejectedExit && progress?.setup_progress.operation !== "boot" && (progress?.setup_progress.phase === "image" || (failed && !networkPending)) && <p>主机上的系统镜像和安装组件下载遵循主机代理设置。可在操作详情中查看下载进度和重试记录。客机内的联网请求使用 CCBox 代理。</p>}
            <div className="initialization-recovery">{!failureType && !rejectedExit && <button onClick={() => setStep("proxy")} disabled={busy}>{tr("检查 CCBox 代理配置")}</button>}{!progress && <button onClick={() => setDetails(true)}>{tr("查看操作详情")}</button>}</div>
          </>)}
        </div>
        {hostBlock && step !== "system" && <VirtualizationNotice key={failureKey} blocked={hostBlock} onReady={onHostReady} />}
        {error && !(step === "install" && rejectedExit && isRejectedProxyExit(error)) && <p className="initialization-notice" role="alert"><SafetyMessage message={error} /></p>}
        {submitting && <p role="status" className="initialization-action-status"><LoaderCircle size={16} className="spin" />{tr(submitting)}</p>}
        <footer className="initialization-actions">
          {mediaReady || step === "system" ? <span /> : <button className="text-button" disabled={busy} onClick={media ? () => { setHostBlock(""); setError(""); setStep("system"); } : back}><ChevronLeft size={16} />{tr("上一步")}</button>}
          {step === "system" && <button className="primary" disabled={busy || !storage?.directory.trim() || choice === undefined || (!choice?.clone && !validGuestChoice(choice)) || choice?.clone && choice.guest_system === "windows-11" && !choice.editor_terms || Boolean(connectionError)} onClick={nextFromSystem}>{tr(liteSetup ? "开始安装" : lite ? "下一步，选择线路" : "保存并继续")}</button>}
          {step === "proxy" && (proxy?.sources?.some(source => source.nodes?.length) || proxy?.active) && <button className="primary" disabled={busy || Boolean(hostBlock) || proxyDirty || !account?.guest_system && !pending && !validGuestChoice(choice) || needsProxySetup(null, status, proxy) || Boolean(connectionError)} onClick={install}>{tr(pending || account?.guest_system ? "继续启动" : "创建并启动环境")}</button>}
          {step === "install" && ready && <button className="primary" disabled={Boolean(connectionError)} onClick={enter}>{tr("完成设置")}</button>}
        </footer>
      </>}
      {(step !== "proxy" || hostBlock) && <div className="initialization-support"><button className="text-button" aria-expanded={help} onClick={() => setHelp(!help)}>{tr("日志与诊断")}</button>{navigation && !busy && <button className="text-button" onClick={() => navigation.open()}>{tr("只连接 SSH 主机")}</button>}</div>}
      {(step !== "proxy" || hostBlock) && help && <DiagnosticSettings />}
    </section>
    {approvalWorkspace && <InitializationProjectApproval workspace={approvalWorkspace} jobRunning={Boolean(job.running)} onClose={() => { setApprovalWorkspace(""); pollNow.current?.(); }} onApproved={() => { setApprovalWorkspace(""); void checkNetwork(); }} />}
    {details && <Modal title={tr("初始化操作详情")} onClose={() => setDetails(false)}><InitializationDetails status={status} /></Modal>}
    {dialog && <Modal title={tr(dialog.title)} onClose={() => settleDialog(false)} footer={<><button data-safe-action={dialog.discard || undefined} className={dialog.discard ? "primary" : undefined} onClick={() => settleDialog(false)}>{tr(dialog.discard ? "返回继续编辑" : "取消")}</button><button className={dialog.discard ? undefined : "primary"} onClick={() => settleDialog(true)}>{tr(dialog.confirm)}</button></>}><div className="modal-body"><p>{tr(dialog.body)}</p></div></Modal>}
  </div>;
  return renderFirstHome({ panel, monitor: pollNow, installing: busy });
}
