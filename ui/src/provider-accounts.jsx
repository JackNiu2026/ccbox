import React, { useState } from "react";
import { Plus, RefreshCw } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import "./provider-accounts.css";

function AliasForm({ ai, row, profile, close }) {
  const [label, setLabel] = useState(ai.hide && profile?.label?.includes("***@***") ? "" : profile?.label || "");
  const alias = label.trim();
  return <form className="provider-actions" onSubmit={async event => {
    event.preventDefault();
    if (alias && Array.from(alias).length <= 48 && await ai.change(row, profile, "rename", alias)) close();
  }}>
    <input autoFocus required value={label} aria-label={tr("资料别名")} placeholder={tr("资料别名")}
      onChange={event => setLabel(event.target.value)} onKeyDown={event => {
        if (event.key === "Escape" && !event.nativeEvent.isComposing) close();
      }} />
    <button className="primary" disabled={ai.busy || !alias || Array.from(alias).length > 48}>{tr("保存")}</button>
    <button type="button" onClick={close}>{tr("取消")}</button>
    {Array.from(alias).length > 48 && <small role="alert">{tr("别名最多 48 个字符")}</small>}
  </form>;
}

function Profile({ ai, row, profile }) {
  const [editing, setEditing] = useState(false);
  const running = row.session?.profileId === profile.id;
  const isDefault = row.defaultId === profile.id;
  const change = action => ai.change(row, profile, action);
  const action = running ? "回到窗口" : row.session ? "切换至此资料" : profile.confirmed ? "打开" : "继续登录";
  return <article aria-label={profile.label}>
    <div className="provider-actions">
      <strong><bdi>{profile.label}</bdi></strong>
      <small>#{profile.id.slice(-8)} · {[profile.createdAt, profile.archivedAt || profile.confirmedAt].filter(Boolean).map(t => new Date(t*1000).toLocaleString()).join(" · ")}</small>
      {profile.purging && <small role="status">{tr("清除未完成，请重试")}</small>}
      {running && <small className="provider-running">{tr("正在运行")}</small>}
      {isDefault && <small>{tr("默认")}</small>}
      <small>{tr(profile.archived ? "已归档" : profile.confirmed ? "本人确认，未核验" : "登录未确认")}</small>
    </div>
    {editing ? <AliasForm ai={ai} row={row} profile={profile} close={() => setEditing(false)} /> :
      <div className="provider-actions">
        {profile.archived
          ? <>
            {!profile.purging && <button disabled={ai.busy} onClick={() => setEditing(true)}>{tr("重命名")}</button>}
            <button disabled={ai.busy || profile.purging} onClick={() => change("restore")}>{tr("恢复资料")}</button>
            <button disabled={ai.busy || Boolean(row.session)} onClick={() => change("purge")}>{tr("永久清除")}</button>
          </>
          : <>
            {row.installed && !row.external && !row.pending && <button disabled={ai.busy || !ai.online} onClick={() => ai.open(row, profile)}>{tr(action)}</button>}
            {running && !profile.confirmed && <button disabled={ai.busy} onClick={() => change("confirm")}>{tr("我已登录")}</button>}
            {profile.confirmed && <button disabled={ai.busy} onClick={() => change("unconfirm")}>{tr("撤销登录确认")}</button>}
            {!isDefault && <button disabled={ai.busy} onClick={() => change("set-default")}>{tr("设为默认")}</button>}
            <button disabled={ai.busy} onClick={() => setEditing(true)}>{tr("重命名")}</button>
            {!running && <button disabled={ai.busy} onClick={() => change("archive")}>{tr("归档")}</button>}
          </>}
      </div>}
  </article>;
}

