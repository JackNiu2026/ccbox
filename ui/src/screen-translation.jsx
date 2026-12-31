import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { TranslationContext } from "./translation-shortcut";
import { translate as tr } from "./message-catalog.mjs";
import { api } from "./api";
import { followInline } from "./inline-translation.mjs";
import { codeSessionPath, isClaudeChat } from "./translation.mjs";
import { getClientContext } from "./client-context.mjs";
import { useAccount } from "./account";
import "./screen-translation.css";

async function onlineTranslate(text, source, signal) {
  const result = await api("/account/translate", {text, source}, "POST", {}, {signal});
  return result.text;
}

function unavailable(error) {
  if (error.status === 403) return tr("请登录 CCBox 账户使用在线翻译");
  if (error.status === 429) return tr("翻译请求频繁，请稍后再试");
  return tr("在线翻译暂不可用");
}

async function preferenceKey(owner) {
  // Keep account names out of storage and ignore the old unscoped preference.
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(owner));
  // Consent for self-hosted translation must never enable external processing.
  return "ccbox.translation.deepseek.enabled." + Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2,"0")).join("");
}

export function ScreenTranslation({tab, instance="", owner, desktopInline=false}) {
  const scope = React.useContext(TranslationContext);
  const account = useAccount()?.account;
  const connection = getClientContext().connection_id;
  const user = owner ?? (account?.online_username?.trim() || account?.username);
  if (!user?.trim() || !connection || connection === "disconnected") return null;
  const identity = JSON.stringify([connection,user,account?.username,account?.device_binding]);
  if (tab && !isClaudeChat(tab) || account && !account.unlocked) return null;
  const panel = <TranslationPanel key={JSON.stringify([identity,instance,tab?.id,tab?.document,tab?.url,tab?.inlineTranslation,desktopInline])}
    desktopInline={desktopInline}
    owner={identity} tab={tab} instance={instance}/>;
  if (!scope) return panel;
  return scope.host ? createPortal(panel, scope.host) : null;
}

function InlinePanel({tab,instance,open,setOpen,storageKey}) {
  const scope=React.useContext(TranslationContext);
  const register=scope?.register, setNotice=scope?.setNotice;
  const [mode,setMode]=useState(()=>{
    try { return localStorage.getItem(storageKey+".mode")==="zh" ? "zh" : "both"; }
    catch { return "both"; }
  });
  const selected=useRef(mode);
  selected.current=mode;
  const [notice,show]=useState("");
  const {id,document:doc,url}=tab || {};
  const path=url ? new URL(url).pathname : "";
  const choose=React.useCallback(next=>{
    if (next==="off") { setOpen(false); return; }
    setMode(next);
    setOpen(true);
    try { if (storageKey) localStorage.setItem(storageKey+".mode",next); } catch { /* in-memory only */ }
  },[setOpen,storageKey]);
  React.useLayoutEffect(()=>{
    if (!register) return;
    register({id,inline:true,open,mode:open?mode:"off",choose,toggle:()=>setOpen(!open)});
    setNotice("");
    return ()=>register(null);
  },[register,setNotice,id,open,mode,choose,setOpen]);
  useEffect(()=>{
    show("");
    if (!open) return;
    if (path && !doc) { show(tr("正在确认当前页面，请稍候。若长时间未响应，请刷新 Claude 页面。")); return; }
    const target=path ? {id,document:doc,path} : {desktop:instance || "default"};
    const controller=new AbortController();
    followInline({
      signal:controller.signal,mode:()=>selected.current,
      sync:(inline,signal)=>api("/account/claude-reply",{...target,inline},"POST",{},{signal}),
      translate:onlineTranslate,
      report(error,result) {
        if (error?.status===410) show(tr("对话已切换，已停止读取"));
        else if (error?.status===501) show(path ? tr("请重新启动环境以连接行内翻译。") : tr("当前桌面未连接行内翻译，请退出并重新打开受管 Claude 桌面版。"));
        else if (error) show(unavailable(error));
        else if ((!path && result.state==="hidden") ||
          result.state==="inline" && !result.matched && (!path && !result.composer || codeSessionPath.test(path) || path.startsWith("/chat/")))
          show(tr("暂未识别到可翻译的 Claude 回复。"));
        else show("");
      }
    });
    return ()=>controller.abort();
  },[id,doc,path,open,instance]);
  return open && notice ? <div className="translation-notice" role="status">{notice}</div> : null;
}

function TranslationPanel({tab, owner, instance, desktopInline}) {
  const inline=desktopInline || !!tab?.inlineTranslation && !new URL(tab.url).pathname.startsWith("/project");
  const {register,setNotice}=React.useContext(TranslationContext) || {};
  const id=tab?.id;
  const project=tab && new URL(tab.url).pathname.startsWith("/project");
  React.useLayoutEffect(()=>{
    if (inline || !register) return;
    setNotice("");
    register({id,project});
    return ()=>{register(null);setNotice("");};
  },[inline,id,project,register,setNotice]);
  if (!inline) return null;
  return <InlinePreferences tab={tab} owner={owner} instance={instance}/>;
}

function InlinePreferences({tab,owner,instance}) {
  const browser=Boolean(tab);
  const [open, setEnabled] = useState(false);
  const [key, setKey] = useState();
  useEffect(() => {
    let live = true;
    let storageKey;
    function revoked(event) {
      if (event.key === null || (event.key === storageKey && event.newValue !== "1")) setEnabled(false);
    }
    preferenceKey(owner).then(value => {
      if (!live) return;
      value += browser ? ".inline" : ".inline-desktop."+instance;
      storageKey = value;
      window.addEventListener("storage", revoked);
      setEnabled(localStorage.getItem(value) === "1");
      setKey(value);
    }).catch(() => { if (live) setKey(null); });
    return () => {
      live = false;
      window.removeEventListener("storage", revoked);
    };
  },[owner,instance,browser]);
  const setOpen = React.useCallback(value => {
    setEnabled(value);
    if (!key) return;
    try {
      if (value) localStorage.setItem(key,"1");
      else localStorage.removeItem(key);
    } catch { /* Session only. */ }
  }, [key]);
  if (key === undefined) return null;
  return <InlinePanel key={key} tab={tab} instance={instance} open={open} setOpen={setOpen} storageKey={key}/>;
}
