import React, { useEffect, useRef, useState } from "react";
import { Archive, ArrowLeft, ArrowRight, ChevronRight, FolderOpen,
  Globe2, Cookie, History, Settings, Puzzle, ScanEye, Maximize2, MoreHorizontal, PanelLeftOpen, Plus, RefreshCw, X } from "lucide-react";
import { platformLinks, webPlatform } from "./client-view-state.mjs";
import { LauncherArt } from "./launcher-art";
import { WorkspaceTabs } from "./workspace-tabs";
import { BrowserFavorites } from "./browser-favorites";
import { BrowserDownloads } from "./browser-downloads";
import { TranslationShortcut } from "./translation-shortcut";
import { BrowserCookies } from "./browser-cookies";
import { BrowserAddressBar, BrowserHistoryDialog } from "./browser-history";
import { translate as tr } from "./message-catalog.mjs";
import { tabName } from "./workspace-state.mjs";
import { shortcut } from "./platform.mjs";
import logo from "./logo.svg";

export const ExpandSidebar = ({ onClick }) => <button className="icon-button sidebar-expand"
  aria-label="展开侧栏" onClick={onClick}>
  <img className="sidebar-expand-logo" src={logo} alt="" />
  <PanelLeftOpen className="sidebar-expand-icon" size={18} />
</button>;

export const ExpandPane = ({ onClick }) => <button className="icon-button expand-pane"
  aria-label="退出分屏" title="在整个工作区显示此页" onClick={onClick}><Maximize2 size={14} /></button>;

export function TerminalHeader({ tab, contentWorkspace, project, metadata, terminalDetail, terminalDetailHint,
  onHome, busy, onClose, sidebarButton, exitButton, location, triggerRef, menu }) {
  const archive = tab?.cli_session_id && !tab.closed;
  return <header className="chrome terminal-chrome">
    <div className="content-heading">
      {sidebarButton}
      <div className="content-breadcrumb">
        <button
          onClick={onHome}
          title={contentWorkspace}
          data-terminal-location={location}
          ref={triggerRef}
        >
          <FolderOpen size={15} />
          <span>{project}</span>
        </button>
        {tab && (
          <>
            <ChevronRight size={13} />
            <span className="current-title" title={tabName(tab, metadata, project)}>
              {tabName(tab, metadata, project)}
            </span>
            {terminalDetail && <span className="terminal-detail" title={terminalDetailHint}>{terminalDetail}</span>}
          </>
        )}
      </div>
      <div className="heading-actions">
        {tab && (
          <button
            className="icon-button"
            aria-label={archive ? "归档当前会话" : "关闭当前标签"}
            title={shortcut(archive ? "归档当前会话 ⌘W" : "关闭当前标签 ⌘W")}
            onClick={onClose}
            disabled={busy}
          >
            {archive ? <Archive size={16} /> : <X size={16} />}
          </button>
        )}
        {exitButton}
      </div>
    </div>
    {menu}
    {busy && <div className="progress-line" />}
  </header>;
}

// The selected title is primary; tab actions and the add button use the existing
// muted/hover tokens, 8px spacing and browser-tab typography in either layout.
export function BrowserTabRail({ tabs, metadata, active, ready, busy, splitDrag, sidebarButton,
  onSelect, onClose, onRename, onPin, onReorder, onNew }) {
  return <aside className="chrome browser-tab-rail" aria-label="竖排标签栏">
    <div className="browser-tab-rail-heading">
      {sidebarButton}<strong>标签页</strong>
      <button className="icon-button browser-new-tab" aria-label="新建网页" title={shortcut("新建网页 ⌘T")}
        disabled={!ready || busy} onClick={onNew}><Plus size={17} /></button>
    </div>
    <WorkspaceTabs tabs={tabs} saved={metadata} active={active} label="浏览器标签页" vertical
      ready={ready} busy={busy} splitDrag={splitDrag} onSelect={onSelect} onClose={onClose}
      onRename={onRename} onPin={onPin} onReorder={onReorder} />
  </aside>;
}

