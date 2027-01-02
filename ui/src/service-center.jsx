import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  ArrowLeft,
  ExternalLink,
  X,
  Boxes,
  CalendarDays,
  Check,
  FlaskConical,
  ScanLine,
  Package,
  Search,
  KeyRound,
  ReceiptText,
  RefreshCw,
  Store,
  BadgeCheck,
  CircleHelp,
} from "lucide-react";
import { checkoutRequest, orderDelay } from "./checkout-state.mjs";
import { api, native } from "./api";
import { runtimeURL } from "./client-context.mjs";
import { LicenseSummary } from "./desktop-license";
import { OnlineAccountSettings, useAccount } from "./account";
import { translate as tr } from "./message-catalog.mjs";
import art from "./store-art.svg";
import "./service-center.css";
import { Promotions } from "./promotions";
import { showRecommendations } from "./promotion-state.mjs";

const money = (fen) => "¥" + (fen / 100).toFixed(2).replace(/\.00$/, "");
const source = (p) => tr(p.kind === "partner" ? "合作供货" : "CCBox 自营");
const title = (product) => product.name || tr("{0} 天授权", product.days);
const date = (seconds) => new Date(seconds * 1000).toLocaleDateString();
const endpoint = "/account/store";
const labels = {
  checking: "支付核对中",
  paid: "已支付",
  review: "退款审核中",
  refunded: "已退款",
  refunding: "退款处理中",
  processing: "交付中",
  expired: "已过期",
  cancelled: "已取消",
  exception: "待人工复核",
};
const activationLabel = (expiry, now) => (expiry > now ? "立即续费" : expiry ? "恢复授权" : "立即开通");
const serverOffset = (seconds) => (seconds ? seconds - Date.now() / 1000 : 0);

async function loadStore(signal, showCatalog, showLicense) {
  const get = (path, body) => api(path, body, undefined, {}, { signal });
  const catalog = get(endpoint).then((result) => {
    const data = {
      products: result.products,
      categories: result.categories || [],
      recommended: result.recommended,
      paused: result.paused,
      mock_payments: result.mock_payments,
      alipay_payments: result.alipay_payments,
      alipay_embed: result.alipay_embed,
      wechat_payments: result.wechat_payments,
      offset: serverOffset(result.server_time),
    };
    showCatalog({ ...data, accountPending: true });
    return data;
  }).catch(() => ({ offset: 0 }));

  // Orders depend on the signed-in identity, but never on catalog latency.
  const account = {};
  try {
    const license = await get("/desktop-license");
    if (!signal.aborted) showLicense(license);
    account.disabled = license.state === "disabled";
    account.username = license.account;
    if (account.username && !signal.aborted) {
      const result = await get(endpoint, { action: "list", username: account.username });
      account.orders = result.orders;
      account.account_expires = result.account_expires;
      account.mock_payments = result.mock_payments;
      account.alipay_payments = result.alipay_payments;
      // Older order responses can omit the capability advertised by the catalog.
      if (result.alipay_embed != null) account.alipay_embed = result.alipay_embed;
      account.wechat_payments = result.wechat_payments;
      account.sync_pending = result.sync_pending;
      account.events = result.events || [];
      account.offset = serverOffset(result.server_time);
    }
  } catch (e) {
    account.error = e.message;
    if (e.status === 429) account.retryAfter = e.retryAfter || 4;
  }
  return { ...await catalog, ...account };
}

function ProductCard({ product: p, active, busy, onClick, recommended, weekly }) {
  const Icon = p.days ? CalendarDays : p.kind === "partner" ? Boxes : Package;
  const saving = weekly && p.days === 30 && Math.round(100 * (1 - (p.price_fen * 7) / (weekly.price_fen * 30)));
  return (
    <button type="button" disabled={busy} onClick={onClick} aria-pressed={active}>
      <span className="shop-card-head">
        <i>
          <Icon size={20} />
        </i>
        {source(p)}
        {recommended && <em>{tr("推荐")}</em>}
        <span>{active && <Check size={13} strokeWidth={3} />}</span>
      </span>
      <strong>{title(p)}</strong>
      <small>
        {p.description || (p.days ? tr(p.days === 7 ? "短期项目 · 完整功能" : "日常使用 · 完整功能") : tr("查看商品详情"))}
      </small>
      {saving > 0 && <small className="shop-saving">{tr("比 7 天套餐日均省 {0}%", saving)}</small>}
      <span className="shop-price">
        <b>{money(p.price_fen)}</b>
        {p.days && p.price_fen >= p.days && <small>{tr("约 {0} / 天", money(p.price_fen / p.days))}</small>}
      </span>
    </button>
  );
}

const canSimulate = (enabled, p) => enabled && ["own", "partner", "license"].includes(p.kind);

function AlipayFrame({ ticket }) {
  return <iframe className="shop-alipay-frame" title={tr("支付宝付款二维码")}
    src={runtimeURL("/account/alipay-frame/" + ticket)} referrerPolicy="no-referrer" />;
}

