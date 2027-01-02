import React, {useState} from "react";
import {api} from "./api";
import {platformLinks} from "./client-view-state.mjs";
import {maskedAccount} from "./service-state.mjs";
import {translate as tr} from "./message-catalog.mjs";
import {InlineSelect} from "./inline-select";

export function DesktopBindings({accounts, hide, notify}) {
  if (!accounts.profiles.length) return null;
  return <details className="browser-profiles">
    <summary>{tr("Claude Desktop 实例与网页账号")}</summary>
    <p>{tr("切换到运行中的实例时，网页版跟随绑定的账号。请分别登录，并核对两边身份。")}</p>
    {["default","2","3","4"].map(slot=>{
      const value=accounts.bindings[slot];
      const name=slot==="default"?tr("默认实例"):tr("独立实例 {0}",slot);
      return <div key={slot}><span>{name}</span>
        <InlineSelect aria-label={name} value={accounts.profiles.some(p=>p.id===value)?value:""}
          onValueChange={id=>{if (!accounts.bind(slot,id)) notify(tr("绑定仅在当前窗口生效"));}}>
          <option value="">{tr("不联动")}</option>
          {accounts.profiles.map(p=><option key={p.id} value={p.id}>{maskedAccount(p.label || p.email,hide)} · #{p.id.slice(-6)}</option>)}
        </InlineSelect>
      </div>;
    })}
  </details>;
}

export function BrowserUsers({accounts, tabs, confirm, close, ready}) {
  const [users,setUsers]=useState(null);
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState("");
  async function refresh(action) {
    if (busy || !ready) return;
    setBusy(true);
    setError("");
    try {
      if (action) await action();
      const result=await api("/ai-browser-users",{mode:"list"});
      if (!Array.isArray(result.users)) throw Error(tr("请在设置中更新环境组件后重试。"));
      setUsers(result.users);
    } catch(e) { setError(e.message); setUsers(null); }
    finally { setBusy(false); }
  }
  async function manage(user, name, pages) {
    if (user.running) {
      if (!await confirm({title:tr("关闭此用户的全部网页？"),body:name+" · "+tr("请先保存网页中的工作。登录资料会保留。"),confirm:tr("关闭网页")})) return;
      await refresh(async()=>{for (const page of pages) await close(page);});
    } else {
      if (!await confirm({title:tr("清除此浏览器用户？"),body:name+" · "+tr("此用户的网页登录、历史与网站数据将永久删除。客户端资料和其他用户不受影响。"),confirm:tr("永久清除网页资料")})) return;
      await refresh(()=>api("/ai-browser-users",{mode:"forget",platform:user.platform,browserProfile:user.browserProfile,ticket:user.ticket}));
    }
  }
  return <details className="browser-profiles" onToggle={e=>{if(e.currentTarget.open) void refresh();}}>
    <summary>{tr("管理浏览器用户")}</summary>
    <p>{tr("移除或归档账号会保留网页资料。清理前请先关闭该用户的所有网页。")}</p>
    <button className="quiet-button" disabled={!ready || busy} onClick={()=>refresh()}>{tr("刷新浏览器用户")}</button>
    {error && <p role="alert">{error}</p>}
    {users?.length===0 && <p>{tr("暂无独立浏览器用户")}</p>}
    {users?.map(user=>{
      const pages=tabs.filter(t=>t.platform===user.platform && t.browserProfile===user.browserProfile);
      const label=accounts.label(user);
      const name=[platformLinks.find(p=>p.id===user.platform)?.name,label || tr("未绑定用户"),
        user.browserProfile && !label.startsWith("#") && "#"+user.browserProfile.slice(-6)].filter(Boolean).join(" · ");
      return <div key={user.platform+"-"+user.browserProfile}>
        <bdi>{name}</bdi>
        <span>{user.running?tr("运行中"):tr("已关闭")}</span>
        <button className="quiet-button" disabled={!ready || busy || (user.running ? !pages.length : !user.ticket || !!pages.length)}
          onClick={()=>manage(user,name,pages)}>{tr(user.running?"关闭网页":"清理资料")}</button>
      </div>;
    })}
  </details>;
}
