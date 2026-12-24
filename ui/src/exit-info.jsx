import React, { useEffect, useState } from "react";
import {
  ArrowUpRight,
  BookmarkPlus,
  Check,
  ChevronRight,
  Copy,
  Globe2,
  LoaderCircle,
  Pencil,
  RefreshCw,
  Search,
  Trash2,
} from "lucide-react";
import { api, writeClipboard } from "./api";
import { getClientContext, isRemoteClient } from "./client-context.mjs";
import { readLocal } from "./workspace-state.mjs";
import { selectedRoute } from "./control-center.mjs";
import { translate as tr } from "./message-catalog.mjs";
import { exitTraits, liveExit, recordStatus, place } from "./exit-info.mjs";
import "./exit-info.css";

const date = (value) => (Date.parse(value) > 0 ? new Date(value).toLocaleString() : "—");
const traitLabels = (traits) => [traits.origin, traits.type].filter(Boolean).map(label => tr(label));

const autoQualityKey = "ccbox:auto-ip-quality";

// Share one result between Home and Lines. Only the preference is persisted.
export function useExitInfo(status, disconnected) {
  const live = liveExit(status, disconnected);
  const key = live && status.exit_management && !isRemoteClient()
    ? JSON.stringify([getClientContext().connection_id, live.key]) : null;
  const ip = live?.ip, run = live?.run_id;
  const [automatic, setAutomatic] = useState(() => readLocal(autoQualityKey, true) !== false);
  const [manual, setManual] = useState(null);
  const [result, setResult] = useState(null);
  const request = key && manual?.key === key ? manual : null;
  useEffect(() => { setManual(null); }, [key]);
  useEffect(() => {
    if (!key || (!automatic && !request)) {
      setResult(null);
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    setResult(previous => ({ key, pending: true, value: previous?.key === key ? previous.value : null }));
    async function lookup(retry) {
      try {
        // The cached proxy snapshot may predate startup or recovery.
        const proxy = await api("/proxy", undefined, "GET", {}, { signal });
        if (signal.aborted) return;
        if (!proxy.active || !proxy.network_open || !proxy.revision) throw new Error(tr("等待出口验证"));
        const value = await api("/proxy/quality", { ip, run_id: run, revision: proxy.revision }, "POST", {}, { signal });
        if (signal.aborted) return;
        if (value.ip !== ip) throw new Error(tr("等待出口验证"));
        setResult({ key, value });
      } catch (error) {
        if (signal.aborted) return;
        // Changing nodes quickly may hit the backend's 30-second cooldown.
        if (error.status === 429 && retry) {
          timer = setTimeout(() => lookup(false), 31000);
          return;
        }
        setResult(previous => ({ key, value: previous?.key === key ? previous.value : null, error: error.message }));
      }
    }
    let timer = setTimeout(() => lookup(!request), 0);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [key, ip, run, automatic, request]);
  const current = key && result?.key === key ? result : null;
  return {
    live,
    quality: current?.value,
    pending: current?.pending,
    error: current?.error,
    automatic,
    refresh: () => { if (key && !current?.pending) setManual({ key }); },
    setAutomatic: (value) => {
      setManual(null);
      setAutomatic(value);
      try { localStorage.setItem(autoQualityKey, JSON.stringify(value)); } catch { /* Session only. */ }
    },
  };
}

function Score({ value }) {
  const known = Number.isInteger(value);
  return (
    <span
      className="ip-ring"
      data-known={known}
      style={{ "--score": (known ? value : 0) + "%", "--hue": 162 - (known ? value : 0) * 1.62 }}
    >
      <span>
        <b>{known ? value : "—"}</b>
        <small>{tr("风险系数")}</small>
      </span>
    </span>
  );
}

export function HomeExit({ info, onOpen }) {
  const q = info.quality;
  const labels = q ? traitLabels(exitTraits(q)) : [];
  const detail = q ? labels.join(" · ") || tr("未知") : tr(!info.live ? "等待出口验证" :
    info.pending ? "查询中…" : info.error ? "暂不可用" : "待查询");
  const description = Number.isInteger(q?.fraudScore) ? [tr("风险系数"), q.fraudScore, detail].join(" ") : detail;
  return (
    <button type="button" className="ip-home" onClick={onOpen} aria-label={tr("查看出口 IP 详情")}
      aria-description={description}>
      <Score value={q?.fraudScore} />
      <span>
        <strong>
          {tr("IP 质量")} <ChevronRight size={15} />
        </strong>
        {labels.length ? <span className="ip-traits">{labels.map(label => <span key={label}>{label}</span>)}</span> : <span>{detail}</span>}
        {!q && <small>{tr("查看详情")}</small>}
      </span>
    </button>
  );
}

function Address({ ip }) {
  const [copied, setCopied] = useState("");
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(""), 2000);
    return () => clearTimeout(timer);
  }, [copied]);
  return (
    <span className="ip-address">
      <b dir="ltr">{ip}</b>
      <button
        type="button"
        className="icon-button"
        aria-label={tr("复制 IP")}
        onClick={async () => {
          try {
            await writeClipboard(ip);
            setCopied("ok");
          } catch {
            setCopied("failed");
          }
        }}
      >
        {copied === "ok" ? <Check size={16} /> : <Copy size={16} />}
      </button>
      {copied && <small role="status">{tr(copied === "ok" ? "已复制" : "复制失败")}</small>}
    </span>
  );
}

