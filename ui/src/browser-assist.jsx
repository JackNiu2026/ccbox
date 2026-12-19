import { useEffect, useRef, useState } from "react";
import { api } from "./api";
import { translate as tr } from "./message-catalog.mjs";
import { needsApproval } from "./browser-assist.mjs";

const send = (body, signal) => api("/browser/assist", body, "POST", {}, { signal });
const revoke = key => send({ step:"stop", key }).catch(() => {});
const display = value => String(value || "").replace(/[\u202a-\u202e\u2066-\u2069]/g, "�");

function operation(op) {
  return ({
    snapshot:tr("读取页面"), extract:tr("提取正文"), tabs:tr("读取标题"), scroll:tr("滚动页面"),
    wait:tr("等待页面"), back:tr("返回上一页"), click:tr("点击"), type:tr("填写内容"),
    select:tr("选择选项"), screenshot:tr("发送截图"), open:tr("打开链接"),
    upload:tr("上传项目文件"), download:tr("点击下载链接"), save:tr("保存正文到项目"),
  })[op] || tr("未知操作");
}

export function BrowserAssist({ tab, terminals }) {
  const [terminal, choose] = useState(terminals[0].sessionId);
  const [phase, setPhase] = useState("idle");
  const [activity, show] = useState("");
  const [pending, ask] = useState(null);
  const session = useRef(null);
  const current = terminals.find(t => t.sessionId === terminal);
  const running = phase === "live" || phase === "connecting";
  const origin = new URL(tab.url).origin;

  function stop(next = "idle") {
    const live = session.current;
    session.current = null;
    if (live) {
      clearTimeout(live.timer);
      live.controller.abort();
      if (live.key) revoke(live.key);
    }
    ask(null);
    show("");
    setPhase(next);
  }

  useEffect(() => {
    const hide = () => { if (document.hidden) stop(); };
    window.addEventListener("pagehide", stopOnExit);
    document.addEventListener("visibilitychange", hide);
    function stopOnExit() { stop(); }
    return () => {
      document.removeEventListener("visibilitychange", hide);
      window.removeEventListener("pagehide", stopOnExit);
      stop();
    };
  }, []);

  function schedule(live, delay) {
    if (session.current === live) live.timer = setTimeout(() => poll(live), delay);
  }

  async function decide(live, allow) {
    if (!live?.request || live !== session.current || document.hidden) return;
    const request = live.request;
    live.request = "";
    clearTimeout(live.timer);
    ask(null);
    try {
      const result = await send({ step:allow ? "allow" : "deny", key:live.key, request }, live.controller.signal);
      if (live !== session.current) return;
      if (!result.ok) show(allow ? tr("操作未完成") : tr("已拒绝"));
      schedule(live, 350);
    } catch { if (live === session.current) stop("error"); }
  }

  async function poll(live) {
    if (document.hidden || session.current !== live) return;
    try {
      const reply = await send({ step:"poll", key:live.key }, live.controller.signal);
      if (session.current !== live || document.hidden) return;
      if (reply.idle) return schedule(live, 1600);
      live.request = reply.task.request;
      show(operation(reply.task.op));
      if (!needsApproval(reply)) return decide(live, true);
      live.timer = setTimeout(() => stop("paused"), 75000);
      ask(reply);
    } catch { if (live === session.current) stop("error"); }
  }

  async function start() {
    if (!current || session.current || document.hidden) return;
    const live = { controller:new AbortController() };
    session.current = live;
    setPhase("connecting");
    try {
      const { id, document:doc, url } = tab;
      const { key } = await send({ step:"grant", terminal, target:{ id, document:doc, url } });
      if (live !== session.current) return revoke(key);
      live.key = key;
      setPhase("live");
      schedule(live, 0);
    } catch { if (live === session.current) stop("error"); }
  }

  const task = pending?.task;
  return <div className="browser-assist">
    <div className="assist-line">
      <strong>Claude</strong>
      <select aria-label={tr("协作终端")} value={terminal} disabled={running} onChange={e => choose(e.target.value)}>
        {terminals.map((t, i) => <option key={t.sessionId} value={t.sessionId}>
          {i+1} · {display(t.title)} · {display(t.workspace)}
        </option>)}
      </select>
      <bdi title={origin}>{origin}</bdi>
      <span role="status">{phase === "error" ? tr("协作已停止，请检查网页、终端和客机组件") :
        phase === "paused" ? tr("已暂停") : phase === "connecting" ? tr("正在连接") :
        running ? activity || tr("等待 Claude 操作") : tr("允许读取和滚动当前页，最长 10 分钟")}</span>
      {running ? <>
        <button onClick={() => stop("paused")}>{tr("暂停")}</button>
        <button onClick={() => stop()}>{tr("结束并接管")}</button>
      </> : <button className="primary" onClick={start}>{phase === "paused" ? tr("重新授权") : tr("授权当前页")}</button>}
    </div>
    {task && <div className="assist-line assist-request" role="alert">
      <strong>{tr("仅允许这一次？")}</strong>
      <code dir="auto">{[operation(task.op), pending.label, task.ref, task.text, task.destination, task.file,
        pending.size ? pending.size+" B" : ""].filter(Boolean).map(display).join(" · ")}</code>
      <button onClick={() => decide(session.current, false)}>{tr("拒绝")}</button>
      <button className="primary" onClick={() => decide(session.current, true)}>{tr("允许一次")}</button>
    </div>}
  </div>;
}
