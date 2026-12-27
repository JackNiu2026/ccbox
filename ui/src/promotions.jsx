import React, { useEffect, useRef, useState } from "react";
import { ArrowUpRight, Boxes, X } from "lucide-react";
import { api } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import { hiddenCampaigns, hideCampaign, visibleCards } from "./promotion-state.mjs";
import "./promotions.css";

const endpoint = "/account/promotions";
function storage() {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

function Referral({ card, onHide, onConfirm }) {
  const element = useRef(null);
  const [opening, setOpening] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!window.IntersectionObserver) return;
    let visible = false,
      timer,
      sent = false;
    const track = () => {
      clearTimeout(timer);
      if (visible && !document.hidden && !sent)
        timer = setTimeout(() => {
          sent = true;
          api(endpoint, { action: "view", target: card.ticket }).catch(() => {});
        }, 1000);
    };
    const observer = new IntersectionObserver(
      ([entry]) => {
        visible = entry.intersectionRatio >= 0.5;
        track();
      },
      { threshold: 0.5 },
    );
    observer.observe(element.current);
    document.addEventListener("visibilitychange", track);
    return () => {
      clearTimeout(timer);
      observer.disconnect();
      document.removeEventListener("visibilitychange", track);
    };
  }, [card.ticket]);

  async function open() {
    if (opening) return;
    setOpening(true);
    setError("");
    try {
      if (
        !(await onConfirm({
          title: tr("即将前往 {0}", card.platform),
          body: tr("将在系统浏览器打开 {0}。交易、交付和售后由第三方平台负责，订单不会出现在 CCBox 中。", card.domain),
          confirm: tr("继续前往"),
        })) ||
        !element.current?.isConnected
      )
        return;
      await api(endpoint, { action: "open", target: card.ticket, id: card.id, domain: card.domain });
    } catch (e) {
      setError(e.status === 502 ? tr("请检查默认浏览器后重试") : tr("推广已发生变化或暂时不可用，请刷新后重试"));
    } finally {
      setOpening(false);
    }
  }

  return (
    <article ref={element} className="cc-referral">
      <div className="cc-referral-icon">{card.logo ? <img src={card.logo} alt="" /> : <Boxes size={23} />}</div>
      <div className="cc-referral-copy">
        <strong>{card.title}</strong>
        {card.description && <p>{card.description}</p>}
        <small>{tr("{0} · 第三方购买与售后", card.platform)}</small>
      </div>
      <button type="button" className="cc-referral-open" disabled={opening} onClick={open}>
        {card.button} <ArrowUpRight size={15} />
      </button>
      <button
        type="button"
        className="cc-referral-hide"
        aria-label={tr("关闭推广 {0}", card.title)}
        disabled={opening}
        onClick={onHide}
      >
        <X size={15} />
      </button>
      {error && <p role="alert">{error}</p>}
    </article>
  );
}

export function Promotions({ onConfirm }) {
  const [feed, setFeed] = useState(null);
  const [undo, setUndo] = useState(null);
  useEffect(() => {
    if (!undo) return;
    const timer = setTimeout(() => setUndo(null), 6000);
    return () => clearTimeout(timer);
  }, [undo]);
  const [hidden, setHidden] = useState(() => hiddenCampaigns(storage()));
  useEffect(() => {
    const controller = new AbortController();
    let tickets = "",
      loading = false,
      expiry;
    async function load() {
      if (document.hidden || loading) return;
      loading = true;
      try {
        const result = await api(
          endpoint,
          { action: "list", target: tickets },
          "POST",
          {},
          { signal: controller.signal },
        );
        if (controller.signal.aborted) return;
        tickets = (result.cards || []).map((c) => c.ticket).join(",");
        setFeed(result);
        clearTimeout(expiry);
        const ends = (result.cards || []).map((c) => c.until).filter((t) => t > result.now);
        if (ends.length && Math.min(...ends) - result.now <= 60) {
          expiry = setTimeout(
            () => {
              setFeed((prev) => prev && { ...prev, now: Math.min(...ends) });
              load();
            },
            (Math.min(...ends) - result.now) * 1000,
          );
        }
      } catch {
        if (!controller.signal.aborted) setFeed(null);
      } finally {
        loading = false;
      }
    }
    load();
    const timer = setInterval(load, 60000);
    document.addEventListener("visibilitychange", load);
    return () => {
      controller.abort();
      clearInterval(timer);
      clearTimeout(expiry);
      document.removeEventListener("visibilitychange", load);
    };
  }, []);
  const items = visibleCards(feed, hidden, feed?.now);
  const canUndo = undo && feed?.cards?.some((c) => c.ticket === undo.ticket);
  if (!items.length && !canUndo) return null;
  return (
    <section className="cc-referrals" aria-label={tr("合作推荐")}>
      {items.length > 0 && (
        <header>
          {tr("合作推荐")}
          <span>{tr("广告")}</span>
        </header>
      )}
      {items.map((card) => (
        <Referral
          key={card.ticket}
          card={card}
          onConfirm={onConfirm}
          onHide={() => {
            setUndo(card);
            setHidden(hideCampaign(storage(), hidden, card.id));
          }}
        />
      ))}
      {canUndo && (
        <div className="cc-referral-undo" role="status">
          {tr("已隐藏这条广告")}
          <button
            type="button"
            onClick={() => {
              setHidden(hideCampaign(storage(), hidden, undo.id, false));
              setUndo(null);
            }}
          >
            {tr("撤销隐藏")}
          </button>
        </div>
      )}
    </section>
  );
}