function ClientSection({ ai, row }) {
  const [adding, setAdding] = useState(false);
  const { installed, plan, session } = row;
  const previous = !session && row.provider === ai.reopen?.provider && row.profiles.find(p=>p.id===ai.reopen.previous && !p.archived);
  const maintain = (action, label) => <button className={action === "install" ? "primary" : undefined}
    disabled={(!ai.online && !["check-remove","remove"].includes(action)) || ai.busy || Boolean(session)} onClick={() => ai.maintain(row, action)}>
    {tr(label)}
  </button>;
  return <section className="provider-client" aria-label={row.name}>
    <div className="provider-actions">
      <h2>{row.name}</h2>
      <small>{installed ? row.version || tr("已安装") : tr("未安装")}</small>
      {session && !row.unavailable && <button disabled={ai.busy} onClick={() => ai.stop(row)}>{tr("停止应用")}</button>}
      <span className="desktop-toolbar-spacer" />
      {ai.index && !adding && !row.external && !row.unavailable && !ai.disabled && <button disabled={ai.busy} onClick={() => setAdding(true)}>
        <Plus size={15} />{tr("添加账号")}</button>}
    </div>
    {row.unavailable ? <p role="status">{tr("暂时无法核实此应用，请稍后刷新。")}</p> : ai.disabled ? null : row.external ? <p>{tr("检测到自行安装的应用，CCBox 不接管此安装。")}</p> : <>
      <p>{tr("登录资料保存在客机。打开资料后在应用内登录并查看用量。默认选择仅影响下次启动。")}</p>
      {row.provider === "grok" && <p>{tr("Grok Build 使用官方 cursor 软件包。已有的外部安装不能由 CCBox 接管。")}</p>}
      {row.provider === "antigravity" && <p>{tr("官方 Remote 取决于账号资格和网络。兼容性尚未验证，请在应用内管理和撤销配对。")}</p>}
      <div className="provider-actions">
        {row.pending && <p role="status">{tr("上次安装未完成，核实并修复后才能使用。")}</p>}
        {previous && !row.pending && <button disabled={ai.busy || !ai.online} onClick={()=>ai.open(row,previous)}>{tr("重新打开原资料")}</button>}
        {installed && !row.pending && maintain("check-remove","检查卸载范围")}
        {maintain("check", installed ? "检查更新" : "检查安装包")}
        {plan?.id && (plan.removeOnly ? maintain("remove","卸载应用") : installed ? <>
          {plan.canUpdate !== false && maintain("update", "更新应用")}
          {!plan.canUpdate && maintain("repair", "修复应用")}
        </> : maintain("install", "安装"))}
      </div>
      {session && <p>{tr("维护前请先停止应用。")}</p>}
      {plan?.id && <p>{plan.version} · {plan.summary}</p>}
      {adding && ai.index && <AliasForm ai={ai} row={row} close={() => setAdding(false)} />}
    </>}
    {!ai.disabled && !row.unavailable && row.profiles.map(profile => <Profile key={profile.id} ai={ai} row={row} profile={profile} />)}
  </section>;
}

export default function ProviderAccounts({ ai, refreshClaude, onWeb, onDesktop, children }) {
  const show = provider => ai.filter === "all" || ai.filter === provider;
  return <div className="provider-accounts">
    <div className="provider-actions provider-filters" role="group" aria-label={tr("筛选平台")}>
      {[["all", tr("全部")], ["claude", "Claude"], ...ai.rows.map(row => [row.provider,row.name])].map(([id,name]) =>
        <button key={id} aria-pressed={ai.filter === id} onClick={() => ai.setFilter(id)}>{name}</button>)}
      <button className="icon-button" aria-label={tr("刷新")} disabled={ai.busy} onClick={() => { void ai.refresh(); void refreshClaude(); }}><RefreshCw size={16}/></button>
    </div>
    {ai.error && <p className="error-message" role="alert">{ai.error}</p>}
    {!ai.online && <p role="status">{tr("等待网络检测通过")}</p>}
    {ai.busy && <p role="status">{ai.job?.running ? ai.job.message : tr("处理中")}</p>}
    {ai.rows.filter(row => show(row.provider)).map(row => <ClientSection key={row.provider} row={row} ai={ai} />)}
    {show("claude") && <>
      <h2>Claude Code</h2>
      {children}
      <div className="provider-actions">
        <small>{tr("其他登录入口")}</small>
        {onWeb && <button disabled={ai.busy || !ai.online} onClick={onWeb}>{tr("Claude 网页版")}</button>}
        {onDesktop && <button disabled={ai.busy} onClick={onDesktop}>{tr("Claude 桌面版")}</button>}
      </div>
    </>}
  </div>;
}
