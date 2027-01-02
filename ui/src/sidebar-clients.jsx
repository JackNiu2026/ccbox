import React, { useState } from "react";
import { ChevronDown, ChevronRight, Download, LoaderCircle, Power, Plus, CircleAlert, Globe2, Monitor, SquareTerminal } from "lucide-react";
import { platformLinks, webPlatform } from "./client-view-state.mjs";
import { sessionPage } from "./ai-clients";
import { LauncherArt } from "./launcher-art";
import { translate as tr } from "./message-catalog.mjs";

function Launcher({ kind, name, label, hint, active, disabled, running, starting, missing, unavailable, onOpen, onStop, stopDisabled, children }) {
  const [expanded, setExpanded] = useState(false);
  const choicesName = kind === "desktop" || kind === "code" ? name : tr("{0} 账号", name);
  const toggleLabel = tr(expanded ? "收起 {0}" : "展开 {0}", choicesName);
  const status = unavailable ? "暂不可用" : starting ? "正在启动" : running ? "运行中" : missing ? "未安装" : "";
  const title = [name, status && tr(status), hint].filter(Boolean).join(" · ");
  return <div className="sidebar-client" data-client={kind}>
    <div className={"client-line" + (active ? " selected" : "")}>
      <button type="button" className="client-launch" aria-current={active ? "page" : undefined}
        aria-label={label || tr("打开") + " " + name} aria-description={title} title={title}
        disabled={disabled} onClick={onOpen}>
        {kind === "code" ? <SquareTerminal size={15}/> : <Monitor size={15}/>}
        <span className="client-name">{kind === "code" ? name : tr("客户端")}</span>
        {unavailable ? <CircleAlert size={13}/> : starting ? <LoaderCircle size={13} className="spin"/> :
          running ? <span className="client-live"/> : missing ? <Download size={13}/> : null}
      </button>
      {onStop && <button className="icon-button" disabled={stopDisabled} title={tr("停止 {0}", name)}
        aria-label={tr("停止 {0}", name)} onClick={onStop}><Power size={13}/></button>}
      {children && <button className="icon-button" aria-expanded={expanded} title={toggleLabel}
        aria-label={toggleLabel} onClick={() => setExpanded(!expanded)}>
        {expanded ? <ChevronDown size={15}/> : <ChevronRight size={15}/>}
      </button>}
    </div>
    {expanded && children && <div className="client-choices">{children}</div>}
  </div>;
}

