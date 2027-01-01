import React, { useEffect, useState } from "react";
import { FolderOpen } from "lucide-react";
import { api, native, nativeAvailable } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import { storageDefault } from "./control-center.mjs";

export function InitializationStorage({ value, onChange, disabled, debian, bundled }) {
  const [error, setError] = useState("");
  const [attempt, retry] = useState(0);
  useEffect(() => {
    if (value) return;
    let live = true;
    api("/environment/storage").then(location => {
      if (live) onChange({ location, directory: storageDefault(location) });
    }).catch(error => { if (live) setError(error.message); });
    return () => { live = false; };
  }, [Boolean(value), onChange, attempt]);
  const locked = disabled || !value || value.location.has_environment;
  async function choose() {
    setError("");
    try {
      const picked = await native("chooseFolder", { purpose: "environmentStorage", volumeInfo:true });
      const directory = typeof picked === "string" ? picked : picked?.directory;
      if (directory) { onChange({ ...value, directory, volume: picked }); setError(""); }
    } catch (error) { setError(error.message); }
  }
  return <section className="initialization-storage" aria-label={tr("环境存储目录")}>
    <label htmlFor="initialization-directory">{tr("存储目录")}</label>
    <p>{value?.location.missing && !value.location.suggested_directory
      ? tr("请在安装目录以外选择本地空文件夹，避开原存储路径。")
      : tr("系统镜像和虚拟磁盘保存在这里。建议沿用默认目录，或选择本地磁盘上的专用空文件夹。")}</p>
    <div className="initialization-directory-control">
      <input id="initialization-directory" value={value?.directory || ""} disabled={locked} spellCheck={false} placeholder={tr(value ? "请输入存储目录的完整路径" : "正在读取默认目录…")} onChange={event => onChange({ ...value, directory: event.target.value })} />
      {nativeAvailable() && <button type="button" disabled={locked} onClick={choose}><FolderOpen size={16} />{tr("选择文件夹")}</button>}
    </div>
    {value?.volume?.directory === value?.directory && Number.isFinite(value?.volume?.freeGiB) &&
      <p className="cc-disk-hint">{tr("此磁盘可用空间")} <strong>{value.volume.freeGiB} GiB</strong></p>}
    {value?.directory && value.directory !== storageDefault(value.location) && !(value.volume?.directory === value.directory && Number.isFinite(value.volume?.freeGiB)) &&
      <p className="cc-disk-hint">{tr("使用选择文件夹按钮可查看目标磁盘空间。")}</p>}
    {value?.volume?.directory !== value?.directory && Number.isFinite(value?.location.free_gib) && value.directory.trim() === storageDefault(value.location) &&
      <p className="cc-disk-hint">{tr("此磁盘可用空间")} <strong>{value.location.free_gib} GiB</strong></p>}
    {debian && value?.location.disk_limit_gib > 0 && <p>
      {tr("虚拟磁盘上限")} {value.location.disk_limit_gib} GiB · {tr(bundled ? "按实际使用量占用空间。" : "按实际使用量占用空间，镜像下载量将在连接后显示。")}
    </p>}
    {value?.location.has_environment && <p>{tr("已有虚拟磁盘，继续使用原存储目录。完成初始化后可在设置中迁移。")}</p>}
    {error && <p role="alert">{error}<button disabled={disabled} onClick={value ? choose : () => { setError(""); retry(n => n + 1); }}>{tr(value ? "重新选择文件夹" : "重新读取")}</button></p>}
  </section>;
}
