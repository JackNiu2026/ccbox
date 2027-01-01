import React, { useEffect, useRef, useState } from "react";
import { Clipboard, Copy, Power, UsersRound, X } from "lucide-react";
import { DesktopToolbar, useDesktopZoom } from "./claude-desktop";
import { RemoteView } from "./views";
import { translate as tr } from "./message-catalog.mjs";
import { api } from "./api";
import { startLogin } from "./client-view-state.mjs";

function LoginControl({ id, connected, online, busy, onStatus, confirmed }) {
  const active = useRef(null);
  const [state, setState] = useState("idle");
  const enabled = connected && online;
  useEffect(() => {
    setState("idle");
    return () => {
      const current = active.current;
      active.current = null;
      void current?.cancel().catch(() => {});
    };
  }, [id, enabled]);
  const start = () => {
    if (active.current || !enabled) return;
    setState("starting");
    const login = startLogin(api, id, reason => {
      if (active.current === login) {
        active.current = null;
        setState(reason === "ended" ? "ended" : "expired");
      }
    });
    active.current = login;
    login.ready.then(() => {
      if (active.current === login) setState("active");
    }).catch(error => {
      if (active.current !== login) return;
      active.current = null;
      setState("idle");
      onStatus(error.message);
    });
  };
  const cancel = async () => {
    const login = active.current;
    if (!login) return;
    setState("cancelling");
    try { await login.cancel(); }
    catch (error) { if (active.current === login) onStatus(error.message); }
    finally {
      if (active.current === login) {
        active.current = null;
        setState("idle");
      }
    }
  };
  const activeLogin = state === "active" || state === "cancelling";
  return <div className="desktop-progress" role="status">
    {activeLogin ? <>
      <button disabled={state !== "active"} onClick={cancel}>{tr("取消登录回调")}</button>
      <small>{tr("请在 5 分钟内完成登录。锁定、断网或离开画面后回调失效。取消后将关闭本次登录浏览器。")}</small>
    </> : <>
      <button disabled={busy || !enabled || state === "starting"} onClick={start}>{tr("开始登录")}</button>
      {!confirmed && <small>{tr(state === "ended" ? "授权窗口已结束，请在应用内确认登录结果。" : state === "expired" ? "登录回调已过期，请重新开始。" : "先点击「开始登录」，再在应用中登录。")}</small>}
    </>}
  </div>;
}

export default function ClientDesktop({ client, ai, remoteRef, keyboard, visible, onStatus, onHide, expandSidebar }) {
  const [zoom, setZoom] = useDesktopZoom();
  const [attempt, setAttempt] = useState(0);
  const [fallback, setFallback] = useState(null);
  const [connected, setConnected] = useState(false);
  const transfer = useRef(null);
  if (!client?.session || !client.target) return <main className="desktop-empty">
    <p role="status">{ai.error || tr("此窗口不可用，请检查应用状态。")}</p>
    <button onClick={() => ai.manage(client?.provider)}>{tr("账号管理")}</button>
    <button onClick={onHide}>{tr("返回工作台")}</button>
  </main>;
  const { session, target } = client;
  const title = client.name + " · " + target.label;
  const reconnect = () => { setAttempt(value => value + 1); void ai.refresh(); };
  return <main className="claude-desktop-view" aria-label={title}>
    <DesktopToolbar desktop={{running:true, version:client.version}}
      title={<bdi title={title} style={{display:"block",maxWidth:"30vw",overflow:"hidden",textOverflow:"ellipsis",whiteSpace:"nowrap"}}>{title}</bdi>}
      zoom={zoom} setZoom={setZoom} refresh={reconnect} deviceCheck={false} busy={client.unavailable}
      refreshLabel={tr("重新连接画面")} sidebarCollapsed={false}>
      {expandSidebar}
      <button className="icon-button" aria-label={tr("复制")} onClick={() => { remoteRef.current?.focus(); remoteRef.current?.copy(); }}><Copy size={15}/></button>
      <button className="icon-button" aria-label={tr("粘贴")} onClick={() => { remoteRef.current?.focus(); remoteRef.current?.paste(); }}><Clipboard size={15}/></button>
      {!target.confirmed && <button disabled={ai.busy || client.unavailable} onClick={() => ai.change(client, target, "confirm")}>{tr("我已登录")}</button>}
      <button onClick={() => ai.manage(client.provider)}><UsersRound size={15}/>{tr("管理")}</button>
      <button disabled={ai.busy || client.unavailable} onClick={() => ai.stop(client)}><Power size={15}/>{tr("停止应用")}</button>
      <button className="icon-button" aria-label={tr("隐藏窗口")} onClick={onHide}><X size={16}/></button>
    </DesktopToolbar>
    <LoginControl id={session.id} connected={connected && visible} online={ai.online}
      confirmed={target.confirmed} busy={client.unavailable || Boolean(ai.error)} onStatus={onStatus} />
    {fallback !== null && <div className="desktop-actions">
      <textarea ref={transfer} autoFocus defaultValue={fallback} aria-label={tr("剪贴板文本")} />
      <button onClick={() => { remoteRef.current?.pasteText(transfer.current.value); setFallback(null); }}>{tr("粘贴")}</button>
      <button onClick={() => setFallback(null)}>{tr("取消")}</button>
    </div>}
    <div className="desktop-screen">
      <RemoteView key={attempt} ref={remoteRef} visible={visible} focused={fallback === null}
        desktop clientSession={session.id} onConnected={setConnected} copyScope={session.id} systemClipboard={false}
        zoom={zoom} keyboard={keyboard} onStatus={onStatus} onFallback={text => setFallback(text)} />
    </div>
  </main>;
}
