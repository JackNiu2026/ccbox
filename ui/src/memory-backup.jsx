import React, { useEffect, useRef, useState } from "react";
import { Archive, BookOpen, FileUp, FolderOpen, MessagesSquare, RefreshCw } from "lucide-react";
import { InlineSelect } from "./inline-select";
import { api, native, uploadFile, writeClipboard } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import { conversationText } from "./memory-backup.mjs";
import "./memory-backup.css";

const kinds = { note: "项目笔记", session: "本机对话", web: "网页端记忆" };
const date = ms => new Date(ms).toLocaleString();
const title = e => e.kind === "web" ? tr(kinds.web) : e.name;
const source = e => e.kind === "web" ? tr("手动导入") :
  [e.account === "default" ? tr("默认配置") : e.account.slice(0, 8), e.project].join(" · ");

function MemorySettings({ index, pending, configure, choose }) {
  const opt = index.options;
  const [unit, setUnit] = useState(opt.minutes % 60 ? "1" : "60");
  const [value, setValue] = useState(String(opt.minutes / Number(unit)));
  const minutes = Number(value) * Number(unit);
  const valid = Number.isInteger(Number(value)) && minutes >= 1 && minutes <= 10080;
  return <>
    <div className="memory-plan">
      <label className="toggle-row">
        <span><strong>{tr("定时备份 Claude Code")}</strong>
          <small>{tr("环境运行且已解锁时按间隔检查，关闭窗口时也会补存。")}</small></span>
        <input type="checkbox" role="switch" checked={opt.enabled} disabled={pending}
          onChange={e => configure({ enabled: e.target.checked })} />
      </label>
      <div className="memory-interval">
        <span>{tr("备份间隔")}</span>
        <input type="number" min={1} max={10080 / Number(unit)} step={1} value={value}
          aria-label={tr("备份间隔")} disabled={pending || !opt.enabled}
          onChange={e => setValue(e.target.value)} onKeyDown={e => {
            if (e.key === "Enter" && valid && minutes !== opt.minutes) {
              e.preventDefault();
              configure({ minutes });
            }
          }} />
        <InlineSelect value={unit} onValueChange={setUnit} aria-label={tr("时间单位")} disabled={pending || !opt.enabled}>
          <option value="60">{tr("小时")}</option>
          <option value="1">{tr("分钟")}</option>
        </InlineSelect>
        <button type="button" disabled={pending || !opt.enabled || !valid || minutes === opt.minutes}
          onClick={() => configure({ minutes })}>{tr("保存间隔")}</button>
      </div>
      {!valid && opt.enabled && <p role="alert">{tr("请输入整数，间隔范围为 1 分钟到 7 天。")}</p>}
    </div>
    <label className="toggle-row">
      <span><strong>{tr("关闭首页总开关时备份")}</strong>
        <small>{tr("暂停联网后立即备份，无需等待下次定时检查。")}</small></span>
      <input type="checkbox" role="switch" checked={opt.on_pause} disabled={pending}
        onChange={e => configure({ on_pause: e.target.checked })} />
    </label>
    <div className="memory-location">
      <div className="memory-tools">
        <strong>{tr("备份位置")}</strong>
        <button type="button" aria-pressed={opt.location === "guest"} disabled={pending}
          onClick={() => configure({ location: "guest", directory: "" })}>{tr("虚拟机内")}</button>
        <button type="button" aria-pressed={opt.location === "host"} disabled={pending} onClick={choose}>
          <FolderOpen size={15}/>{tr("选择本机文件夹")}</button>
        {index.has_legacy && <button type="button" aria-pressed={opt.location === "legacy"} disabled={pending}
          onClick={() => configure({ location: "legacy", directory: "" })}>{tr("原备份目录")}</button>}
      </div>
      <code dir="auto">{index.folder || opt.directory}</code>
      <p className="field-help">{tr("切换位置不会移动旧备份。切回原目录即可查看。虚拟机内的备份仅在环境启动后可用。")}</p>
    </div>
  </>;
}