export function SidebarClients({ platforms, ai, localClients, webReady, webUnsupported, onWeb, page, busy, ready, running, desktop, code, fromSidebar, tabs, active, onSelect }) {
  const [expanded, setExpanded] = useState(() => {
    try { return sessionStorage.getItem("ccbox:sidebar-platform") || ""; } catch { return ""; }
  });
  const toggle = id => {
    const next = expanded === id ? "" : id;
    setExpanded(next);
    try { sessionStorage.setItem("ccbox:sidebar-platform", next); } catch { /* In-memory state still works. */ }
  };
  const webActive = webPlatform(tabs.find(tab => tab.id === active));
  const live = tabs.filter(tab => tab.kind === "terminal" && tab.terminalKind === "claude" && !tab.closed);
  const current = live.find(tab => tab.id === active);
  const desktopDisabled = busy || !running || !desktop.available || desktop.info?.busy;
  const instanceName = slot => slot ? tr("独立实例 {0}", slot) : tr("默认实例");
  const claude = <>
    <Launcher kind="desktop" name="Claude Desktop" label={tr("打开 Claude 桌面版")}
      hint={desktop.instances && instanceName(desktop.slot)} active={desktop.active}
      disabled={desktopDisabled} onOpen={fromSidebar(() => desktop.open(desktop.slot))}
      starting={desktop.starting} running={running && desktop.info?.running} missing={desktop.info?.installed === false}
      onStop={desktop.info?.running && desktop.info.stop} stopDisabled={desktopDisabled}>
      {desktop.instances && ["", "2", "3", "4"].map(slot =>
        <button key={slot} disabled={desktopDisabled} aria-pressed={desktop.slot === slot}
          onClick={fromSidebar(() => desktop.open(slot))}>{instanceName(slot)}</button>)}
    </Launcher>
    <Launcher kind="code" name="Claude Code" disabled={busy || !ready || !code.available || code.opening}
      active={Boolean(current)} starting={code.opening} running={running && live.length > 0}
      onOpen={live.length ? () => onSelect((current || live.at(-1)).id) : fromSidebar(() => code.open())}>
      {live.length > 0 && <>
        {live.map(tab => <button key={tab.id} disabled={busy || !ready} aria-pressed={tab === current}
          onClick={() => onSelect(tab.id)}><bdi>{tab.claudeLabel || tab.title || "Claude Code"}</bdi></button>)}
        <button disabled={busy || !ready || !code.available || code.opening} onClick={fromSidebar(() => code.open())}>
          <Plus size={13}/>{tr("新建会话")}</button>
      </>}
    </Launcher>
  </>;
  const desktopEntry = (id, name, row) => {
      if (!row) {
        const retry = localClients && running && ai.error;
        return <Launcher kind={id} name={name} label={tr("打开 {0} 客户端", name)}
          disabled={!retry || busy} unavailable={Boolean(retry)}
          hint={tr(retry ? "重试" : !running ? "等待环境就绪" : ai.probing ? "正在读取…" : "当前系统不支持")}
          onOpen={() => ai.refresh()}/>;
      }
      const profiles = row.profiles.filter(p => !p.archived);
      const unavailable = row.unavailable || ai.disabled || Boolean(ai.error);
      const manage = unavailable || row.external || row.pending || !row.installed || !row.target || (!row.session && !ai.online);
      const blocked = busy || ai.busy || !ai.online || unavailable || row.external || row.pending || !row.installed || (row.session && !row.target);
      const selected = row.session && page === sessionPage(row);
      return <Launcher key={row.provider} kind={row.provider} name={row.name} label={tr("打开 {0} 客户端", name)} active={selected}
        running={running && !!row.session} starting={ai.pending?.open?.provider === row.provider}
        missing={!row.installed} unavailable={unavailable} hint={row.target?.label || tr(manage ? "账号管理" : "打开")}
        disabled={busy || (ai.busy && !row.session)}
        onOpen={fromSidebar(() => manage ? ai.manage(row.provider) : ai.open(row))}
        onStop={row.session && row.target && !unavailable && (() => ai.stop(row))} stopDisabled={busy || ai.busy}
      >
        {profiles.length > 0 && <>
          {profiles.map(profile => {
            const same = row.session?.profileId === profile.id;
            const action = tr(same ? "回到 {0}" : row.session ? "切换至 {0}" : "打开 {0}", profile.label);
            return <button key={profile.id} title={action} aria-label={action} aria-pressed={same}
              disabled={same ? busy || unavailable : Boolean(blocked)}
              onClick={fromSidebar(() => ai.open(row, profile))}><bdi>{profile.label}</bdi></button>;
          })}
          <button onClick={fromSidebar(() => ai.manage(row.provider))}>{tr("管理账号")}</button>
        </>}
      </Launcher>;
  };
  const links = platformLinks.filter(link => platforms.includes(link.id));
  if (!links.length) return null;
  return <div className="sidebar-clients" role="group" aria-label={tr("客户端")}>
    {links.map(({id, name, url}) => {
      const row = ai.rows.find(client => client.provider === id);
      const selected = webActive === id || (id === "claude" ? desktop.active || current : row?.session && page === sessionPage(row));
      const open = id === expanded;
      const online = id === "claude" ? desktop.info?.running || live.length > 0 : row?.session && !row.unavailable;
      return <div className="platform" data-platform={id} key={id}>
        <button type="button" aria-label={tr(open ? "收起 {0}" : "展开 {0}", name)} aria-expanded={open}
          className={"sidebar-link platform-toggle" + (selected && !open ? " selected" : "")}
          onClick={() => toggle(id)}>
          <LauncherArt kind={id}/>
          <span>{name}</span>
          {online && running && <span className="client-live" title={tr("运行中")}/>}
          {open ? <ChevronDown size={15}/> : <ChevronRight size={15}/>}
        </button>
        {open && <div className="platform-entries">
          <div className={"client-line" + (webActive === id ? " selected" : "")}>
            <button type="button" className="client-launch web-launch" title={webUnsupported ? tr("此环境不支持独立平台浏览器") : url}
              aria-label={tr("打开 {0} 网页版", name)} aria-current={webActive === id ? "page" : undefined}
              disabled={busy || !ready || !webReady} onClick={fromSidebar(() => onWeb(id, url))}>
              <Globe2 size={15}/><span className="client-name">{tr("网页版")}</span>
            </button>
          </div>
          {id === "claude" ? claude : desktopEntry(id, name, row)}
        </div>}
      </div>;
    })}
  </div>;
}
