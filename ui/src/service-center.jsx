import React, { useEffect, useState } from "react";
import { ArrowLeft, Boxes, CalendarDays, Check, Package, Search, KeyRound, ReceiptText, RefreshCw, Store } from "lucide-react";
import { api } from "./api";
import { OnlineAccountSettings } from "./account";
import { translate as tr } from "./message-catalog.mjs";
import art from "./store-art.svg";
import "./service-center.css";

const money = fen => "¥" + (fen / 100).toFixed(2).replace(/\.00$/, "");
const source = p => tr(p.kind === "partner" ? "合作供货" : "CCBox 自营");
const title = product => product.name || tr("{0} 天授权", product.days);
const date = seconds => new Date(seconds * 1000).toLocaleDateString();
const endpoint = "/account/store";

async function loadStore(signal) {
  const get = (path, body) => api(path, body, undefined, {}, { signal });
  const [catalog, license] = await Promise.allSettled([get(endpoint), get("/desktop-license")]);
  const data = {
    products: catalog.value?.products,
    categories: catalog.value?.categories || [],
    disabled: license.value?.state === "disabled",
    username: license.value?.account,
    error: license.reason?.message,
  };
  if (data.username) {
    try {
      const result = await get(endpoint, { action: "list", username: data.username });
      data.orders = result.orders;
      data.account_expires = result.account_expires;
    } catch (e) {
      data.error = e.message;
    }
  }
  return data;
}

function ProductCard({ product: p, active, busy, onClick }) {
  const Icon = p.days ? CalendarDays : p.kind === "partner" ? Boxes : Package;
  return <button type="button" disabled={busy} onClick={onClick} aria-pressed={active}>
    <span className="shop-card-head"><i><Icon size={20} /></i>{source(p)}
      <span>{active && <Check size={13} strokeWidth={3} />}</span>
    </span>
    <strong>{title(p)}</strong>
    <small>{p.description || (p.days ? tr("一次购买，不自动续费") : tr("查看商品详情"))}</small>
    <span className="shop-price"><b>{money(p.price_fen)}</b>
      {p.days && p.price_fen >= p.days && <small>{tr("约 {0} / 天", money(p.price_fen / p.days))}</small>}</span>
  </button>;
}

function Orders({ orders, busy, cancel, now }) {
  const [filter, setFilter] = useState("");
  const items = orders.filter(o => !filter || o.status === filter);
  return <>
    <div className="shop-cats">
      {Object.entries({ all: "全部", pending: "待支付", cancelled: "已取消", expired: "已过期" }).map(([key, text]) =>
        <button key={key} aria-pressed={(filter || "all") === key} onClick={() => setFilter(key === "all" ? "" : key)}>{tr(text)}</button>)}
    </div>
    {!items.length && <div className="shop-panel shop-empty"><ReceiptText /><p>{tr("暂无订单")}</p></div>}
    {items.map(o => <article className="shop-panel shop-order" key={o.id}>
      <div>
        <strong>{title(o.product)}　{money(o.product.price_fen)}</strong>
        <p>{source(o.product)} · {new Date(o.created * 1000).toLocaleString()}</p>
        <small>{tr("订单号 {0}", o.id)}</small>
      </div>
      {o.status === "pending" ? <>
        <strong>{tr("待支付")}{o.expires > 0 && <small>{tr("{0} 分钟后关闭", Math.max(1, Math.ceil((o.expires - now) / 60)))}</small>}</strong>
        <button disabled={busy} onClick={() => cancel(o.id)}>{tr("取消订单")}</button>
        <button disabled>{tr("支付暂未开放")}</button>
      </> : <small>{tr(o.status === "expired" ? "已过期" : "已取消")}</small>}
    </article>)}
  </>;
}

