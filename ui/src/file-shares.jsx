import React, { useEffect, useRef, useState } from "react";
import { Copy, Folder, FolderPlus, Folders, Pause, PencilLine, Play, Plus, RefreshCw, Search, SquareTerminal, Trash2 } from "lucide-react";
import { api, native, nativeAvailable } from "./api";
import { InlineSelect } from "./inline-select";
import { Modal } from "./modal";
import { MacOSProjectApproval } from "./macos-project-approval";
import { translate as tr } from "./message-catalog.mjs";
import "./file-shares.css";

const endpoint = "/projects/shares";
const writeWarning = "虚拟机可以修改和删除此文件夹中的本机文件。";

function Permission({ value, onChange, disabled, path, adding }) {
  return <InlineSelect value={value} onValueChange={onChange} disabled={disabled}
    aria-label={tr("共享权限") + (path ? " " + path : "")}>
    <option value="read">{tr("只读")}</option>
    <option value="write">{tr("读写")}</option>
    {!adding && <option value="off">{tr("禁止访问")}</option>}
  </InlineSelect>;
}

function AddFolder({ canExpire, busy, onSave, onClose, error }) {
  const [path, setPath] = useState("");
  const [mode, setMode] = useState("read");
  const [temporary, setTemporary] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const [pickerError, setPickerError] = useState("");
  async function choose() {
    setChoosing(true);
    setPickerError("");
    try {
      const folder = await native("chooseFolder");
      if (folder) setPath(folder);
    } catch { setPickerError(tr("未能选择文件夹，请直接填写路径。")); }
    finally { setChoosing(false); }
  }
  const locked = busy || choosing;
  return <Modal title={tr("添加共享文件夹")} onClose={locked ? undefined : onClose} footer={<>
    <button disabled={locked} onClick={onClose}>{tr("取消")}</button>
    <button className="primary" form="share-folder" disabled={locked || !path.trim() || (temporary && !canExpire)}>{tr("添加共享")}</button>
  </>}>
    <form className="modal-body project-form share-form" id="share-folder" onSubmit={event => {
      event.preventDefault();
      onSave({ action: "add", path: path.trim(), mode, temporary });
    }}>
      <label htmlFor="share-path">{tr("本机文件夹")}</label>
      <div className="folder-input">
        <input id="share-path" value={path} onChange={event => setPath(event.target.value)} disabled={locked}
          autoComplete="off" spellCheck="false" placeholder={tr("输入完整路径")} />
        {nativeAvailable() && <button type="button" onClick={choose} disabled={locked}>{tr("选择文件夹…")}</button>}
      </div>
      <div className="share-choices">
        <Permission value={mode} onChange={setMode} disabled={locked} adding />
        <label><input type="checkbox" checked={temporary} disabled={locked || (!canExpire && !temporary)}
          onChange={event => setTemporary(event.target.checked)} />{tr("仅本次运行，停止环境后失效")}</label>
      </div>
      <p className="field-help">{tr(mode === "write" ? writeWarning : "虚拟机可以读取文件，不能修改本机原件。")}</p>
      {(pickerError || error) && <p role="alert">{pickerError || error}</p>}
    </form>
  </Modal>;
}

