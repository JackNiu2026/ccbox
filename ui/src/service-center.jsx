import React, { useEffect, useState } from "react";
import { ArrowLeft, Check, KeyRound, ReceiptText, RefreshCw, Store } from "lucide-react";
import { api } from "./api";
import { OnlineAccountSettings } from "./account";
import { translate as tr } from "./message-catalog.mjs";
import logo from "./logo.svg";
import "./service-center.css";

const money = fen => "¥" + (fen / 100).toFixed(2).replace(/\.00$/, "");
const title = product => tr("{0} 天授权", product.days);
const date = seconds => new Date(seconds * 1000).toLocaleDateString();
const endpoint = "/account/store";

async function loadStore(signal) {
  const get = (path, body) => api(path, body, undefined, {}, { signal });
  const [catalog, license] = await Promise.allSettled([get(endpoint), get("/desktop-license")]);
  const data = {
    products: catalog.value?.products,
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

export function ServiceCenter({ onLicense, onConfirm }) {
  const [tab, setTab] = useState("shop");
  const [selected, select] = useState("");
  const [generation, reload] = useState(0);
  const [state, setState] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [linking, setLinking] = useState(false);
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

  const { products, username, orders = [], account_expires: expiry, disabled } = state || {};
  const plan = products?.find(p => p.id === selected) || products?.[0];
  const pending = orders.filter(o => o.status === "pending");
  const existing = pending.find(o => o.product.id === plan?.id);
  const active = expiry * 1000 > Date.now();
  function showTab(next) {
    setLinking(false);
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
  return <div className="service-center">
    <div className="shop-tools">
      <button aria-pressed={tab === "shop"} disabled={busy} onClick={() => showTab("shop")}><Store size={16} />{tr("授权商城")}</button>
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
      tab === "orders" ? <div className="shop-panel">
        <h3>{username || tr("我的订单")}</h3>
        {disabled ? <p>{tr("当前构建无需激活。")}</p> : state.error ? <button onClick={() => refresh()}>{tr("重试")}</button> :
          !username ? login : !orders.length ? <p>{tr("暂无订单")}</p> : orders.map(o =>
            <article key={o.id} className="shop-order">
              <div>
                <strong>CCBox · {title(o.product)}　{money(o.product.price_fen)}</strong>
                <p>{new Date(o.created * 1000).toLocaleString()}</p>
                <small>{tr("订单号 {0}", o.id)}</small>
              </div>
              {o.status === "pending" ? <>
                <strong>{tr("待支付")}</strong>
                <button disabled={busy} onClick={() => submit("cancel", o.id)}>{tr("取消订单")}</button>
                <button disabled>{tr("支付暂未开放")}</button>
              </> : <small>{tr("已取消")}</small>}
            </article>)}
      </div> :
      !plan ? <div className="shop-panel"><p>{products ? tr("暂无在售商品") : tr("无法读取商品，请检查网络后重试。")}</p>
        <button onClick={() => refresh()}>{tr("重试")}</button></div> :
      <div className="shop-grid">
        <section className="shop-panel">
          <h3><img src={logo} alt="" width="32" height="32" />{tr("CCBox 账户授权")}</h3>
          <p>{tr("选择授权时长。续费从现有账户授权到期后开始，不自动续费。")}</p>
          <div className="shop-plans">
            {products.map(p => <button key={p.id} disabled={busy} aria-pressed={p === plan} onClick={() => select(p.id)}>
              <strong>{title(p)}</strong>
              <i>{p === plan && <Check size={13} strokeWidth={3} />}</i>
              <b>{money(p.price_fen)}</b>
              {p.price_fen >= p.days && <small>{tr("约 {0} / 天", money(p.price_fen / p.days))}</small>}
            </button>)}
          </div>
        </section>
        <section className="shop-panel shop-summary">
          <h3>{tr(existing ? "待支付" : "确认订单")}</h3>
          <dl>
            <dt>{tr("授权账户")}</dt><dd>{username || tr("未登录")}</dd>
            <dt>{tr("授权时长")}</dt><dd>{title(plan)}</dd>
            {active && <><dt>{tr("当前到期日")}</dt><dd>{date(expiry)}</dd></>}
            {username && !state.error && !existing && <><dt>{tr("预计到期日")}</dt>
              <dd>{date(Math.max(expiry, Date.now() / 1000) + plan.days * 86400)}</dd></>}
          </dl>
          <div className="shop-total">{tr("合计")}<b>{money(existing?.product.price_fen ?? plan.price_fen)}</b></div>
          <p>{disabled ? tr("当前构建无需激活。") : existing ?
            tr("该套餐已有 {0} 的待支付订单。取消后可重新下单。", money(existing.product.price_fen)) :
            tr("在线支付暂未开放。提交订单不会扣款或延长授权。")}</p>
          {!disabled && (state.error ? <button onClick={() => refresh()}>{tr("重试")}</button> :
            !username ? login : existing ? <button className="primary" onClick={() => setTab("orders")}>{tr("查看待支付订单")}</button> :
              <button className="primary" disabled={busy} onClick={() => submit("create", plan.id, plan.revision)}>
                {tr(busy ? "正在提交…" : "提交订单")}
              </button>)}
        </section>
      </div>}
  </div>;
}
