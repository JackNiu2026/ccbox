import React, { useState } from "react";
import { FileCheck2, FolderOpen, HardDriveDownload, HardDriveUpload } from "lucide-react";
import { api, native, nativeAvailable } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import { SafetyMessage } from "./safety-message";
import "./cold-migration.css";

const operations = [
  ["export", "导出环境", HardDriveUpload],
  ["verify", "验证迁移包", FileCheck2],
  ["import", "导入环境", HardDriveDownload],
];

function childPath(parent, name) {
  return parent.replace(/[\\/]$/, "") + (parent.includes("\\") ? "\\" : "/") + name;
}

export function ColdMigration({ status, busy, onConfirm, onStop, lastJob, onJob }) {
  const job = status.job;
  // A long transfer can outlive this panel. Restore only this job's paths,
  // never its password, when the user returns to Settings.
  const previous = job?.id && job.id === lastJob?.id ? lastJob : null;
  const [operation, setOperation] = useState(previous?.operation || "export");
  const [archive, setArchive] = useState(previous?.archive || "");
  const [target, setTarget] = useState(previous?.target || "");
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [pending, setPending] = useState(previous);
  const exporting = operation === "export";
  const importing = operation === "import";
  const running = status.ready || status.vm_running;
  const waiting = pending && job?.id === pending.previous;
  const locked = busy || submitting || Boolean(waiting);
  const result = job?.id && job.id === pending?.id && !job.running;
  const size = new TextEncoder().encode(password).length;
  const invalid = size < 12 || size > 4096;
  const mismatch = exporting && repeat !== password;
  const action = exporting ? "开始导出" : importing ? "开始导入" : "开始验证";

  function clearPasswords() {
    setPassword("");
    setRepeat("");
  }
  function resetResult() {
    setError("");
    setPending(null);
  }
  async function choose(kind) {
    setSubmitting(true);
    try {
      const path = await native("chooseMigrationPath", { operation: kind });
      if (!path) return;
      resetResult();
      if (kind === "target") setTarget(childPath(path, "CCBox-VM"));
      else setArchive(path);
    } catch (e) { setError(e.message); }
    finally { setSubmitting(false); }
  }
  async function submit(event) {
    event.preventDefault();
    if (locked || invalid || mismatch || !archive.trim() || (importing && !target.trim()) || (exporting && running)) return;
    setSubmitting(true);
    resetResult();
    try {
      if (importing && !(await onConfirm({
        title: tr("导入到新目录？"),
        body: tr("仅导入来源可信的迁移包。请保持原电脑上的环境关闭。") + "\n" + target,
        confirm: tr("导入环境"),
      }))) return;
      const accepted = await api("/environment/migration", {
        operation, archive, password, ...(importing ? { target } : {}),
      });
      clearPasswords();
      const transfer = { id: accepted.id, previous: job?.id, operation, archive, target };
      setPending(transfer);
      onJob(transfer);
    } catch (e) { setError(e.message); }
    finally { setSubmitting(false); }
  }
  const blocked = !nativeAvailable() ? "请在本机 CCBox 窗口中使用冷迁移" :
    exporting && status.guest_system?.startsWith("windows") ? "暂不支持导出 Hyper-V 客机" : "";
  return <section className="cold-migration" aria-label={tr("冷迁移")}>
    <div className="section-title">
      <h3>{tr("冷迁移")}</h3>
      <p>{tr("用加密迁移包将本机虚拟机搬到另一台系统和架构相同的电脑。宿主机上的项目文件需另行复制。")}</p>
    </div>
    <div className="migration-actions" role="group" aria-label={tr("冷迁移")}>
      {operations.map(([key, label, Icon]) =>
        <button key={key} type="button" aria-pressed={operation === key} disabled={locked}
          onClick={() => {
            if (key === operation) return;
            clearPasswords();
            resetResult();
            if (key === "export") setArchive("");
            setOperation(key);
          }}><Icon size={16} />{tr(label)}</button>)}
    </div>
    {blocked ? <p className="field-help">{tr(blocked)}</p> :
      exporting && running ? <div className="migration-stop">
        <p>{tr("导出前请保存工作并停止环境。停止后，当前终端会话将结束。")}</p>
        <button type="button" disabled={locked} onClick={onStop}>{tr("停止环境")}</button>
      </div> :
      <form onSubmit={submit} onChange={resetResult} autoComplete="off">
        <fieldset disabled={locked}>
          <label htmlFor="migration-archive">{tr("迁移包路径")}</label>
          <div className="migration-path">
            <input id="migration-archive" value={archive} onChange={e => setArchive(e.target.value)}
              placeholder={tr("填写 .ccbox 文件的完整路径")} spellCheck={false} />
            <button type="button" onClick={() => choose(operation)}><FolderOpen size={16} />
              {tr(exporting ? "另存为" : "选择文件")}</button>
          </div>
          <p className="field-help">{tr(exporting ? "请选择新文件，保存在虚拟机和配置目录之外。导出后保留原环境。" :
            importing ? "仅导入可信的迁移包。导入会自动验证文件，不会切换当前环境。" :
            "只检查密码、完整性和主机兼容性，不创建新环境。")}</p>
          {importing && <>
            <label htmlFor="migration-target">{tr("新环境目录")}</label>
            <div className="migration-path">
              <input id="migration-target" value={target} onChange={e => setTarget(e.target.value)}
                placeholder={tr("填写尚不存在的目录路径")} spellCheck={false} />
              <button type="button" onClick={() => choose("target")}><FolderOpen size={16} />{tr("选择父目录")}</button>
            </div>
            <p className="field-help">{tr("请选择较短的路径并预留足够的磁盘空间。将新建此目录，不会覆盖已有文件。")}</p>
          </>}
          <div className="migration-passwords">
            <label>{tr("迁移密码")}<input type="password" autoComplete="new-password" value={password}
              onChange={e => setPassword(e.target.value)} /></label>
            {exporting && <label>{tr("确认迁移密码")}<input type="password" autoComplete="new-password" value={repeat}
              onChange={e => setRepeat(e.target.value)} /></label>}
          </div>
          <p className="field-help">{tr(exporting ? "请单独设置至少 12 字节的密码并妥善保存。密码丢失后无法恢复迁移包。" :
            "请输入导出时设置的迁移密码。")}</p>
          {size > 4096 || (!exporting && password && invalid) ?
            <p role="alert">{tr("迁移密码长度应为 12 至 4096 字节")}</p> :
            mismatch && repeat && <p role="alert">{tr("两次输入的迁移密码不一致")}</p>}
          <button className="primary" type="submit" disabled={invalid || mismatch || !archive.trim() || (importing && !target.trim())}>
            {tr(action)}
          </button>
        </fieldset>
      </form>}
    {error || (result && job.error) ?
      <p role="alert" className="error-message"><SafetyMessage message={error || job.error} /></p> :
      result && <div role="status" className="migration-result">
        {job.canceled ? tr("冷迁移已取消") : exporting ? tr("迁移包已导出并通过校验。请复制到目标电脑，保持原环境关闭。") :
          importing ? <>{tr("已导入。请完全退出 CCBox，设置以下环境变量后重新启动。")}
            <code>CCBOX_CONFIG={childPath(target, "config.json")}</code></> :
            tr("验证通过，可以导入此迁移包。")}
      </div>}
  </section>;
}