export function FileShares({ status, groups, disabled, dialogOpen, onProject, canManage, onCode, onConfirm, onSettings }) {
  const [plan, setPlan] = useState(null);
  const [filter, setFilter] = useState("all");
  const [search, setSearch] = useState("");
  const [adding, setAdding] = useState(false);
  const [pending, setPending] = useState(null);
  const [error, setError] = useState("");
  const [working, setWorking] = useState(false);
  const [copied, setCopied] = useState("");
  const [revision, setRevision] = useState(0);
  const generation = useRef(0);
  const signature = JSON.stringify([groups, status.project_errors]);
  const ready = status.ready;
  const busy = working || disabled;
  useEffect(() => {
    if (dialogOpen || working) return;
    const request = ++generation.current;
    api(endpoint).then(result => {
      if (request === generation.current) setPlan(result);
    }).catch(e => { if (request === generation.current) setError(e.message); });
    return () => { generation.current++; };
  }, [revision, signature, dialogOpen, ready, working]);

  async function change(input) {
    if (busy) return;
    generation.current++;
    setWorking(true);
    setError("");
    try {
      const result = await api(endpoint, input);
      setPlan(result);
      setAdding(false);
      if (input.action === "add") { setSearch(""); setFilter("folders"); }
      if (input.action === "retry") {
        const item = result.folders.find(f => f.path === input.path);
        setPending(item?.approval ? { workspace: item.path, grant: item.approval } : null);
      }
    } catch (e) {
      if (pending) throw e;
      setError(e.message);
    } finally { setWorking(false); }
  }

  async function setMode(path, mode) {
    if (mode === "write" && !await onConfirm({ title: tr("允许读写本机文件？"), body: path + "\n" + tr(writeWarning), confirm: tr("允许读写") })) return;
    await change({ action: "mode", path, mode });
  }

  async function remove(path) {
    if (await onConfirm({ title: tr("移除共享文件夹？"), body: path + "\n" + tr("仅解除共享，本机文件会保留。"), confirm: tr("移除共享") })) {
      await change({ action: "remove", path });
    }
  }

  const all = plan?.folders.filter(f => !f.internal) || [];
  const paused = plan?.paused;
  const query = search.trim().toLowerCase();
  const matches = (f, name = "") => (name + " " + f.path).toLowerCase().includes(query);
  const projects = all.filter(f => f.project);
  const folders = all.filter(f => !f.project);
  const byPath = new Map(projects.map(f => [f.path, f]));
  const sections = groups.map(group => ({
    ...group, rows: group.folders.map(path => byPath.get(path)).filter(f => f && matches(f, group.name)),
  })).filter(group => group.rows.length && filter !== "folders");
  const ordinary = folders.filter(f => filter !== "projects" && matches(f));
  const locked = busy || !plan;
  const connected = all.filter(f => f.connected).length;

  function row(f, primary = false) {
    const active = !paused && f.mode !== "off";
    const retry = ready && active && !f.connected;
    const state = f.mode === "off" ? "已禁止" : paused ? "已暂停" : !ready ? "待启动" :
      f.connected ? "已连接" : f.approval ? "需要授权" : "未连接";
    return <div className="share-row" key={f.path}>
      <div className="share-path">
        <span title={f.path}>{f.path}</span>
        {primary && <small>{tr("默认")}</small>}{f.temporary && <small>{tr("临时")}</small>}
      </div>
      <div className="share-row-tools">
        <span className="share-state" data-live={f.connected}>{tr(state)}</span>
        {retry && <button disabled={busy} onClick={() => change({ action: "retry", path: f.path })}>{tr(f.approval ? "授权" : "重试")}</button>}
        <Permission value={f.mode} path={f.path} disabled={busy} onChange={mode => setMode(f.path, mode)} />
        {!f.project && <button className="icon-button" title={tr("移除共享")} aria-label={tr("移除共享") + " " + f.path}
          disabled={busy} onClick={() => remove(f.path)}><Trash2 size={15}/></button>}
      </div>
      {f.guest_path && <button className="share-guest" title={tr("复制虚拟机路径")} onClick={async () => {
        try { await navigator.clipboard.writeText(f.guest_path); setCopied(f.path); }
        catch { setError(tr("复制失败，请手动复制路径。")); }
      }}><Copy size={12}/>{copied === f.path ? tr("已复制") + " · " : ""}{f.guest_path}</button>}
      {active && f.problem && <p role="alert">{f.problem}</p>}
    </div>;
  }

  return <section className="file-shares">
    <div className="share-toolbar">
      <div className="share-summary">
        <strong>{tr(paused ? "共享已暂停" : ready ? "已连接 {0} / {1} 个文件夹" : status.vm_running ? "环境尚未就绪" : "环境已停止", connected, all.length)}</strong>
        <span>{tr(paused ? "恢复后按原权限连接，禁止访问的目录保持关闭。" : ready ? "读写目录中的改动会直接写入本机。" : "可调整共享权限，启动环境后生效。")}</span>
      </div>
      <div className="share-actions">
        <button className="icon-button" title={tr("刷新")} aria-label={tr("刷新")} disabled={busy}
          onClick={() => { setError(""); setRevision(n => n + 1); }}><RefreshCw size={15}/></button>
        <button disabled={locked || (!paused && !all.length)} onClick={async () => {
          if (!paused && !await onConfirm({ title: tr("暂停全部共享？"), body: tr("请先保存工作。所有项目和普通文件夹将断开，原有权限会保留。"), confirm: tr("暂停共享") })) return;
          await change({ action: paused ? "resume" : "pause" });
        }}>{paused ? <Play size={15}/> : <Pause size={15}/>}{tr(paused ? "恢复共享" : "暂停共享")}</button>
        <button disabled={locked || !canManage || !ready || paused} onClick={() => onProject({ create: true })}><Plus size={16}/>{tr("创建项目")}</button>
        <button className="primary" disabled={locked} onClick={() => { setError(""); setAdding(true); }}><FolderPlus size={16}/>{tr("添加共享文件夹")}</button>
      </div>
    </div>
    <div className="share-filters">
      <div role="group" aria-label={tr("共享范围")}>
        {[[ "all", "全部", all ], [ "projects", "项目文件夹", projects ], [ "folders", "普通文件夹", folders ]].map(([id, title, items]) =>
          <button key={id} aria-pressed={filter === id} onClick={() => setFilter(id)}>{tr(title)} <span>{items.length}</span></button>)}
      </div>
      <label><Search size={15}/><input type="search" aria-label={tr("搜索项目或路径")} placeholder={tr("搜索项目或路径")}
        value={search} onChange={e => setSearch(e.target.value)} /></label>
    </div>
    {!adding && error && <p role="alert">{error}</p>}
    {sections.map(({ name, workspace, rows }) => <section className="share-section" key={workspace}>
      <header>
        <h3><Folders size={17}/>{name}</h3>
        {onCode && <button disabled={locked || !ready || paused || byPath.get(workspace)?.mode === "off"}
          onClick={() => onCode(workspace)}><SquareTerminal size={15}/>Claude Code</button>}
        <button disabled={locked || !canManage || !ready || paused} onClick={() => onProject({ path: workspace, editOnly: true })}>
          <PencilLine size={14}/>{tr("编辑项目")}</button>
        <button className="icon-button" disabled={locked || !canManage} title={tr("移除项目")} aria-label={tr("移除项目") + " " + name}
          onClick={() => onProject({ path: workspace, removeOnly: true })}><Trash2 size={15}/></button>
      </header>
      {rows.map(f => row(f, f.path === workspace))}
    </section>)}
    {ordinary.length > 0 && <section className="share-section">
      <header><h3><Folder size={17}/>{tr("普通文件夹")}</h3></header>
      {ordinary.map(f => row(f))}
    </section>}
    {!error && !sections.length && !ordinary.length && <p className="share-empty">{tr(!plan ? "正在读取…" :
      query ? "没有匹配的项目或文件夹" : "暂无共享目录。添加文件夹后，可在这里管理访问权限。")}</p>}
    {adding && <AddFolder busy={busy} canExpire={ready && !paused} error={error} onSave={change}
      onClose={() => { setError(""); setAdding(false); }} />}
    {pending && <MacOSProjectApproval pending={pending} onSettings={onSettings} onClose={() => { setPending(null); setRevision(n => n + 1); }}
      onCheck={() => change({ action: "retry", path: pending.workspace })} />}
  </section>;
}
