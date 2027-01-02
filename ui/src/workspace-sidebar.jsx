import { translate as tr } from "./message-catalog.mjs";
import { shortcut } from "./platform.mjs";
import React from "react";
import {
  FolderLock,
  Globe2,
  Home,
  LayoutGrid,
  Route,
  Network,
  PanelLeftClose,
  Settings,
  UsersRound,
  Store,
} from "lucide-react";
import logo from "./logo.svg";
import { AccountIdentity } from "./account";
import { GuestSystemIcon } from "./guest-system-icon";
import { webPlatform } from "./client-view-state.mjs";
import { SidebarClients } from "./sidebar-clients";

export function WorkspaceSidebar({
  guestSystem,
  tabs,
  active,
  home,
  busy,
  ready,
  running,
  onHome,
  browserAvailable = true,
  canManageProjects,
  onSelect,
  onBrowser,
  page,
  onPage,
  clients,
  fileSharesAvailable,
  storeAvailable,
  desktopOpen,
  onSettings,
  onAccountStatus,
  onCollapse,
  installing,
  updateAction,
}) {
  const nav = (id, extra = "") => ({
    className: "sidebar-link" + extra + (page === id ? " selected" : ""),
    "aria-current": page === id ? "page" : undefined,
    onClick: () => onPage(id),
  });
  const browserActive = !page && !desktopOpen && !home && tabs.some(tab => tab.id === active && tab.kind !== "terminal" && !clients.platforms.includes(webPlatform(tab)));
  return (
    <aside className="workspace-sidebar" aria-label={tr("工作台侧栏")} hidden={page === "settings"}>
      <div className="sidebar-top">
        <span className="sidebar-brand">
          <img className="brand-logo" src={logo} alt="" />
          CCBox
                <GuestSystemIcon system={guestSystem} />
        </span>
        <button
          className="icon-button"
          onClick={onCollapse}
          aria-label={tr("收起侧栏")}
          title={tr("收起侧栏")}
        >
          <PanelLeftClose size={17} />
        </button>
      </div>
      <div className="sidebar-scroll">
      <nav className="sidebar-navigation" aria-label={tr("主导航")}>
        <button className={`sidebar-link ${home ? "selected" : ""}`} onClick={onHome}
          aria-current={home ? "page" : undefined}>
          <Home size={17} />{tr("工作台")}</button>
        <button {...nav("lines")}>
          <Route size={17} />{tr("线路")}</button>
        <button {...nav("platforms")}>
          <LayoutGrid size={17} />{tr("平台管理")}</button>
        <button {...nav("claude-accounts")}>
          <UsersRound size={17} />{tr("账号管理")}</button>
        {storeAvailable && <button {...nav("store")}><Store size={17} />{tr("产品订购")}</button>}
        {!installing && fileSharesAvailable && <button {...nav("shares")} disabled={!canManageProjects}>
          <FolderLock size={17} />{tr("共享文件")}</button>}
        {!installing && <>
        <button {...nav("connections", " connection-tools-link")}><Network size={17} />{tr("连接工具")}</button>
        <button className={`sidebar-link ${browserActive ? "selected" : ""}`}
          aria-current={browserActive ? "page" : undefined}
          onClick={onBrowser} disabled={!ready || busy || !browserAvailable}
          aria-label={tr("打开浏览器")} title={tr("打开浏览器")}>
          <Globe2 size={17} />{tr("浏览器")}
        </button>
        </>}
      </nav>
      {!installing && <>
        <SidebarClients {...clients} page={page} tabs={tabs} onSelect={onSelect}
          active={page || home || desktopOpen ? "" : active} busy={busy} ready={ready} running={running}/>
      </>}</div>
      <div className="sidebar-bottom">
        <div className="sidebar-footer-actions">
          <AccountIdentity onStatus={onAccountStatus} />
          <button className="icon-button" aria-current={page === "settings" ? "page" : undefined} aria-label={tr("设置")} title={shortcut("设置 ⌘,")} onClick={() => onSettings("keyboard")}><Settings size={17} /></button>
          {updateAction}
        </div>
      </div>
    </aside>
  );
}