function InlineAlipay({ ticket }) {
  const slot = useRef(null);
  const [status, setStatus] = useState("loading");
  useEffect(() => {
    const element = slot.current;
    element.scrollIntoView({ block: "nearest" });
    let disposed = false, last = "", animation = 0;
    const send = (operation, rect = {}) => native("alipayCheckout", { ticket, operation, ...rect });
    let failed = false;
    const fail = (reason) => {
      if (disposed || failed) return;
      failed = true;
      setStatus(reason === "placement" ? "placement" : "load");
      send("close").catch(() => {});
    };
    function measure() {
      animation = 0;
      if (disposed || failed) return;
      const { x, y, width, height } = element.getBoundingClientRect();
      if (width > 0 && height > 0 && (width < 208 || height < 208 || width > 244 || height > 244)) {
        fail("placement");
        return;
      }
      const visible = !document.hidden && x >= 0 && y >= 0 && x + width <= innerWidth && y + height <= innerHeight &&
        width >= 208 && height >= 208 &&
        [x+10, x+width/2, x+width-10].every(px => [y+10, y+height/2, y+height-10].every(py =>
          document.elementFromPoint(px, py) === element));
      const rect = { x, y, width, height, dpr: window.devicePixelRatio };
      const key = visible ? JSON.stringify(rect) : "hide";
      if (key === last) return;
      last = key;
      send(visible ? "place" : "hide", rect).then(ok => { if (!ok) fail("placement"); }).catch(() => fail("placement"));
    }
    function schedule() {
      if (failed || disposed) return;
      if (document.hidden) {
        if (animation) cancelAnimationFrame(animation);
        measure();
      } else if (!animation) animation = requestAnimationFrame(measure);
    }
    const events = ["resize", "scroll", "visibilitychange", "pagehide"];
    for (const event of events) window.addEventListener(event, schedule, true);
    const timer = setInterval(schedule, 200);
    send("open").then(ok => {
      if (!ok) fail();
      else if (!disposed && !failed) setStatus("ready");
    }).catch(fail);
    schedule();
    return () => {
      disposed = true;
      for (const event of events) window.removeEventListener(event, schedule, true);
      clearInterval(timer);
      cancelAnimationFrame(animation);
      if (!failed) send("close").catch(() => {});
    };
  }, [ticket]);
  // The wrapper is bound to the same unlocked account and pending order.
  // Reusing it neither creates a second payment nor invokes the system browser.
  if (status === "placement" || status === "load") return <>
    <AlipayFrame ticket={ticket} />
    <small role="status">{tr(status === "placement" ? "原生收银台定位失败，已切换到页内展示。" : "原生收银台加载失败，已切换到页内展示。")}</small>
  </>;
  return (
    <div className="shop-alipay-frame shop-alipay-native" ref={slot} data-ready={status === "ready"}
      role="img" aria-label={tr("支付宝付款二维码")}>
      {status === "loading" && tr("正在生成…")}
    </div>
  );
}

