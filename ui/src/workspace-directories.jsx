import React, { useState } from "react";
import { ExternalLink, Folder, FolderOpen, MoreHorizontal, Pin, Plus, RefreshCw, SquareTerminal } from "lucide-react";
import { translate as tr } from "./message-catalog.mjs";
import { isClientProject, projectName } from "./workspace-state.mjs";

export function WorkspaceDirectories({
  workspace, projectGroups, busy, running, ready, canManageProjects, editorAvailable,
  onProjectRefresh, projectRefreshing, onOpenProject, onEditProject, onProjectRename,
  onProjectPin, onProjectSelect, onNewTerminal, terminalMenuAt, onEditor,
}) {
  const [collapsed, setCollapsed] = useState({});
  return <section className="workspace-directories" aria-label={tr("工作目录")}>
        <div className="sidebar-section-heading">
          <span>{tr("工作目录")}</span>
          <span className="sidebar-section-actions">
            {onProjectRefresh && (
              <button
                className="icon-button"
                onClick={onProjectRefresh}
                aria-label={tr("刷新项目文件")}
                title={tr("刷新项目文件：让环境立即看到在本机上所做的改动")}
                disabled={busy || !running || projectRefreshing}
              >
                <RefreshCw size={14} className={projectRefreshing ? "spin" : undefined} />
              </button>
            )}
            <button
              className="icon-button"
              onClick={() => onOpenProject()}
              aria-label={tr(running ? "添加项目" : "管理项目")}
              title={tr(running ? "添加项目" : "管理项目")}
              disabled={!canManageProjects}
            >
              <Plus size={15} />
            </button>
          </span>
        </div>
        {projectGroups.map(group => {
          const path = group.workspace;
          const folders = group.folders;
          const project = projectName(path, projectGroups);
          const expanded = !collapsed[path];
          return (
            <section
              className="sidebar-project"
              key={path}
              aria-label={`项目 ${project}`}
            >
              <div
                className={`project-heading ${folders.includes(workspace) ? "current-project" : ""}`}
              >
                <button
                  className="project-disclosure"
                  title={folders.join("\n")}
                  aria-expanded={expanded}
                  onClick={() => {
                    setCollapsed((previous) => ({
                      ...previous,
                      [path]: expanded,
                    }));
                    onProjectSelect(path);
                  }}
                >
                  {expanded ? <FolderOpen size={16} /> : <Folder size={16} />}
                  <span>{project}</span>
                  {group?.pinned && <Pin size={12} aria-label={tr("已置顶")} />}
                </button>
                <button
                  className="icon-button"
                  aria-label={`在 ${project} 新建终端`}
                  title={tr("新建终端")}
                  aria-haspopup="menu"
                  data-terminal-location={"directory-" + path}
                  disabled={!running || busy}
                  onClick={(event) => {
                    setCollapsed((previous) => ({
                      ...previous,
                      [path]: false,
                    }));
                    onNewTerminal(path, event.currentTarget);
                  }}
                >
                  <SquareTerminal size={15} />
                </button>
                <details className="project-actions"
                  onBlur={event => {
                    if (!event.currentTarget.contains(event.relatedTarget)) event.currentTarget.open = false;
                  }}
                  onKeyDown={event => {
                    if (event.key !== "Escape" || !event.currentTarget.open) return;
                    event.stopPropagation();
                    event.currentTarget.open = false;
                    event.currentTarget.querySelector("summary")?.focus();
                  }}>
                  <summary className="icon-button" aria-label={`${project} · ${tr("项目操作")}`} title={tr("项目操作")}>
                    <MoreHorizontal size={16} aria-hidden="true" />
                  </summary>
                  <div className="menu project-actions-list" onClick={event => {
                    if (!event.target.closest("button")) return;
                    const details = event.currentTarget.parentElement;
                    details.open = false;
                    details.querySelector("summary")?.focus();
                  }}>
                    <button type="button" disabled={!ready || busy || !editorAvailable} onClick={() => onEditor(path)}>
                      <ExternalLink size={15} />{tr("打开编辑器")}
                    </button>
                    {!isClientProject(path) && <>
                      <button type="button" disabled={busy} onClick={() => onProjectRename(path, project)}>{tr("重命名项目")}</button>
                      <button type="button" disabled={busy} onClick={() => onProjectPin(path, !group?.pinned)}>
                        {group?.pinned ? tr("取消置顶项目") : tr("置顶项目")}
                      </button>
                      <button type="button" disabled={!ready || busy} onClick={() => onEditProject(path)}>{tr("编辑项目")}</button>
                    </>}
                  </div>
                </details>
              </div>
              {terminalMenuAt("directory-" + path)}
              {expanded && folders.length > 1 && <div className="sidebar-project-folders" aria-label={`${project} 的文件夹`}>
                {folders.map((folder, index) => <button key={folder} title={folder} disabled={!ready || busy || !editorAvailable} onClick={() => onEditor(folder)} aria-label={`打开文件夹 ${projectName(folder)} 的编辑器`}><Folder size={13} /><span>{projectName(folder)}</span>{index === 0 && <small>{tr("默认")}</small>}</button>)}
              </div>}
            </section>
          );
        })}
  </section>;
}