export function ServiceCenter({ onLicense, onConfirm }) {
  const [tab, setTab] = useState("shop");
  const [selected, select] = useState("");
  const [category, setCategory] = useState("");
  const [search, setSearch] = useState("");
  const [generation, reload] = useState(0);
  const [state, setState] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [linking, setLinking] = useState(false);
  const [now, setNow] = useState(() => Date.now() / 1000);
  useEffect(() => {
    const tick = () => setNow(Date.now() / 1000);
    const timer = setInterval(tick, 15000);
    document.addEventListener("visibilitychange", tick);
    return () => { clearInterval(timer); document.removeEventListener("visibilitychange", tick); };
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    loadStore(controller.signal).then(data => {
      if (!controller.signal.aborted) setState(data);
    });
    return () => controller.abort();
  }, [generation]);

  function refresh(message = "") {
    setLinking(false);
    setState(null);
    setError(message);
    reload(n => n + 1);
  }

  const { products, categories = [], username, orders = [], account_expires: expiry, disabled } = state || {};
  const groups = categories.filter(c => products?.some(p => p.category === c.id));
  const current = groups.some(c => c.id === category) ? category : "";
  const filtered = (products || []).filter(p => (!current || p.category === current) &&
    [title(p), p.description, source(p)].join(" ").toLowerCase().includes(search.trim().toLowerCase()));
  const plan = filtered.find(p => p.id === selected) || filtered[0];
  const history = orders.map(o => o.status === "pending" && o.expires && o.expires <= now ? { ...o, status: "expired" } : o);
  const pending = history.filter(o => o.status === "pending");
  const existing = pending.find(o => o.product.id === plan?.id);
  const active = expiry > now;
  function showTab(next) {
    setLinking(false);
    setError("");
    setTab(next);
  }
  async function submit(action, target, revision) {
    if (busy) return;
    if (action === "cancel" && !await onConfirm({
      title: tr("取消订单？"), body: tr("取消后重新下单将使用最新售价。"), confirm: tr("取消订单"),
    })) return;
    setBusy(true);
    setError("");
    try {
      const result = await api(endpoint, { action, username, target, revision });
      setState({ ...state, orders: result.orders, account_expires: result.account_expires });
      setTab("orders");
    } catch (e) {
      if (e.status === 409) refresh(tr("商品或账户已变更，请重新确认订单。"));
      else setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  const login = <button className="primary" onClick={() => setLinking(true)}>{tr("登录或注册 CCBox 账户")}</button>;
  const retry = <button onClick={() => refresh()}>{tr("重试")}</button>;
  const unavailable = disabled ? <p>{tr("当前构建无需激活。")}</p> : state?.error ? retry : !username ? login : null;
  return <div className="service-center">
    <div className="shop-tools">
      <button aria-pressed={tab === "shop"} disabled={busy} onClick={() => showTab("shop")}><Store size={16} />{tr("服务商城")}</button>
      <button aria-pressed={tab === "orders"} disabled={busy} onClick={() => showTab("orders")}>
        <ReceiptText size={16} />{tr("我的订单")}{pending.length > 0 && <b>{pending.length}</b>}
      </button>
      <span />
      <button onClick={onLicense}><KeyRound size={16} />{tr("兑换激活码")}</button>
      <button aria-label={tr("刷新")} title={tr("刷新")} disabled={busy || !state} onClick={() => refresh()}><RefreshCw size={16} /></button>
    </div>
    {(error || state?.error) && <p role="alert">{error || state.error}</p>}
    {!state ? <p role="status">{tr("正在读取…")}</p> :
      linking ? <div className="shop-panel">
        <button onClick={() => setLinking(false)}><ArrowLeft size={16} />{tr("返回")}</button>
        <OnlineAccountSettings onLinked={() => refresh()} />
      </div> :
      tab === "orders" ? unavailable ? <div className="shop-panel shop-empty">{unavailable}</div> :
        <Orders orders={history} busy={busy} now={now} cancel={id => submit("cancel", id)} /> :
      <>
        <div className="shop-hero">
          <div><h2>{tr("CCBox 服务商城")}</h2>
            <p>{active ? tr("账户授权有效至 {0}，续费时长将自动叠加。", date(expiry)) : tr("选购 CCBox 授权与数字服务")}</p>
          </div>
          <img alt="" src={art} />
        </div>
        {!products?.length ? <div className="shop-panel shop-empty"><Package /><p>{products ? tr("暂无在售商品") : tr("无法读取商品，请检查网络后重试。")}</p>{retry}</div> :
          <>
            <div className="shop-filters">
              <div className="shop-cats">
                <button aria-pressed={!current} disabled={busy} onClick={() => setCategory("")}>{tr("全部")}</button>
                {groups.map(c => <button key={c.id} aria-pressed={current === c.id} disabled={busy} onClick={() => setCategory(c.id)}>
                  {c.id === "licenses" && c.name === "软件授权" ? tr("软件授权") : c.name}</button>)}
              </div>
              <label><Search size={15} /><input type="search" value={search} disabled={busy} onChange={e => setSearch(e.target.value)}
                aria-label={tr("搜索商品")} placeholder={tr("搜索商品")} /></label>
            </div>
            {!plan ? <div className="shop-panel shop-empty"><Search /><p>{tr("没有匹配的商品")}</p>
              <button onClick={() => { setCategory(""); setSearch(""); }}>{tr("清除筛选")}</button></div> :
              <div className="shop-grid">
                <div className="shop-plans">{filtered.map(p =>
                  <ProductCard key={p.id} product={p} active={p === plan} busy={busy} onClick={() => select(p.id)} />)}</div>
                <section className="shop-panel shop-summary">
                  <h3><ReceiptText size={18} />{tr(existing ? "待支付" : "确认订单")}</h3>
                  <dl>
                    <dt>{tr("商品")}</dt><dd>{title(plan)}</dd>
                    <dt>{tr("购买账户")}</dt><dd>{username || tr("未登录")}</dd>
                    {plan.days > 0 && <><dt>{tr("授权时长")}</dt><dd>{tr("{0} 天", plan.days)}</dd></>}
                    {plan.days > 0 && username && !state.error && !existing && <><dt>{tr("预计到期日")}</dt>
                      <dd>{date(Math.max(expiry || 0, now) + plan.days * 86400)}</dd></>}
                  </dl>
                  {plan.description && <p className="shop-description">{plan.description}</p>}
                  <div className="shop-total">{tr("合计")}<b>{money(existing?.product.price_fen ?? plan.price_fen)}</b></div>
                  <p>{existing ? tr("该套餐已有 {0} 的待支付订单。取消后可重新下单。", money(existing.product.price_fen)) :
                    tr("支付暂未开放。订单保留 30 分钟，提交不会扣款或发货。")}</p>
                  {unavailable || (existing ? <button className="primary" onClick={() => showTab("orders")}>{tr("查看待支付订单")}</button> :
                    <button className="primary" disabled={busy} onClick={() => submit("create", plan.id, plan.revision)}>
                      {tr(busy ? "正在提交…" : "提交订单")}
                    </button>)}
                </section>
              </div>}
          </>}
      </>}
  </div>;
}