function Checkout({ inline, error, denied, alipay, embed, wechat, qr, frame, order, username, busy, expiry, pendingSync, onBack, onPay, onOpenQR, onSync, offset }) {
  const paid = order.status === "paid";
  const panel = useRef(null);
  const dialog = useRef(null);
  const [choice, choose] = useState("");
  const dual = wechat && alipay && !order.native_started && !order.pay_channel && !qr && !frame;
  const channel = order.payment?.channel || order.pay_channel || (dual ? choice : alipay ? "alipay" : wechat ? "wechat" : "mock");
  const isAli = channel === "alipay";
  const isWeChat = channel === "wechat";
  const popup = (isAli || isWeChat) && (alipay || wechat);
  useLayoutEffect(() => {
    if (!popup) {
      if (inline) panel.current?.scrollIntoView({ block: "nearest" });
      return;
    }
    const node = dialog.current;
    node.showModal();
    return () => node.close();
  }, [popup, inline]);
  const browserOnly = isAli && !embed && !qr && !frame;
  const [clock, setClock] = useState(Date.now);
  useEffect(() => {
    if (paid) return;
    const timer = setInterval(() => setClock(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [paid]);
  const remaining = Math.max(0, order.expires - Math.floor(Math.max(order.created || 0, clock / 1000 + offset)));
  // Do not bind a new order until the buyer has chosen between enabled providers.
  const requested = useRef(false);
  useEffect(() => {
    if (requested.current || busy || dual || qr || frame || remaining < 65 || order.status !== "pending") return;
    if (!(isAli && alipay && embed) && !(isWeChat && wechat)) return;
    requested.current = true;
    onPay(channel, isAli ? "embed" : undefined);
  }, [busy, dual, embed, channel, isAli, isWeChat, alipay, wechat, qr, frame, remaining, order.status, onPay]);
  function selectChannel(method) {
    choose(method);
    requested.current = true;
    if (method === "wechat" || embed) onPay(method, method === "alipay" ? "embed" : undefined);
  }
  const countdown = [Math.floor(remaining / 60), remaining % 60].map((n) => String(n).padStart(2, "0")).join(":");
  const compact = popup || inline;
  const content = (
    <section ref={panel} className={compact ? "shop-panel shop-checkout shop-inline" : "shop-panel shop-checkout"}
      aria-label={wechat || alipay ? tr("扫码支付") : tr("模拟支付")}>
      {compact ? (
        <div className="shop-inline-summary">
          <div className="shop-total"><strong>{title(order.product)}</strong><b>{money(order.product.price_fen)}</b></div>
          <small>{tr("购买账户")} · {username}</small>
          {!inline && <small>{tr("订单号 {0}", order.id)}</small>}
          {order.product.days > 0 && <small>{tr(paid ? "授权有效至" : "预计到期日")} · {date(paid ? expiry : Math.max(expiry || 0, clock / 1000 + offset) + order.product.days * 86400)}</small>}
        </div>
      ) : <div className="shop-ticket">
        <span>
          {wechat || alipay ? <ScanLine size={15} /> : <FlaskConical size={15} />}
          {tr(dual && !channel ? "支付方式" : isAli ? "支付宝" : isWeChat ? "微信支付" : "模拟支付")}
        </span>
        <strong>{title(order.product)}</strong>
        <b>{money(order.product.price_fen)}</b>
        <dl>
          <dt>{tr("购买账户")}</dt>
          <dd>{username}</dd>
          {order.product.days > 0 && (
            <>
              <dt>{tr(paid ? "授权有效至" : "预计到期日")}</dt>
              <dd>{date(paid ? expiry : Math.max(expiry || 0, clock / 1000 + offset) + order.product.days * 86400)}</dd>
            </>
          )}
        </dl>
        <small>{tr("订单号 {0}", order.id)}</small>
      </div>}
      <div className="shop-methods">
        {error && <p role="alert">{error}</p>}
        {paid ? (
          <div role="status">
            <i>
              <Check size={24} />
            </i>
            <h3>{tr(order.delivery ? "模拟交付完成" : pendingSync ? "已支付" : "授权已生效")}</h3>
            {order.delivery && <small>{tr("测试凭证 {0}", order.delivery)}</small>}
            <p>{tr(pendingSync ? "本机授权正在同步，无需再次支付。" : isAli ? "支付宝付款成功，授权已更新。" : isWeChat ? "微信付款成功，授权已更新。" : "测试账户已更新，本次未扣款。")}</p>
            <small>{tr("支付流水 {0}", order.payment.id)}</small>
          </div>
        ) : wechat || alipay ? (
          <div className="shop-wechat">
            {dual && remaining >= 65 && order.status === "pending" && (
              <div className="shop-channels">
                <button disabled={busy || denied === "wechat"} aria-pressed={isWeChat} onClick={() => selectChannel("wechat")}>{tr("微信支付")}</button>
                <button disabled={busy || denied === "alipay"} aria-pressed={isAli} onClick={() => selectChannel("alipay")}>{tr("支付宝")}</button>
              </div>
            )}
            {(!denied || denied !== channel) && <h3>{tr(!channel ? "选择支付方式" : browserOnly ? "支付宝电脑网站支付" : isAli ? "支付宝扫码支付" : "微信扫码支付")}<small>{remaining ? countdown : tr("支付核对中")}</small></h3>}
            {["checking", "processing"].includes(order.status) || !remaining ? (
              <p role="status">{tr("正在核对支付结果，请勿重复付款。")}</p>
            ) : !channel ? (
              <p>{tr(remaining < 65 ? "订单即将过期，请返回订单" : "核对账户和金额后，点击微信支付或支付宝显示付款码。")}</p>
            ) : isAli && !alipay ? (
              <p role="status">{tr("支付宝已暂停。已付款请刷新订单，切勿重复支付。")}</p>
            ) : isWeChat && !wechat ? (
              <>
                <p role="status">{tr("微信支付已暂停。已付款请刷新订单，切勿重复支付。")}</p>
                <button disabled={busy} onClick={onSync}>{tr("刷新支付状态")}</button>
              </>
            ) : browserOnly ? (
              <>
                <p role="status">{tr(order.native_started ? "请在浏览器完成支付，付款后将自动更新授权。请勿重复付款。" : "确认账户和金额后，在系统浏览器打开支付宝收银台。")}</p>
                <button className="primary" disabled={busy || !alipay || remaining < 65} onClick={() => onPay(channel, "browser")}>
                  {tr(remaining < 65 ? "订单即将过期，请返回订单" : "在浏览器中打开支付宝")}
                </button>
                <button disabled={busy} onClick={onSync}>{tr("刷新支付状态")}</button>
              </>
            ) : frame && isAli ? (
              <>
                {window.ccboxAlipayInline
                  ? <InlineAlipay key={frame} ticket={frame} />
                  : <AlipayFrame ticket={frame} />}
                <button disabled={busy} onClick={onSync}>{tr("刷新支付状态")}</button>
              </>
            ) : denied === channel ? (
              <button disabled={busy} onClick={onSync}>{tr("刷新支付状态")}</button>
            ) : qr ? (
              <>
                <img width="208" height="208" alt={tr(isAli ? "支付宝付款二维码" : "微信付款二维码")} src={"data:image/png;base64," + qr} />
                <p role="status">{tr(isAli ? "打开支付宝扫一扫，付款后将自动更新授权。" : "打开微信扫一扫，付款后将自动更新授权。")}</p>
                <button disabled={busy} onClick={onSync}>{tr("刷新支付状态")}</button>
              </>
            ) : (
              <>
                <p>{tr("请核对购买账户和金额。付款后授权将发放到该账户。")}</p>
                <button className="primary" disabled={busy || !(isAli ? alipay : wechat) || remaining < 65} onClick={() => onPay(channel, isAli ? "embed" : undefined)}>
                  {tr(busy ? "正在生成…" : remaining < 65 ? "订单即将过期，请返回订单" : isAli ? "生成支付宝付款码" : "生成微信付款码")}
                </button>
              </>
            )}
            {order.status === "pending" && (qr || frame) && denied !== channel && (isAli ? alipay : wechat) && (
              <button className="shop-browser-link" disabled={busy || remaining < 65}
                onClick={() => qr ? onOpenQR(channel) : onPay("alipay", "browser", true)}>
                <ExternalLink size={15} />{tr("在浏览器中打开")}
              </button>
            )}
          </div>
        ) : (
          <>
            <h3>
              {tr("支付方式")}
              <small>{remaining ? countdown : tr("已过期")}</small>
            </h3>
            <div className="shop-method">
              <Check size={16} />
              {tr("模拟支付")}
            </div>
            <div className="shop-reserved">
              <button disabled>{tr("微信支付")}</button>
              <button disabled>{tr("支付宝")}</button>
            </div>
            <p>{tr("仅用于测试，不会扣款。授权仅在本次测试环境有效。")}</p>
          </>
        )}
        {!paid && !wechat && !alipay && (
          <button className="primary" disabled={busy || !remaining} onClick={onPay}>
            {tr(busy ? "正在提交…" : "确认模拟支付")}
          </button>
        )}
        {paid && pendingSync && (
          <button className="primary" disabled={busy} onClick={onSync}>
            {tr("同步授权")}
          </button>
        )}
        <button className={paid && !pendingSync ? "primary" : ""} disabled={busy} onClick={onBack}>
          {tr(paid ? "查看订单" : "返回订单")}
        </button>
      </div>
    </section>
  );
  if (!popup) return content;
  return (
    <dialog ref={dialog} className="shop-pay-dialog" aria-label={tr(isAli ? "支付宝" : "微信支付")}
      onCancel={event => { event.preventDefault(); if (!busy) onBack(); }}>
      <button className="shop-pay-close" aria-label={tr("关闭")} disabled={busy} onClick={onBack}><X size={18} /></button>
      {content}
    </dialog>
  );
}

function Orders({ online, orders, busy, cancel, now, mock, checkout, refund, expiry }) {
  const [filter, setFilter] = useState("");
  const items = orders.filter((o) => !filter || o.status === filter || (filter === "pending" && ["checking", "processing"].includes(o.status)));
  return (
    <>
      <div className="shop-cats">
        {Object.entries({
          all: "全部",
          pending: "待支付",
          paid: "已支付",
          review: "退款审核中",
          refunded: "已退款",
          cancelled: "已取消",
          expired: "已过期",
        }).map(([key, text]) => (
          <button key={key} aria-pressed={(filter || "all") === key} onClick={() => setFilter(key === "all" ? "" : key)}>
            {tr(text)}
          </button>
        ))}
      </div>
      <small>{tr("显示最近 50 笔订单及更早的待支付、核对中、交付中和退款处理中的订单。")}</small>
      {!items.length && (
        <div className="shop-panel shop-empty">
          <ReceiptText />
          <p>{tr("暂无订单")}</p>
        </div>
      )}
      {items.map((o) => (
        <article className="shop-panel shop-order" key={o.id}>
          <div>
            <strong>
              {title(o.product)}　{money(o.product.price_fen)}
            </strong>
            <p>
              {source(o.product)} · {new Date(o.created * 1000).toLocaleString()}
            </p>
            <small>{tr("订单号 {0}", o.id)}</small>
            {o.payment && <small>{tr("支付流水 {0}", o.payment.id)}</small>}
            {o.delivery && <small>{tr("测试凭证 {0}", o.delivery)}</small>}
            {o.payment?.refund_fen > 0 && <small>{tr("退款金额 {0}", money(o.payment.refund_fen))}</small>}
            {o.after_sale === "denied" && <small>{tr("退款未通过，请联系客服")}</small>}
          </div>
          {o.status === "pending" ? (
            <>
              <strong>
                {tr("待支付")}
                {o.expires > 0 && <small>{tr("{0} 分钟后关闭", Math.max(1, Math.ceil((o.expires - now) / 60)))}</small>}
              </strong>
              <button disabled={busy} onClick={() => cancel(o.id)}>
                {tr("取消订单")}
              </button>
              {canSimulate(mock, o.product) || (online && o.product.kind === "license") ? (
                <button className="primary" disabled={busy} onClick={() => checkout(o.id)}>
                  {tr("继续支付")}
                </button>
              ) : (
                <button disabled>{tr("支付暂未开放")}</button>
              )}
            </>
          ) : (
            <>
              <strong>
                <span>{tr(labels[o.status] || "待人工复核")}</span>
                <small>{o.payment?.channel === "alipay" ? tr("支付宝") : o.payment?.channel === "wechat" ? tr("微信支付") : o.payment?.channel === "mock" && tr("模拟支付")}</small>
              </strong>
              {o.refund_preview_fen > 0 &&
                o.status === "paid" &&
                !o.after_sale &&
                o.payment?.channel === "mock" &&
                (!o.product.days || (expiry === o.payment.granted_until && expiry - now >= 86400)) && (
                  <button disabled={busy} onClick={() => refund(o.id)}>
                    {tr("申请退款")}
                  </button>
                )}
            </>
          )}
        </article>
      ))}
    </>
  );
}

function Services({ state, now, onBuy }) {
  const expiry = state.account_expires;
  return (
    <div className="shop-services">
      <section className="shop-panel">
        <h3>
          <BadgeCheck size={18} />
          {tr("CCBox 账户授权")}
        </h3>
        <strong>{state.username}</strong>
        <p>{expiry > now ? tr("有效期至 {0}", date(expiry)) : tr(expiry ? "已过期" : "尚未开通")}</p>
        <button className="primary" onClick={onBuy}>
          {tr("查看授权套餐")}
        </button>
      </section>
      <section className="shop-panel">
        <h3>{tr("授权记录")}</h3>
        <small>{tr("仅显示最近 50 条授权记录。")}</small>
        {!state.events?.length && <p>{tr("暂无授权记录")}</p>}
        {state.events?.map((event, i) => (
          <div className="shop-event" key={i}>
            <strong>
              {tr(
                {
                  code: "激活码兑换",
                  shop: event.seconds > 0 ? "商城购买" : "商城退款",
                  admin: "后台调整",
                  legacy: "设备授权转入",
                }[event.source] || "授权更新",
              )}
            </strong>
            <small>{new Date(event.time * 1000).toLocaleString()}</small>
            <span>{tr("有效期至 {0}", date(event.expires))}</span>
          </div>
        ))}
      </section>
    </div>
  );
}

function Help({ mock, wechat, alipay }) {
  return (
    <section className="shop-panel shop-help">
      <h3>{tr("购买与激活")}</h3>
      <p>{tr(alipay && wechat ? "支持微信和支付宝扫码续费，付款后自动更新授权。" : alipay ? "授权支持支付宝付款或激活码兑换。售后请联系 QQ 客服 40369953，仅提供订单号。" : wechat ? "授权支持微信扫码支付，也可使用激活码兑换。微信订单售后请联系 QQ 客服 40369953，仅提供订单号。" : "在线支付暂未开放。请联系 QQ 客服 40369953 购买激活码，在购买账户中兑换。")}</p>
      <h3>{tr("续费与售后")}</h3>
      <p>{tr("提前续费将累加时长。已过期的授权从开通当天重新计算。")}</p>
      <p>
        {mock
          ? tr("模拟订单可在我的订单申请退款。外部购买请联系原渠道，仅提供订单号，不要发送激活码或密码。")
          : tr("外部购买请联系原渠道，仅提供订单号，不要发送激活码或密码。")}
      </p>
    </section>
  );
}

export function ServiceCenter({ licenseRevision, onLicense, onConfirm }) {
  const [tab, setTab] = useState("shop");
  const [selected, select] = useState("");
  const [checkoutId, checkout] = useState("");
  const [category, setCategory] = useState("");
  const [search, setSearch] = useState("");
  const [generation, reload] = useState(0);
  const [license, setLicense] = useState(null);
  const [state, setState] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [linking, setLinking] = useState(false);
  const [denial, setDenial] = useState(null);
  const [localNow, setNow] = useState(() => Date.now() / 1000);
  const now = localNow + (state?.offset || 0);
  useEffect(() => {
    const tick = () => setNow(Date.now() / 1000);
    const timer = setInterval(tick, 15000);
    document.addEventListener("visibilitychange", tick);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", tick);
    };
  }, []);
  // Every load owns its requests, including confirmations and delayed replies.
  const { account } = useAccount();
  const onlineUsername = account?.online_username;
  const session = useRef(null);
  useLayoutEffect(() => {
    const controller = new AbortController();
    session.current = controller;
    setBusy(false);
    checkout("");
    setLinking(false);
    setLicense(null);
    setState(null);
    const publish = data => {
      if (controller.signal.aborted) return;
      setNow(Date.now() / 1000);
      setState(data);
    };
    loadStore(controller.signal, publish, current => {
      setNow(Date.now() / 1000);
      setLicense(current);
    }).then(publish);
    return () => controller.abort();
  }, [generation, licenseRevision, onlineUsername]);

  function refresh(message = "") {
    session.current.abort();
    checkout("");
    setError(message);
    reload((n) => n + 1);
  }

  const { products, categories = [], username, orders = [], account_expires: expiry, disabled } = state || {};
  const groups = categories.filter((c) => products?.some((p) => p.category === c.id));
  const current = groups.some((c) => c.id === category) ? category : "";
  const filtered = (products || []).filter(
    (p) =>
      (!current || p.category === current) &&
      [title(p), p.description, source(p)].join(" ").toLowerCase().includes(search.trim().toLowerCase()),
  );
  const plan = filtered.find((p) => p.id === selected) || filtered.find((p) => p.id === state.recommended) || filtered[0];
  const weekly = products?.find((p) => p.id === "ccbox-7d");
  const mock = state?.mock_payments && !state.paused;
  const wechat = Boolean(state?.wechat_payments && !state.paused && !mock);
  const alipay = Boolean(state?.alipay_payments && !state.paused && !mock);
  const online = wechat || alipay;
  const history = orders.map((o) => (o.status === "pending" && o.expires && o.expires <= now ? { ...o, status: o.native_started || state.qr?.id === o.id ? "checking" : "expired" } : o));
  const pending = history.filter((o) => o.status === "pending");
  const paying = history.find((o) => o.id === checkoutId && (o.status === "pending" || (online && ["processing", "checking"].includes(o.status)) || (o.status === "paid" && o.payment)));
  const tracking = (o) => ["checking", "processing"].includes(o.status) ||
    (o.status === "pending" && (o.native_started || state.qr?.id === o.id));
  const pollID = state?.retryAfter ? "retry" : state?.sync_pending ? (paying?.id || "sync") : !mock && (online || history.some(tracking))
    ? (paying && tracking(paying) ? paying.id : history.find(tracking)?.id || "")
    : "";
  useEffect(() => {
    if (!pollID || busy || !username) return;
    const controller = new AbortController();
    const lifetime = session.current.signal;
    let timer, retries = 0;
    const check = async () => {
      try {
        const result = await api(endpoint, { action: "list", username }, undefined, {}, { signal: controller.signal });
        if (controller.signal.aborted || lifetime.aborted) return;
        const item = result.orders?.find(o => o.id === pollID);
        setState(prev => prev?.username !== username ? prev : ({
          ...prev,
          error: "",
          retryAfter: undefined,
          orders: result.orders,
          account_expires: result.account_expires,
          sync_pending: result.sync_pending,
          events: result.events || [],
          alipay_payments: result.alipay_payments,
          alipay_embed: result.alipay_embed ?? prev.alipay_embed,
          wechat_payments: result.wechat_payments,
          offset: serverOffset(result.server_time),
        }));
        setNow(Date.now() / 1000);
        setError("");
        if (result.sync_pending) {
          timer = setTimeout(check, orderDelay(++retries));
          return;
        }
        retries = 0;
        if (item?.status === "paid" || pollID === "sync") window.dispatchEvent(new Event("ccbox-activated"));
        if (!item || !["pending", "checking", "processing"].includes(item.status)) return;
        if (item.status === "checking") {
          timer = setTimeout(check, orderDelay(5));
          return;
        }
      } catch (e) {
        if (controller.signal.aborted || lifetime.aborted) return;
        if (e.status === 409) {
          setState(null);
          checkout("");
          setError(tr("账户已切换，请重新确认订单。"));
          reload(n => n + 1);
          return;
        }
        setError(tr("状态暂时无法同步，正在重试。已付款请勿重复支付。"));
        timer = setTimeout(check, orderDelay(++retries, e.retryAfter));
        return;
      }
      timer = setTimeout(check, orderDelay(2));
    };
    timer = setTimeout(check, orderDelay(1, state?.retryAfter));
    return () => { controller.abort(); clearTimeout(timer); };
  }, [pollID, username, busy, generation, licenseRevision, onlineUsername, state?.retryAfter]);
  const checking = history.some((o) => o.product.id === plan?.id && ["checking", "processing"].includes(o.status));
  const existing = pending.find((o) => o.product.id === plan?.id);
  const summary = existing?.product || plan;
  const revised = existing && ["name", "days", "price_fen", "description"].some(key => summary[key] !== plan[key]);
  const payable = mock || (online && summary?.kind === "license");
  const active = expiry > now;
  function showTab(next) {
    checkout("");
    setLinking(false);
    setError("");
    setTab(next);
  }
  async function submit(action, target, revision, method, mode, verifyOrder = false) {
    const { signal } = session.current;
    if (busy || signal.aborted || !username) return;
    if (action === "refund") {
      const item = orders.find((o) => o.id === target);
      if (!item?.refund_preview_fen) return;
      const details = item.product.days
        ? tr("按未使用的完整天数试算，审核通过后扣回对应权益。本次为模拟退款。")
        : tr("审核通过后将撤回测试凭证。本次为模拟退款。");
      if (!(await onConfirm({
        title: tr("申请退款"),
        body: tr("预计退款 {0}，以提交时的金额为准。", money(item.refund_preview_fen)) + " " + details,
        confirm: tr("确认申请"),
      }))) return;
    }
    if (
      action === "cancel" &&
      !(await onConfirm({
        title: tr("取消订单？"),
        body: tr("取消后重新下单将使用最新售价。"),
        confirm: tr("取消订单"),
      }))
    )
      return;
    if (signal.aborted) return;
    setBusy(true);
    setError("");
    if (action === "list" || action === "create") setDenial(null);
    try {
      const channel = online && ["create", "pay", "open-qr"].includes(action)
        ? method || (alipay ? "alipay" : "wechat") : action === "pay" ? "mock" : undefined;
      const result = await checkoutRequest(body => api(endpoint, body, undefined, {}, { signal }),
        { action, username, target, revision, checkout: mode, channel }, signal, verifyOrder);
      if (signal.aborted) return;
      setState(prev => prev?.username !== username ? prev : ({
        ...prev,
        orders: result.orders,
        account_expires: result.account_expires,
        mock_payments: result.mock_payments,
        alipay_payments: result.alipay_payments,
        alipay_embed: result.alipay_embed ?? prev.alipay_embed,
        wechat_payments: result.wechat_payments,
        qr: action === "pay" && (result.alipay_qr || result.wechat_qr || result.alipay_frame)
          ? { id: target, channel, png: result.alipay_qr || result.wechat_qr, frame: result.alipay_frame }
          : action === "list" || action === "open-qr" || mode === "browser" ? prev.qr : null,
        sync_pending: result.sync_pending,
        events: result.events || [],
        offset: serverOffset(result.server_time),
      }));
      setNow(Date.now() / 1000);
      if (action === "create") checkout(result.orders.find((o) => o.status === "pending" && o.product.id === target)?.id || "");
      if (!result.sync_pending && (online ? result.orders.some(o => o.id === (target || checkoutId) && o.status === "paid") : action === "pay" || action === "list")) window.dispatchEvent(new Event("ccbox-activated"));
      if (!(online && tab === "shop" && (action === "create" || paying))) setTab("orders");
    } catch (e) {
      if (signal.aborted) return;
      if (e.status === 409) refresh(tr("商品或账户已变更，请重新确认订单。"));
      else if (e.status === 429) {
        setError(tr("订单请求频繁，稍后将自动查询，请勿重复付款。"));
        setState(prev => prev && ({ ...prev, retryAfter: e.retryAfter || 4 }));
      }
      else if (action === "open-qr" || (mode === "browser" && verifyOrder)) {
        setError(tr("未能确认浏览器已打开，请检查默认浏览器并刷新支付状态。已付款请勿重复支付。"));
      }
      else if (action !== "list" && (e.recovery === "order_accepted" || e.status >= 500 || !e.status)) {
        setTab("orders");
        refresh(tr(e.recovery === "order_accepted"
          ? "订单操作已受理，正在重新查询原订单。请勿重复提交。"
          : "订单结果待核对，正在重新查询。请勿重复下单或付款。"));
      }
      else if (action === "create" && e.status === 422 && wechat && !alipay) {
        refresh(tr("微信支付暂不可用，未创建订单，请稍后再试。"));
      }
      else if (action === "pay" && method === "wechat" && e.status === 422) {
        setDenial({ id: target, channel: method });
        setError(tr(alipay ? "微信支付未授权本次收款，未生成付款码。可在此订单改选支付宝。" : "微信支付未授权本次收款，未生成付款码。请联系商家。") + " (NO_AUTH)");
      }
      else if (action === "pay" && method === "alipay" && e.status === 422) {
        setDenial({ id: target, channel: method });
        setError(tr(wechat ? "支付宝未授权扫码收款，未生成付款码。可在此订单改选微信支付。" : "支付宝未授权扫码收款，请联系商家或选择其他支付方式"));
      }
      else if (action === "pay" && mode === "embed") setError(tr("未取得支付宝付款码，请在当前订单重试。已付款请刷新支付状态。"));
      else if (action === "pay") refresh(tr("支付结果待核对，请查看订单状态后再操作。"));
      else setError(e.message);
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  }
  const login = (
    <button className="primary" onClick={() => setLinking(true)}>
      {tr("登录或注册 CCBox 账户")}
    </button>
  );
  const retry = <button onClick={() => refresh()}>{tr("重试")}</button>;
  const unavailable = disabled ? <p>{tr("当前构建无需激活。")}</p> : state?.error ? retry : !username ? login : null;
  const paymentView = state?.qr && state.qr.id === paying?.id && state.qr.channel === paying.pay_channel ? state.qr : null;
  const checkoutPanel = paying && (online || mock) && !unavailable && (
    <Checkout
      key={paying.id}
      denied={denial?.id === paying.id ? denial.channel : null}
      inline={tab === "shop"}
      error={online ? error : ""}
      alipay={alipay}
      wechat={wechat}
      embed={state.alipay_embed}
      frame={/^[a-f0-9]{64}$/.test(paymentView?.frame || "") ? paymentView.frame : ""}
      qr={paymentView?.png}
      onOpenQR={channel => submit("open-qr", paying.id, undefined, channel)}
      order={paying}
      username={username}
      busy={busy}
      expiry={expiry}
      offset={state.offset}
      pendingSync={state.sync_pending}
      onPay={(method, mode, verifyOrder) => submit("pay", paying.id, undefined, online ? method : "mock", mode, verifyOrder)}
      onBack={() => showTab("orders")}
      onSync={() => submit("list")}
    />
  );
  const inlineCheckout = tab === "shop" && online && checkoutPanel && paying.product.id === plan?.id;
  return (
    <div className="service-center">
      <div className="shop-license">
        <BadgeCheck size={21} aria-hidden="true" />
        <div>
          {state?.error && !license ? <strong>{tr("授权无法验证")}</strong> :
            <LicenseSummary license={license} accountExpiry={expiry} now={now} />}
        </div>
        {!disabled && license?.state !== "disabled" && (
          <button type="button" className="shop-redeem" aria-haspopup="dialog" disabled={busy} onClick={onLicense}>
            <KeyRound size={17} />
            {tr("兑换激活码")}
          </button>
        )}
      </div>
      <div className="shop-tools">
        <button aria-pressed={tab === "shop"} disabled={busy} onClick={() => showTab("shop")}>
          <Store size={16} />
          {tr("服务商城")}
        </button>
        <button aria-pressed={tab === "orders"} disabled={busy} onClick={() => showTab("orders")}>
          <ReceiptText size={16} />
          {tr("我的订单")}
          {pending.length > 0 && <b>{pending.length}</b>}
        </button>
        <button aria-pressed={tab === "services"} disabled={busy} onClick={() => showTab("services")}>
          <BadgeCheck size={16} />
          {tr("我的服务")}
        </button>
        <button aria-pressed={tab === "help"} disabled={busy} onClick={() => showTab("help")}>
          <CircleHelp size={16} />
          {tr("帮助与售后")}
        </button>
        <span />
        <button aria-label={tr("刷新")} title={tr("刷新")} disabled={busy || !state} onClick={() => refresh()}>
          <RefreshCw size={16} />
        </button>
      </div>
      {(error || state?.error) && !(online && checkoutPanel && (inlineCheckout || tab === "orders")) && <p role="alert">{error || state.error}</p>}
      {tab === "shop" && !linking && (
        <div className="shop-hero">
          <div>
            <h2>{tr("CCBox 服务商城")}</h2>
            <p>{tr("选购 CCBox 授权与数字服务")}</p>
          </div>
          <img alt="" src={art} />
        </div>
      )}
      {!state || (state.accountPending && tab !== "shop") ? (
        <p role="status">{tr("正在读取…")}</p>
      ) : linking ? (
        <div className="shop-panel">
          <button onClick={() => setLinking(false)}>
            <ArrowLeft size={16} />
            {tr("返回")}
          </button>
          <OnlineAccountSettings onLinked={() => refresh()} />
        </div>
      ) : tab === "help" ? (
        <Help alipay={alipay} wechat={wechat} mock={state.mock_payments} />
      ) : tab === "services" ? (
        unavailable || (
          <Services
            state={state}
            now={now}
            onBuy={() => {
              select("");
              setSearch("");
              setCategory("licenses");
              showTab("shop");
            }}
          />
        )
      ) : tab === "orders" ? (
        unavailable ? (
          <div className="shop-panel shop-empty">{unavailable}</div>
        ) : checkoutPanel || (
          <>
            {state.sync_pending && <p role="alert">{tr("本机授权正在同步，无需再次支付。")}</p>}
            <Orders
              key={history.filter((o) => o.status === "review").length}
              orders={history}
              busy={busy}
              now={now}
              cancel={(id) => submit("cancel", id)}
              mock={mock}
              online={online}
              checkout={checkout}
              refund={(id) => submit("refund", id)}
              expiry={expiry}
            />
          </>
        )
      ) : (
        <>

          {!products?.length ? (
            <div className="shop-panel shop-empty">
              <Package />
              <p>{products ? tr("暂无在售商品") : tr("无法读取商品，请检查网络后重试。")}</p>
              {retry}
            </div>
          ) : (
            <>
              <div className="shop-filters">
                <div className="shop-cats">
                  <button aria-pressed={!current} disabled={busy} onClick={() => { checkout(""); setCategory(""); }}>
                    {tr("全部")}
                  </button>
                  {groups.map((c) => (
                    <button key={c.id} aria-pressed={current === c.id} disabled={busy} onClick={() => { checkout(""); setCategory(c.id); }}>
                      {c.id === "licenses" && c.name === "软件授权" ? tr("软件授权") : c.name}
                    </button>
                  ))}
                </div>
                <label>
                  <Search size={15} />
                  <input
                    type="search"
                    value={search}
                    disabled={busy}
                    onChange={(e) => { checkout(""); setSearch(e.target.value); }}
                    aria-label={tr("搜索商品")}
                    placeholder={tr("搜索商品")}
                  />
                </label>
              </div>
              {!plan ? (
                <div className="shop-panel shop-empty">
                  <Search />
                  <p>{tr("没有匹配的商品")}</p>
                  <button
                    onClick={() => {
                      setCategory("");
                      setSearch("");
                    }}
                  >
                    {tr("清除筛选")}
                  </button>
                </div>
              ) : (
                <div className="shop-grid">
                  <div className="shop-plans">
                    {filtered.map((p) => (
                      <ProductCard
                        key={p.id}
                        product={p}
                        active={p === plan}
                        busy={busy}
                        weekly={weekly}
                        recommended={p.id === state.recommended}
                        onClick={() => { if (p !== plan) { checkout(""); setError(""); select(p.id); } }}
                      />
                    ))}
                  </div>
                  {inlineCheckout ? checkoutPanel : <section className="shop-panel shop-summary">
                    <h3>
                      <ReceiptText size={18} />
                      {tr(existing ? "待支付" : "确认订单")}
                    </h3>
                    <dl>
                      <dt>{tr("商品")}</dt>
                      <dd>{title(summary)}</dd>
                      <dt>{tr("购买账户")}</dt>
                      <dd>{state.accountPending ? tr("正在读取…") : username || tr("未登录")}</dd>
                      {summary.days > 0 && (
                        <>
                          <dt>{tr("授权时长")}</dt>
                          <dd>{tr("{0} 天", summary.days)}</dd>
                        </>
                      )}
                      {summary.days > 0 && active && (
                        <>
                          <dt>{tr("当前到期日")}</dt>
                          <dd>{date(expiry)}</dd>
                        </>
                      )}
                      {summary.days > 0 && username && !state.error && !existing && (
                        <>
                          <dt>{tr("预计到期日")}</dt>
                          <dd>{date(Math.max(expiry || 0, now) + summary.days * 86400)}</dd>
                        </>
                      )}
                    </dl>
                    {revised && <p role="status">{tr("套餐已更新，此处显示下单时的商品和价格。")}</p>}
                    {summary.description && <p className="shop-description">{summary.description}</p>}
                    <div className="shop-total">
                      {tr("合计")}
                      <b>{money(summary.price_fen)}</b>
                    </div>
                    {summary.days > 0 && <p>{tr("一次购买，不自动续费")}</p>}
                    {state.accountPending ? (
                      <p role="status">{tr("正在读取…")}</p>
                    ) : (
                      <>
                        <p>
                          {state.paused
                            ? tr("商城暂停下单，已有激活码仍可兑换。")
                            : !payable
                              ? tr(
                                  summary.days
                                    ? "在线支付暂未开放。请联系 QQ 客服 40369953 购买激活码，在购买账户中兑换。"
                                    : "此商品暂未开放在线购买。",
                                )
                              : state.sync_pending
                                ? tr("本机授权正在同步，无需再次支付。")
                              : checking
                                ? tr("正在核对支付结果，请勿重复付款。")
                              : existing
                                ? tr("该套餐已有 {0} 的待支付订单。取消后可重新下单。", money(existing.product.price_fen))
                                : tr(alipay && wechat ? "支持微信和支付宝扫码续费，付款后自动更新授权。" : alipay ? "支付宝付款后，授权将自动发放到当前账户。" : wechat ? "微信扫码付款，授权将自动发放到当前账户。" : "仅用于测试，不会扣款。授权仅在本次测试环境有效。")}
                        </p>
                        {!payable ? (
                          !plan.days && (
                            <button onClick={() => showTab("help")}>{tr("联系客服")}</button>
                          )
                        ) : (
                          unavailable ||
                          (checking || state.sync_pending ? (
                            <button onClick={() => showTab("orders")}>{tr("查看订单")}</button>
                          ) : existing ? (
                            <button
                              className="primary"
                              onClick={() => {
                                if (!online) showTab("orders");
                                checkout(existing.id);
                              }}
                            >
                              {tr("继续支付")}
                            </button>
                          ) : (
                            <button className="primary" disabled={busy} onClick={() => submit("create", plan.id, plan.revision)}>
                              {tr(busy ? "正在提交…" : plan.days ? activationLabel(expiry, now) : "立即购买")}
                            </button>
                          ))
                        )}
                      </>
                    )}
                  </section>}
                  {!state.accountPending && showRecommendations({ current, search, paused: state.paused, pending, checking, busy }) && (
                    <Promotions onConfirm={onConfirm} />
                  )}
                </div>
              )}
            </>
          )}
        </>
      )}
    </div>
  );
}
