import React, { createContext, useContext, useState } from "react";
import { ChevronDown, Languages, X } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { isClaudeChat } from "./translation.mjs";

export const TranslationContext = createContext(null);

// Each surface owns its own toolbar and mount point. Only a connected,
// unlocked composer may register a control with this scope.
export function TranslationScope({ children, split = false }) {
  const [host, setHost] = useState(null);
  const [control, register] = useState(null);
  const [notice, setNotice] = useState("");
  return <TranslationContext.Provider value={{host, setHost, control, register, split, notice, setNotice}}>
    {children}
  </TranslationContext.Provider>;
}

export function TranslationSlot() {
  const {setHost,notice,setNotice,control}=useContext(TranslationContext);
  return <div className="translation-slot">
    {notice && !control?.inline && <div className="translation-notice" role="status">
      <Languages size={16} />{notice}
      <button type="button" aria-label={tr("关闭")} onClick={() => setNotice("")}><X size={15}/></button>
    </div>}
    <div className="translation-host" ref={setHost} />
  </div>;
}

export function TranslationShortcut({ tab }) {
  const scope = useContext(TranslationContext);
  const [menu,setMenu]=useState(false);
  if (!scope) return null;
  if (tab) {
    try {
      if (new URL(tab.url).origin !== "https://claude.ai" || tab.incognito || tab.login || tab.blocked) return null;
    } catch { return null; }
  }
  const supported = !tab || (!scope.split && isClaudeChat(tab));
  const active = supported && scope.control?.id === tab?.id ? scope.control : null;
  const expanded = !!active?.open;
  function toggle() {
    if (active?.inline) return active.toggle();
    if (active) {
      const hint = active.project ? tr("请打开 Claude 对话或 Claude Code 会话。")
        : tab ? tr("请重新启动环境以连接行内翻译。")
        : tr("当前桌面未连接行内翻译，请退出并重新打开受管 Claude 桌面版。");
      scope.setNotice(scope.notice ? "" : hint);
      return;
    }
    scope.setNotice(scope.notice ? "" : scope.split ? tr("请先退出分屏，再打开翻译。")
      : supported ? tr("请先登录 CCBox 并等待 Claude 画面连接。")
      : tr("请打开 Claude 对话或 Claude Code 会话。"));
  }
  if (active?.inline) return <div className="inline-tools" onBlur={e=>{
    if (!e.currentTarget.contains(e.relatedTarget)) setMenu(false);
  }} onKeyDown={e=>{ if (e.key==="Escape") setMenu(false); }}>
    <button type="button" className="translation-shortcut" aria-pressed={expanded}
      title={tr("开启后，CCBox 会将可见回复和中文草稿发送至 DeepSeek 翻译，失败时使用自建翻译服务")}
      onClick={()=>{ setMenu(false); toggle(); }}>
      <Languages size={15} aria-hidden="true"/>{tr("翻译")}
    </button>
    <button type="button" className="translation-shortcut" aria-label={tr("翻译模式")}
      aria-expanded={menu} onClick={()=>setMenu(!menu)}><ChevronDown size={13}/></button>
    {menu && <div className="inline-modes" role="group" aria-label={tr("翻译模式")}>
      {[["both",tr("双语对照")],["zh",tr("仅显示中文")],["off",tr("仅显示原文")]].map(([key,label])=>
        <button type="button" key={key} aria-pressed={active.mode===key}
          onClick={()=>{ active.choose(key); setMenu(false); }}>{label}</button>)}
      <small>{tr("开启后，CCBox 会将可见回复和中文草稿发送至 DeepSeek 翻译，失败时使用自建翻译服务")}</small>
    </div>}
  </div>;
  return <button type="button" className="translation-shortcut" onClick={toggle}
    aria-expanded={!!scope.notice} data-available={!!active} title={tr("翻译")}>
    <Languages size={15} aria-hidden="true"/>{tr("翻译")}
  </button>;
}