export function MemoryBackup({ ready, onConfirm }) {
  const [index, setIndex] = useState(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [filter, setFilter] = useState("note");
  const [limit, setLimit] = useState(15);
  const [preview, setPreview] = useState(null);
  const [raw, setRaw] = useState(false);
  const [paste, setPaste] = useState("");
  const picker = useRef(null);
  const request = useRef(0);
  const refresh = async () => {
    const seq = ++request.current;
    const data = await api("/memory");
    if (request.current === seq) setIndex(data);
    return data;
  };
  useEffect(() => {
    const abort = new AbortController();
    const seq = ++request.current;
    api("/memory", undefined, "GET", {}, { signal: abort.signal })
      .then(data => { if (seq === request.current) setIndex(data); })
      .catch(e => { if (!abort.signal.aborted) setError(e.message); });
    return () => abort.abort();
  }, [ready]);
  const run = async task => {
    setPending(true);
    setError("");
    setNotice("");
    try { await task(); }
    catch (e) { setError(e.message); }
    finally { setPending(false); }
  };
  const backup = async () => {
    try { await api("/memory", { action: "backup" }); }
    finally { await refresh(); }
  };
  const saveOptions = async changes => {
    await api("/memory", { action: "configure", options: { ...index.options, ...changes } });
    const updated = await refresh();
    if (changes.enabled && ready && !updated.unavailable) await backup();
  };
  const configure = changes => run(() => saveOptions(changes));
  const choose = () => run(async () => {
    const directory = await native("chooseFolder", { purpose: "memoryBackup" });
    if (directory) await saveOptions({ location: "host", directory });
  });
  const importWeb = file => run(async () => {
    if (file.size > 32 * 1024 * 1024) throw new Error(tr("请选择不超过 32 MiB 的文件"));
    await uploadFile("/memory", file);
    setPaste("");
    await refresh();
    setNotice(tr("已保存到所选位置，相同内容只保留一份。"));
  });
  const open = entry => run(async () => {
    const { text } = await api("/memory", { action: "open", id: entry.id });
    const readable = entry.kind === "session" ? conversationText(text, tr("用户"), "Claude") : text;
    setRaw(!readable);
    setPreview({ entry, text, readable });
  });
  const remove = async entry => {
    if (!await onConfirm({ title: "删除这份本机备份？", body: "只删除所选版本，原文件和其他备份不受影响。", confirm: "删除" })) return;
    await run(async () => {
      await api("/memory", { action: "delete", id: entry.id });
      setPreview(null);
      await refresh();
    });
  };
  const restore = async entry => {
    if (!await onConfirm({ title: "还原项目笔记？", body: "将笔记写回原项目。已有同名文件时停止，请先核对内容。", confirm: "还原笔记" })) return;
    await run(async () => {
      await api("/memory", { action: "restore", id: entry.id });
      setNotice(tr("笔记已还原到原项目。"));
    });
  };
  const files = (index?.entries || []).filter(e => e.kind === filter);
  const text = preview && (raw ? preview.text : preview.readable);
  return <section className="memory-backup" aria-label={tr("记忆备份")}>
    <div className="section-title">
      <h3>{tr("记忆备份")}</h3>
      <p>{tr("备份使用本机 CCBox 账户加密，项目笔记和对话各保留最近三个版本。")}</p>
    </div>
    {error && <p role="alert">{tr(error)}</p>}
    {notice && <p role="status">{notice}</p>}
    {!index ? <button type="button" disabled={pending} onClick={() => run(refresh)}>{tr("刷新")}</button> :
      preview ? <div className="memory-review">
        <div className="memory-tools">
          <button type="button" disabled={pending} onClick={() => { setPreview(null); setNotice(""); setError(""); }}>{tr("返回备份列表")}</button>
          {filter === "session" && preview.readable &&
            <button type="button" onClick={() => setRaw(!raw)}>{tr(raw ? "查看对话" : "查看原始记录")}</button>}
        </div>
        <h4>{title(preview.entry)}</h4>
        <p className="field-help">{source(preview.entry)} · {date(preview.entry.saved)}</p>
        <textarea readOnly spellCheck={false} translate="no" aria-label={tr("备份内容")} value={text} />
        {filter === "web" && <p className="field-help">{tr("核对内容后，复制到 Claude 的「设置 → 您的 Claude → 导入」。Claude 会重新提取记忆。")}</p>}
        {filter === "session" && <p className="field-help">{tr("对话视图只显示文本。原始记录可能包含工具输出和敏感信息，请审阅后再复制。")}</p>}
        <div className="memory-tools">
          <button type="button" className="primary" disabled={pending} onClick={() => run(async () => {
            await writeClipboard(text);
            setNotice(tr("已复制"));
          })}>{tr("复制内容")}</button>
          {filter === "note" && <button type="button" disabled={!ready || pending} onClick={() => restore(preview.entry)}>{tr("还原笔记")}</button>}
          <button type="button" disabled={pending} onClick={() => remove(preview.entry)}>{tr("删除此版本")}</button>
        </div>
      </div> : <>
        <MemorySettings key={index.options.minutes} index={index} pending={pending} configure={configure} choose={choose} />
        {index.unavailable && <p role="alert">{!ready && index.options.location === "guest"
          ? tr("请启动虚拟机以读取备份，或选择本机文件夹。") : tr(index.unavailable)}</p>}
        <div className="memory-tools">
          <button type="button" disabled={pending || !ready || Boolean(index.unavailable)} onClick={() => run(backup)}><Archive size={15}/>{tr("立即备份")}</button>
          <button type="button" disabled={pending} onClick={() => run(refresh)}><RefreshCw size={15}/>{tr("刷新")}</button>
          <small>{pending ? tr("正在处理…") : !ready ? tr("启动本机环境后可备份和还原笔记") :
            index.checked ? tr("上次检查 {0}", date(index.checked)) : tr("尚未检查")}</small>
        </div>
        {index.failed && <p role="alert">{tr("上次备份未完成，请检查客机组件后重试。")}</p>}
        {index.skipped > 0 && <p role="alert">{tr("已跳过 {0} 项，部分文件正在写入、超限或无法读取。", index.skipped)}</p>}
        <div className="memory-types" role="group" aria-label={tr("备份类型")}>
          {Object.entries(kinds).map(([key, label]) =>
            <button type="button" key={key} aria-pressed={filter === key} disabled={pending}
              onClick={() => { setFilter(key); setLimit(15); setNotice(""); setError(""); }}>
              {tr(label)} · {index.entries.filter(e => e.kind === key).length}
            </button>)}
        </div>
        {filter === "web" && <div className="memory-web">
          <p className="field-help">{tr("在 Claude 网页或客户端导出记忆后，选择 ZIP、Markdown 或文本文件，也可直接粘贴。关闭窗口不会从网页自动获取新记忆。")}</p>
          <textarea value={paste} spellCheck={false} rows={3} onChange={e => setPaste(e.target.value)} aria-label={tr("粘贴记忆")} placeholder={tr("粘贴记忆")} />
          <input hidden type="file" ref={picker} accept=".zip,.md,.txt" onChange={e => {
            const file = e.target.files?.[0];
            e.target.value = "";
            if (file) void importWeb(file);
          }} />
          <div className="memory-tools">
            <button type="button" disabled={pending || Boolean(index.unavailable)} onClick={() => picker.current.click()}><FileUp size={15}/>{tr("选择记忆文件")}</button>
            <button type="button" disabled={!paste.trim() || pending || Boolean(index.unavailable)} onClick={() => importWeb(new Blob([paste]))}>{tr("保存文本")}</button>
          </div>
        </div>}
        {!index.unavailable && !files.length && <p className="field-help">{tr("暂无此类备份")}</p>}
        {files.slice(0, limit).map(entry =>
          <button type="button" className="memory-item" key={entry.id} disabled={pending} onClick={() => open(entry)}>
            {filter === "session" ? <MessagesSquare size={16}/> : <BookOpen size={16}/>}
            <span><strong>{title(entry)}</strong><small>{source(entry)}</small></span>
            <small>{date(entry.saved)} · {Math.ceil(entry.size / 1024)} KiB</small>
          </button>)}
        {limit < files.length && <button type="button" onClick={() => setLimit(limit + 15)}>{tr("显示更多")}</button>}
      </>}
  </section>;
}
