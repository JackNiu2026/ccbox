import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { maskedAccount } from "./service-state.mjs";
import { api } from "./api";
import { clientRows, jobResult, openRequest } from "./client-view-state.mjs";
import { translate as tr } from "./message-catalog.mjs";

export const accountsPage = "claude-accounts";
export const sessionPage = row => "ai-session-" + row.session.id;
const actionNames = { install: "安装", update: "更新应用", repair: "修复应用", remove: "卸载应用" };

// The existing workbench status stream owns the job lifecycle. Never resubmit
// a mutation to recover from a lost status update or a connection change.
export function useAIClients({ scope, job, visible, online, page, navigation, blocked, navigate, confirm, notify, onMaintenance, onClientStatus }) {
  const [catalog, setCatalog] = useState(null);
  const [index, setIndex] = useState(null);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState("all");
  const [pending, setPending] = useState(null);
  const [saving, setSaving] = useState(false);
  const revision = useRef(0);
  const lock = useRef(false);
  const currentPage = useRef(page);
  const currentNavigation = useRef(navigate);
  const currentScope = useRef(scope);
  const clientStatus = useRef(onClientStatus);
  useLayoutEffect(() => { clientStatus.current = onClientStatus; }, [onClientStatus]);
  const focusAfterOpen = useRef(null);
  const [hide,setHide] = useState(() => {
    try {return localStorage.getItem("ccbox:hide-emails")==="true";} catch {return false;}
  });
  useEffect(() => {
    const change = e => setHide(e.detail);
    window.addEventListener("ccbox-privacy", change);
    return () => window.removeEventListener("ccbox-privacy", change);
  }, []);
  const togglePrivacy = () => {
    setHide(!hide);
    try { localStorage.setItem("ccbox:hide-emails",String(!hide)); } catch { /* Session only */ }
    window.dispatchEvent(new CustomEvent("ccbox-privacy",{detail:!hide}));
  };
  const [reopen,setReopen] = useState(null);
  const rows = clientRows(catalog, index && {...index, profiles:index.profiles.map(p=>({...p,label:maskedAccount(p.label,hide)}))});
  const navGeneration = useRef(0);
  const preventFocus = useRef(false);
  useLayoutEffect(() => { navGeneration.current++; focusAfterOpen.current = null; }, [navigation, filter]);
  useLayoutEffect(() => { preventFocus.current = blocked; }, [blocked]);
  const busy = saving || Boolean(pending || job?.running);
  const installedSession = rows.some(row => row.session || row.unavailable);

  const refresh = useCallback(async () => {
    if (!scope) return [];
    const generation = ++revision.current;
    const get = path => api(path, undefined, "GET", {}, {signal:AbortSignal.timeout(15000)});
    try {
      const next = await get("/ai-clients");
      if (generation !== revision.current) return [];
      setCatalog(prev => ({...next, clients:next.clients?.map(c => {
        const old = prev?.clients?.find(item => item.provider === c.provider);
        if (!c.unavailable || !old?.session || sessionPage(old) !== currentPage.current) return c;
        return {...c,session:old.session};
      })}));
      if (next.disabled) { setIndex(null); setError(""); return []; }
      if (!next?.supported) {
        setIndex(null);
        setError("");
        return [];
      }
      if (Array.isArray(next.clients)) next.clients.forEach(row => clientStatus.current?.(row));
      const profiles = await get("/ai-profiles");
      if (generation !== revision.current) return [];
      if (!Array.isArray(profiles?.profiles) || !Number.isSafeInteger(profiles.revision))
        throw new Error(tr("无法读取账号资料"));
      setIndex(profiles);
      setError("");
      const list = clientRows(next, profiles);
      const target = focusAfterOpen.current;
      if (target) {
        focusAfterOpen.current = null;
        const row = list.find(item => item.provider === target.provider);
        if (row?.session?.profileId === target.profileId && currentPage.current === target.from && !preventFocus.current && navGeneration.current === target.navigation)
          currentNavigation.current(sessionPage(row));
      }
      return list;
    } catch (e) {
      if (generation === revision.current) {
        focusAfterOpen.current = null;
        setError(e.message);
      }
      return [];
    }
  }, [scope]);

  useLayoutEffect(() => {
    currentPage.current = page;
    currentNavigation.current = navigate;
  }, [page, navigate]);
  useLayoutEffect(() => {
    currentScope.current = scope;
    setCatalog(null);
    setIndex(null);
    setError("");
    setPending(null);
    setReopen(null);
    setFilter("all");
    setSaving(false);
    lock.current = false;
    focusAfterOpen.current = null;
    return () => { revision.current++; currentScope.current = ""; };
  }, [scope]);

  useEffect(() => {
    if (!scope || !visible || saving || pending || job?.running) return;
    void refresh();
  }, [scope, visible, refresh, saving, pending, job?.running, page === accountsPage, page === "platforms"]);
  useEffect(() => {
    if (!visible || !installedSession || busy) return;
    const timer = setInterval(refresh, 15000);
    return () => clearInterval(timer);
  }, [refresh, visible, installedSession, busy]);

  const latestJob = useRef(job);
  const notice = useRef(notify);
  useLayoutEffect(() => { latestJob.current = job; notice.current = notify; }, [job, notify]);
  useEffect(() => {
    if (!pending || saving) return;
    let disposed = false, timer;
    async function reconcile() {
      let j = latestJob.current;
      if (j?.id !== pending.id || j.running) {
        try {
          const found = await api("/ai-clients?jobId="+encodeURIComponent(pending.id), undefined,"GET",{}, {signal:AbortSignal.timeout(4000)});
          if (found?.id === pending.id) j = found;
        } catch { /* Reconcile lost replies without repeating the action. */ }
      }
      if (disposed) return;
      const result = jobResult(pending,j);
      if (result === "waiting") { timer = setTimeout(reconcile,1200); return; }
      setPending(null);
      if (result === "failed" && latestJob.current?.id !== pending.id && j?.error) notice.current(j.error);
      if (result === "lost" || result === "timeout") notice.current(tr("任务状态已变化，请检查客户端。"));
      if (pending.maintenance) pending.maintenance(result);
      if (pending.open && result === "complete") focusAfterOpen.current = pending.open;
      if (pending.open?.previous && result !== "complete") setReopen(pending.open);
    }
    void reconcile();
    return () => { disposed = true; clearTimeout(timer); };
  }, [pending, saving, job?.id, job?.running]);

  const manage = (provider = "all") => {
    setFilter(provider);
    navigate(accountsPage);
  };

  const mutate = async (path, body, { open, provider, profile = false } = {}) => {
    if (busy || lock.current || !scope || currentScope.current !== scope) return false;
    lock.current = true;
    revision.current++;
    setSaving(true);
    try {
      const result = await api(path, body,"POST",{}, {signal:AbortSignal.timeout(body.action === "purge" ? 80000 : 20000)});
      if (currentScope.current !== scope) return false;
      if (profile) setIndex(result);
      else {
        if (!result?.id) throw new Error(tr("任务状态已变化，请检查客户端。"));
        const maintenance = provider && onMaintenance(provider, body.action, result.id);
        setPending({ id: result.id, previous: job?.id, accepted: Date.now(), open, maintenance });
      }
      return true;
    } catch (e) {
      if (currentScope.current === scope) notify(e.message);
      return false;
    } finally {
      if (currentScope.current === scope) {
        lock.current = false;
        setSaving(false);
      }
    }
  };

  const change = async (row, profile, action, label) => {
    if (!index || error || row.unavailable || catalog?.disabled) return false;
    if (action === "purge") {
      const identity = [row.name, profile?.label, profile?.id.slice(-8), profile?.archivedAt && new Date(profile.archivedAt*1000).toLocaleString()].filter(Boolean).join(" · ");
      if (!profile?.archived || row.session || !await confirm({
        title: tr("清除「{0}」的本地资料？", identity),
        body: tr("会永久删除此客户端资料中的登录状态、本地历史和文件。独立浏览器资料会保留，云端账号不会注销。"),
        confirm: tr("继续"),
      })) return false;
      const path = "/ai-profiles/" + encodeURIComponent(profile.id) + "/actions";
      try {
        if (scope !== currentScope.current) return false;
        const { ticket } = await api(path, { action:"prepare-purge", revision:index.revision, requestId:crypto.randomUUID() }, "POST", {}, {signal:AbortSignal.timeout(15000)});
        if (!ticket || scope !== currentScope.current || !await confirm({
          title: tr("确认永久清除「{0}」？", identity),
          body: tr("此操作无法撤销。请确认重要文件已备份。"),
          confirm: tr("永久清除"),
        })) return false;
        return mutate(path, { action, ticket, revision:index.revision, requestId:crypto.randomUUID() }, {profile:true});
      } catch (e) { notify(e.message); return false; }
    }
    if (action === "archive" && !await confirm({
      title: tr("归档「{0}」？", profile.label),
      body: tr("保留登录资料和历史记录。可随时恢复。要退出账号，请在应用内操作。"),
      confirm: tr("归档"),
    })) return false;
    if (action === "confirm" && !await confirm({
      title: tr("已在 {0} 中登录「{1}」？", row.name, profile.label),
      body: tr("此标记仅记录你的确认。CCBox 无法核验应用内的身份。"),
      confirm: tr("我已登录"),
    })) return false;
    const body = { revision:index.revision, requestId:crypto.randomUUID(), ...(label && {label}) };
    return profile
      ? mutate("/ai-profiles/" + encodeURIComponent(profile.id) + "/actions", {...body, action}, {profile:true})
      : mutate("/ai-profiles", {...body, provider:row.provider}, {profile:true});
  };

  const open = async (row, profile = row.target) => {
    if (!profile || !row.installed || row.pending || row.unavailable || catalog?.disabled || error) return manage(row.provider);
    if (row.session?.profileId === profile.id) return navigate(sessionPage(row));
    if (!online || busy || !index) return;
    const generation = navGeneration.current;
    const confirmed = row.session && await confirm({
      title: tr("切换至「{0}」？", profile.label),
      body: tr("将停止 {0} 的「{1}」窗口。请先保存工作，远程连接也会中断。", row.name, row.target?.label || tr("当前资料")),
      confirm: tr("停止并切换"),
    });
    const request = openRequest(row, profile.id, confirmed);
    if (!request) return;
    const provider = row.provider;
    await mutate("/ai-clients/" + provider + "/open", { ...request, requestId:crypto.randomUUID() },
      { open:{provider,profileId:profile.id,from:page,navigation:generation,previous:row.session?.profileId} });
  };

  const stop = async row => {
    if (!row.session || !await confirm({
      title: tr("停止 {0}？", row.name),
      body: tr("请先保存工作。停止应用会中断远程连接，登录资料将保留。"),
      confirm: tr("停止应用"),
    })) return;
    if (page === sessionPage(row)) manage(row.provider);
    await mutate("/ai-sessions/" + encodeURIComponent(row.session.id) + "/actions", {action:"stop",requestId:crypto.randomUUID()});
  };

  const maintain = async (row, action) => {
    if (row.external || row.session || row.unavailable || error || (!online && !["check-remove","remove"].includes(action)) || busy) return;
    const body = { action, requestId:crypto.randomUUID() };
    if (action !== "check" && action !== "check-remove") {
      if (!row.plan?.id || (action === "update" && row.plan.canUpdate === false)) return;
      if (!await confirm({
        title: tr("{0} · {1}", row.name, tr(actionNames[action])),
        body: action === "remove" ? tr("仅卸载客机中的应用，保留账号资料和共享项目。")
          : tr("在当前 Debian 13 客机中执行软件包维护，需要管理员权限。版本 {0}。{1}", row.plan.version, row.plan.summary) +
            " " + ({codex:"persistent.oaistatic.com", antigravity:"us-central1-apt.pkg.dev", grok:"downloads.cursor.com"})[row.provider],
        confirm: tr(actionNames[action]),
      })) return;
      body.planId = row.plan.id;
    }
    const provider = ["install","remove"].includes(action) ? row.provider : undefined;
    await mutate("/ai-clients/" + row.provider + "/maintenance", body, {provider});
  };

  return { rows, reopen, hide, togglePrivacy, disabled:catalog?.disabled, filter, setFilter, manage, error, index, online, busy, refresh, change, open, stop, maintain,
    probing:Boolean(scope && !catalog && !error), reason:catalog?.reason, job, pending, enabled:catalog?.supported === true };
}