export function BrowserHeader({ tab, accountLabel, tabs, metadata, ready, busy, focused, compact, triggerRef, vertical, localHistory,
  sidebarButton, exitButton, splitDrag, onSelect, onClose, onRename, onPin, onReorder, onNew,
  location, menu, back, forward, action, onNavigate, onOpen, onNewPrivate, onNewRegular, onCloseBrowser, onSettings, onReload, downloads, onStatus, onConfirm, onEditor, onRecover, recoveringEditor }) {
  const [toolsOpen, setToolsOpen] = useState(false);
  const [cookiesOpen, setCookiesOpen] = useState(false);
  const [historyTab, setHistoryTab] = useState("");
  const toolsTrigger = useRef(), toolsMenu = useRef();
  const platform = platformLinks.find(link => link.id === webPlatform(tab));
  const historyEnabled = !platform && localHistory && ready && !tab.incognito && !tab.login && tab.kind === "web";
  useEffect(() => { setToolsOpen(false); setCookiesOpen(false); setHistoryTab(""); }, [tab.id, historyEnabled]);
  useEffect(() => {
    if (!toolsOpen) return;
    toolsMenu.current?.querySelector('[role="menuitem"]:not(:disabled)')?.focus();
    const dismiss = event => {
      if (!toolsMenu.current?.contains(event.target) && !toolsTrigger.current?.contains(event.target)) setToolsOpen(false);
    };
    document.addEventListener("pointerdown", dismiss);
    return () => document.removeEventListener("pointerdown", dismiss);
  }, [toolsOpen]);
  const menuKey = event => {
    if (event.key === "Tab") {
      setTimeout(() => {
        if (!toolsMenu.current?.contains(document.activeElement) && document.activeElement !== toolsTrigger.current) setToolsOpen(false);
      }, 0);
      return;
    }
    if (event.key === "Escape") {
      event.preventDefault(); event.stopPropagation(); setToolsOpen(false); toolsTrigger.current?.focus();
      return;
    }
    if (event.target.getAttribute("role") !== "menuitem") return;
    const items = [...toolsMenu.current.querySelectorAll('[role="menuitem"]:not(:disabled)')];
    const index = items.indexOf(event.target);
    const next = event.key === "ArrowDown" ? (index + 1) % items.length :
      event.key === "ArrowUp" ? (index - 1 + items.length) % items.length :
      event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 : -1;
    if (next >= 0) { event.preventDefault(); items[next].focus(); }
  };
  const closeButton = onCloseBrowser && <button className="icon-button browser-close" aria-label="关闭浏览器"
    title="关闭浏览器并返回之前的页面" onClick={onCloseBrowser}><X size={16} /></button>;
  return <header className={`chrome browser-chrome ${compact ? "split-chrome" : ""}`} data-browser-tab={tab.id}>
    {!vertical && <div className="browser-tab-bar">
      {sidebarButton}
      <WorkspaceTabs
        tabs={tabs}
        saved={metadata}
        active={tab.id}
        label="浏览器标签页"
        horizontal
        busy={busy}
        ready={ready}
        onSelect={onSelect}
        onClose={onClose}
        onRename={onRename}
        onPin={onPin}
        splitDrag={splitDrag}
        onReorder={onReorder}
      />
      <button
        className="icon-button browser-new-tab"
        ref={triggerRef}
        data-terminal-location={location}
        aria-label="新建网页"
        title={shortcut("新建网页 ⌘T")}
        disabled={!ready || busy}
        onClick={onNew}
      >
        <Plus size={17} />
      </button>
      {(exitButton || closeButton) && <div className="browser-window-actions">{exitButton}{closeButton}</div>}
    </div>}
    <div className="navigation-row">
      <div className="nav-actions">
        <button
          className="icon-button"
          aria-label="后退"
          disabled={!ready || !back}
          onClick={() =>
            action("/browser/back", { id: tab.id })
          }
        >
          <ArrowLeft size={17} />
        </button>
        <button
          className="icon-button"
          aria-label="前进"
          disabled={!ready || !forward}
          onClick={() =>
            action("/browser/forward", { id: tab.id })
          }
        >
          <ArrowRight size={17} />
        </button>
        <button
          className="icon-button"
          aria-label="重新加载网页"
          disabled={!ready}
          onClick={onReload || (() => action("/browser/reload", { id: tab.id }))}
        >
          <RefreshCw size={15} />
        </button>
      </div>
      {platform && <span className="browser-user" title={tr("{0} 独立浏览器用户", platform.name) + (accountLabel ? " · " + accountLabel : "")}>
        <LauncherArt kind={platform.id}/><bdi>{accountLabel || platform.name}</bdi>
      </span>}
      <BrowserAddressBar key={tab.id} tab={tab} ready={ready} historyEnabled={historyEnabled} onNavigate={onNavigate} />
      <TranslationShortcut tab={tab} />
      <BrowserFavorites current={tab} shortcuts={focused} ready={ready && !busy} onOpen={onOpen} />
      <BrowserDownloads downloads={downloads} ready={ready && !busy} onStatus={onStatus} onConfirm={onConfirm} />
      <button className="icon-button browser-more-trigger" aria-label="浏览器菜单" title="浏览器菜单"
        ref={toolsTrigger} aria-haspopup="menu"
        aria-expanded={toolsOpen} aria-controls={`browser-menu-${tab.id}`}
        onKeyDown={event => {
          if (event.key === "ArrowDown") {
            event.preventDefault(); setToolsOpen(true);
            if (toolsOpen) toolsMenu.current?.querySelector('[role="menuitem"]:not(:disabled)')?.focus();
          }
        }}
        onClick={() => { setCookiesOpen(false); setToolsOpen(!toolsOpen); }}><MoreHorizontal size={17} /></button>
      {vertical && exitButton}
      {vertical && closeButton}
    <div className="browser-more-menu" hidden={!toolsOpen} ref={toolsMenu}
      id={`browser-menu-${tab.id}`} role="menu" aria-label="浏览器菜单" onKeyDown={menuKey}
      onClick={event => {
        const item = event.target.closest('[role="menuitem"]');
        if (item) { setToolsOpen(false); toolsTrigger.current?.focus(); }
      }}>
      <div className="browser-more-actions">
        <button className="browser-menu-item" role="menuitem" disabled={!ready || busy} onClick={onNewPrivate}><ScanEye size={16} />新建无痕标签</button>
        {tab.incognito && <button className="browser-menu-item" role="menuitem" disabled={!ready || busy} onClick={onNewRegular}><Globe2 size={16} />新建普通标签</button>}
        {!tab.login && tab.kind !== "browser-settings" && <button className="browser-menu-item" role="menuitem" disabled={!ready || busy} onClick={() => setCookiesOpen(true)}><Cookie size={16} />管理 Cookie</button>}
        {historyEnabled && <button className="browser-menu-item" role="menuitem" disabled={busy} onClick={() => setHistoryTab(tab.id)}>
          <History size={16} />{tr("浏览历史")}
        </button>}
        <button className="browser-menu-item" role="menuitem" disabled={!ready || busy} onClick={() => onSettings('extensions')}><Puzzle size={16} />扩展</button>
        <BrowserDownloads menu anchorRef={toolsTrigger} downloads={downloads} ready={ready && !busy} onStatus={onStatus} onConfirm={onConfirm} />
        {tab.kind === "editor" && <button className="browser-menu-item" role="menuitem" aria-label="恢复编辑器" title="单独重启编辑器"
          disabled={!ready || busy || recoveringEditor} onClick={onRecover}>
          <RefreshCw size={16} className={recoveringEditor ? "spin" : ""} /><span>恢复编辑器</span>
        </button>}
      </div>
      <div className="browser-settings-menu-row"><button className="browser-menu-item" role="menuitem" disabled={!ready || busy} onClick={() => onSettings('general')}><Settings size={16} />设置</button></div>
    </div>
    </div>
    {cookiesOpen && <BrowserCookies key={`${tab.id}:${tab.url}`} tab={tab} onClose={() => { setCookiesOpen(false); toolsTrigger.current?.focus(); }} />}
    {historyEnabled && historyTab === tab.id && <BrowserHistoryDialog tabID={tab.id} onNavigate={onNavigate}
      onClose={() => { setHistoryTab(""); toolsTrigger.current?.focus(); }} />}
    {tab.incognito && <p className="browser-private-note">无痕会话 · 关闭全部无痕标签后清理网站数据；下载和主动保存的收藏会保留。</p>}
    {menu}
    {busy && <div className="progress-line" />}
  </header>;
}