function ExitSummary({ info, proxy, status, onSave, saved, busy }) {
  const { live, quality: q, pending, error } = info;
  const enabled = live && proxy.network_open && proxy.active && proxy.revision && status.exit_management;
  const loc = live?.location;
  const traits = q && exitTraits(q);
  const differentRoute = saved && !recordStatus(saved, proxy, live).sameRoute;
  return (
    <section className="ip-summary" aria-label={tr("出口 IP 详情")}>
      <div className="ip-lead">
        <div className="ip-primary">
          <span className="ip-caption">
            <Globe2 size={15} />
            {tr("当前出口")}
            {live && <em>{tr("已联网")}</em>}
          </span>
          {live ? (
            <Address key={live.ip} ip={live.ip} />
          ) : (
            <strong>{tr(status.vm_running ? "等待出口验证" : "环境未启动")}</strong>
          )}
          <span>
            {[selectedRoute(proxy), place(loc)].filter(Boolean).join("  /  ") || tr("选择线路后启动环境")}
          </span>
        </div>
        {live && (
          <div className="ip-quality">
            <Score value={q?.fraudScore} />
            <div>
              <strong>{traits ? traitLabels(traits).join(" · ") || tr("未知") : tr("IP 质量")}</strong>
              <small>{q ? date(q.checked_at) : tr(pending ? "查询中…" : error ? "暂不可用" : "待查询")}</small>
              {status.exit_management && (
                <button
                  className="text-button"
                  type="button"
                  disabled={busy || !enabled || pending}
                  onClick={info.refresh}
                >
                  {pending ? <LoaderCircle size={14} className="spin" /> : <RefreshCw size={14} />}
                  {tr(pending ? "查询中…" : q ? "重新查询" : "查询 IP 质量")}
                </button>
              )}
            </div>
          </div>
        )}
        {enabled && (
          <button
            type="button"
            className="ip-save"
            disabled={busy || Boolean(saved && !differentRoute)}
            onClick={onSave}
          >
            {differentRoute ? (
              <RefreshCw size={15} />
            ) : saved ? (
              <Check size={15} />
            ) : (
              <BookmarkPlus size={15} />
            )}
            {tr(differentRoute ? "更新记录线路" : saved ? "IP 已保存" : "保存 IP")}
          </button>
        )}
      </div>
      {status.exit_management && !isRemoteClient() && (
        <label className="ip-auto-check">
          <input type="checkbox" checked={info.automatic} onChange={event => info.setAutomatic(event.target.checked)} />
          {tr("自动查询 IP 质量")}
          <small>{tr("查询服务会看到当前线路的出口 IP。")}</small>
        </label>
      )}
      {error && (
        <p role="alert" className="error-message">
          {error}
        </p>
      )}
      {live && (
        <dl className="ip-grid">
          {[
            ["时区", loc?.timezone],
            ["最近验证", date(live.verified)],
            ["ASN", q?.asn ? "AS" + q.asn : null],
            ["网络运营商", q?.asOrganization],
            ...(q
              ? [
                  ["查询定位", place(q)],
                  ["查询时区", q.timezone],
                  ["IP 来源", traits.origin && tr(traits.origin)],
                  ["IP 属性", traits.type && tr(traits.type)],
                ]
              : []),
          ].map(([label, value]) => (
            <div key={label}>
              <dt>{tr(label)}</dt>
              <dd dir="auto">{value || "—"}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}

function RecordEditor({ draft, commit, close, pending, invalid }) {
  const [name, setName] = useState(draft.name);
  return (
    <form
      className="ip-editor"
      onSubmit={(event) => {
        event.preventDefault();
        if (name.trim() && !pending && !invalid) commit(name.trim());
      }}
    >
      <input
        autoFocus
        aria-label={tr("出口名称")}
        placeholder={tr("出口名称")}
        value={name}
        maxLength={48}
        onChange={(e) => setName(e.target.value)}
      />
      <button className="primary" type="submit" disabled={pending || invalid || !name.trim()}>
        {tr("保存")}
      </button>
      <button type="button" disabled={pending} onClick={close}>
        {tr("取消")}
      </button>
    </form>
  );
}

export function ExitWorkspace({
  info,
  proxy,
  status,
  onConfirm,
  busy,
  nodes,
  panel,
  choose,
  restore,
  routeChanged,
  editing,
  onDirty,
}) {
  const [records, setRecords] = useState(null);
  const [error, setError] = useState("");
  const [draft, edit] = useState(null);
  const [pending, setPending] = useState(false);
  const [search, setSearch] = useState("");
  const [attempt, retry] = useState(0);
  useEffect(() => {
    onDirty(Boolean(draft));
  }, [draft, onDirty]);
  const enabled = status.exit_management;
  const { live } = info;
  const identity = live?.key + ":" + proxy.revision;
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    setError("");
    api("/proxy/exits", undefined, "GET", {}, { signal: controller.signal })
      .then(setRecords)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [enabled, attempt]);
  const saved = records?.find((r) => r.ip === live?.ip);
  const invalid = draft?.identity && draft.identity !== identity;
  const blocked = busy || pending;
  async function change(input) {
    setPending(true);
    setError("");
    try {
      setRecords(await api("/proxy/exits", input));
      edit(null);
      setSearch("");
    } catch (e) {
      setError(e.message);
    } finally {
      setPending(false);
    }
  }
  const names = new Map(nodes.map((n) => [n.id, n.name]));
  const routeLabel = (r) => r.route.map((id) => names.get(id) || tr("已移除")).join(" → ");
  const query = search.trim().toLowerCase();
  const filtered = (records || []).filter((r) =>
    [r.ip, r.name, place(r), routeLabel(r)].join(" ").toLowerCase().includes(query),
  );
  const tabs = [
    ...(enabled ? [["ips", "已保存 IP", records?.length]] : []),
    ["nodes", "节点与中转", nodes.length],
    ["sources", "订阅来源", proxy.sources.length],
  ];
  return (
    <>
      <ExitSummary
        key={identity}
        {...{ info, proxy, status }}
        busy={blocked || !records || Boolean(draft) || editing}
        saved={saved}
        onSave={async () => {
          const observed = { ip: live.ip, run_id: live.run_id, revision: proxy.revision };
          choose("ips");
          if (saved) {
            if (
              await onConfirm({
                title: tr("更新记录线路"),
                body: tr("将「{0}」的线路更新为当前线路，保留出口 IP 和名称。", saved.name),
                confirm: tr("更新记录线路"),
              })
            )
              change({ ...observed, action: "refresh", id: saved.id });
            return;
          }
          edit({ identity, name: selectedRoute(proxy).slice(0, 48), input: { action: "save", ...observed } });
        }}
      />
      <div className="ip-nav" role="group" aria-label={tr("线路管理视图")}>
        {tabs.map(([id, label, count]) => (
          <button
            type="button"
            key={id}
            className="text-button"
            disabled={pending || Boolean(draft) || editing}
            aria-pressed={panel === id}
            onClick={() => choose(id)}
          >
            {tr(label)}
            <span>{count ?? "–"}</span>
            {id === "nodes" && routeChanged && <i aria-label={tr("尚未生效")} />}
          </button>
        ))}
      </div>
      {error && (
        <div className="error-message" role="alert">
          {error}{" "}
          {!records && (
            <button type="button" onClick={() => retry(attempt + 1)}>
              {tr("重试")}
            </button>
          )}
        </div>
      )}
      {enabled && panel === "ips" && (
        <section className="ip-records" aria-label={tr("已保存 IP")}>
          <div className="ip-heading">
            <strong>{tr("出口记录")}</strong>
            {Boolean(records?.length) && (
              <div className="ip-find">
                <Search size={16} />
                <input
                  type="search"
                  value={search}
                  placeholder={tr("搜索名称、IP、地区或节点")}
                  aria-label={tr("搜索已保存 IP")}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>
            )}
          </div>
          {draft && (
            <>
              <p>
                {draft.input.id
                  ? tr("修改出口名称")
                  : tr("保存当前出口地址和线路。动态 IP 可能变化，记录不会锁定地址。")}
              </p>
              {invalid && <p role="alert">{tr("当前出口已变化，请取消后重新保存。")}</p>}
              <RecordEditor
                draft={draft}
                pending={blocked}
                invalid={invalid}
                close={() => edit(null)}
                commit={(name) => change({ ...draft.input, name })}
              />
            </>
          )}
          {!draft && !filtered.length && (
            <p className="ip-empty">
              {tr(
                !records
                  ? "正在读取出口记录…"
                  : records.length
                    ? "没有匹配的出口"
                    : live
                      ? "点击上方「保存 IP」，记录当前线路、出口地址和位置。"
                      : "环境联网后，可保存多个出口 IP 并查看各自的线路。",
              )}
            </p>
          )}
          {filtered.map((r) => {
            const state = recordStatus(r, proxy, live, names);
            const label = state.active
              ? "当前 IP"
              : !state.available
                ? "节点已移除"
                : state.changed
                  ? "地址已变化"
                  : "历史记录";
            return (
              <article className="ip-row" key={r.id}>
                <div className="ip-entry">
                  <strong dir="auto">{r.name}</strong>
                  <Address ip={r.ip} />
                </div>
                <div className="ip-entry">
                  <bdi>{routeLabel(r)}</bdi>
                  <small>
                    {place(r) || "—"} · {r.timezone || "—"}
                  </small>
                  <small>{date(r.verified_at)}</small>
                </div>
                <em data-current={state.active}>{tr(label)}</em>
                <div className="ip-actions">
                  <button
                    type="button"
                    disabled={blocked || !state.available || state.sameRoute || Boolean(draft) || routeChanged}
                    onClick={() => restore(r)}
                  >
                    <ArrowUpRight size={14} />
                    {tr("载入线路")}
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    disabled={blocked || Boolean(draft)}
                    aria-label={tr("重命名 {0}", r.name)}
                    onClick={() => edit({ name: r.name, input: { id: r.id, action: "rename" } })}
                  >
                    <Pencil size={15} />
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    disabled={blocked || Boolean(draft)}
                    aria-label={tr("移除 {0}", r.name)}
                    onClick={async () => {
                      if (
                        await onConfirm({
                          title: tr("移除这条出口记录？"),
                          body: tr("仅移除「{0}」的记录，当前线路及订阅不变。", r.name),
                          confirm: tr("移除"),
                        })
                      )
                        change({ action: "remove", id: r.id });
                    }}
                  >
                    <Trash2 size={15} />
                  </button>
                </div>
              </article>
            );
          })}
          {Boolean(records?.length) && (
            <p>
              {tr(
                routeChanged
                  ? "已有待应用的线路，请先应用或撤销修改。"
                  : "载入只填入线路草稿。切换后请核对实际出口 IP，所有会话当前共用一条线路。",
              )}
            </p>
          )}
        </section>
      )}
    </>
  );
}
