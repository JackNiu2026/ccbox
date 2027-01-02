import React, { useEffect, useRef, useState } from "react";
import { CircleAlert, ChevronRight, ChevronDown, Plus, RefreshCw, X } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { projectName } from "./workspace-state.mjs";
import { WorkspaceTabs } from "./workspace-tabs";
import { projectSessionRows, sessionKey } from "./session-order.mjs";

const SESSION_PREVIEW_LIMIT = 5;

export function TerminalSessions({
  workspace, projectGroups, tabs, sessions, sessionError, sessionRefreshing,
  onSessionRefresh, onSessionOpen, openingSession, sessionOpenError, onSessionArchive,
  onSessionPin, onSessionRename, saved, active, busy, ready, running, onSelect,
  onClose, onRename, onPin, onSessionReorder, splitDrag, onNewTerminal, terminalMenuAt, onDismiss,
}) {
  const [collapsed, setCollapsed] = useState({});
  const [allSessionsShown, setAllSessionsShown] = useState({});
  const sessionBaseline = useRef(new Map());
  // Sessions can outlive a disconnected share. Keep them reachable by their original directory.
  const known = new Set(projectGroups.flatMap(group => group.folders));
  const extra = new Set([...tabs.filter(tab => tab.kind === "terminal"), ...sessions]
    .map(item => item.workspace || "").filter(path => !known.has(path)));
  const sessionGroups = [...projectGroups, ...Array.from(extra, path => ({ workspace:path, folders:[path] }))];
  const activeFolder = tabs.find((tab) => tab.id === active)?.workspace;
  const activeWorkspace = projectGroups.find(group => group.folders.includes(activeFolder))?.workspace || activeFolder;
  useEffect(() => {
    if (activeWorkspace)
      setCollapsed((previous) => ({ ...previous, [activeWorkspace]: false }));
  }, [active, activeWorkspace]);
  return <section className="terminal-sessions" id="terminal-sessions" aria-label={tr("终端与会话")}>
        <div className="sidebar-section-heading">
          <span>{tr("终端与会话")}</span>
          <button type="button" className="icon-button" onClick={onDismiss} aria-label={tr("收起会话面板")}><X size={15}/></button>
          <button className="icon-button" aria-haspopup="menu" data-terminal-location="sessions-terminal"
            aria-label={workspace ? tr("在 {0} 新建终端", projectName(workspace, projectGroups)) : tr("新建终端")}
            title={tr("新建终端")} disabled={!running || busy}
            onClick={event => onNewTerminal(workspace, event.currentTarget)}><Plus size={15}/></button>
        </div>
        {terminalMenuAt("sessions-terminal")}
        {sessionError && (
          <div className="sidebar-session-error">
            <div role="alert">
              <div className="sidebar-session-error-heading">
                <CircleAlert size={16} aria-hidden="true" />
                <strong>{tr("会话列表暂未更新")}</strong>
              </div>
              <p>{sessionError}</p>
            </div>
            <button
              onClick={onSessionRefresh}
              disabled={sessionRefreshing || busy || !running}
              aria-busy={sessionRefreshing || undefined}
            >
              <RefreshCw size={14} aria-hidden="true" />
              {sessionRefreshing ? "正在读取…" : "重新读取会话"}
            </button>
          </div>
        )}
        {sessionGroups.map(({workspace:path, folders}) => {
          const project = projectName(path, projectGroups);
          const rows = projectSessionRows(tabs.filter(tab => tab.kind === "terminal" && folders.includes(tab.workspace || "")),
            sessions.filter(session => folders.includes(session.workspace || "")), saved, saved.sessionOrder?.[path], sessionBaseline.current);
          if (!rows.length) return null;
          const rowMetadata = { ...saved };
          for (const row of rows) rowMetadata[row.id] = { ...saved[row.id], pinned: row.sessionPinned };
          const expanded = !collapsed[path];
          const showAllSessions = Boolean(allSessionsShown[path]);
          const visibleRows = showAllSessions ? rows : rows.slice(0, SESSION_PREVIEW_LIMIT);
          const activeRow = rows.find(row => row.id === active);
          if (activeRow && !visibleRows.includes(activeRow)) visibleRows.push(activeRow);
          return (
            <section className="terminal-group" key={path} aria-label={tr("{0} 的终端", project)}>
              <button className="terminal-disclosure" title={folders.join("\n")} aria-expanded={expanded}
                onClick={() => setCollapsed(previous => ({ ...previous, [path]: expanded }))}>
                {expanded ? <ChevronDown size={14}/> : <ChevronRight size={14}/>}
                <span>{sessionGroups.length > 1 ? project : tr("会话记录")}</span>
              </button>
              <div
                className={`project-children ${expanded ? "expanded" : ""}`}
                inert={!expanded}
              >
                <div>
                  {!!rows.length && (
                    <WorkspaceTabs
                      tabs={visibleRows}
                      saved={rowMetadata}
                      openingSession={openingSession}
                      sessionOpenError={sessionOpenError}
                      active={active}
                      label={`${project} 的终端`}
                      busy={busy}
                      ready={ready}
                      onSelect={(id, ...args) => {
                        const row = rows.find(row => row.id === id);
                        if (row?.historySession) onSessionOpen(row.historySession);
                        else onSelect(id, ...args);
                      }}
                      onClose={(row, anchor) => row.historySession ? onSessionArchive(row.historySession, anchor) : onClose(row, anchor)}
                      onRename={row => row.historySession ? onSessionRename(row.historySession) : onRename(row)}
                      onPin={id => {
                        const row = rows.find(row => row.id === id);
                        if (row?.historySession) onSessionPin(row.historySession);
                        else onPin(id);
                      }}
                      onReorder={(from, to) => {
                        const targetIndex = rows.findIndex(row => row.id === to);
                        const order = rows.map(row => row.id).filter(id => id !== from);
                        order.splice(targetIndex, 0, from);
                        onSessionReorder(path, order.map(id => sessionKey(rows.find(row => row.id === id))));
                      }}
                      splitDrag={splitDrag}
                    />
                  )}
                  {(showAllSessions || rows.length > visibleRows.length) && rows.length > SESSION_PREVIEW_LIMIT && (
                    <button
                      className="project-session-toggle"
                      aria-expanded={showAllSessions}
                      onClick={() => setAllSessionsShown((previous) => ({
                        ...previous,
                        [path]: !showAllSessions,
                      }))}
                    >
                      {showAllSessions ? "收起显示" : "展开显示"}
                    </button>
                  )}

                </div>
              </div>
            </section>
          );
        })}
  </section>;
}
