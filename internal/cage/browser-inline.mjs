// Serialized into a named isolated world by the authenticated browser controller.
// No page-supplied code, selectors, URLs, or network access. The controller
// exchanges only visible text and opaque keys, never element handles.
export function inlineClaude(path, request) {
  const empty = state => ({state,text:"",blocks:[]});
  const previous = globalThis.ccboxInline;
  const {session, mode, updates = []} = request;
  if (mode === "off") {
    if (previous?.session === session) previous.stop();
    return empty("off");
  }
  const eligible = () => location.origin === "https://claude.ai" && location.pathname === path &&
    !document.hidden && document.body && !document.querySelector('input[type=password],[aria-modal=true][role=dialog],dialog[open]');
  if (!eligible()) {
    previous?.stop();
    return empty(location.pathname === path ? "hidden" : "changed");
  }
  if (previous && (previous.path !== path || previous.session !== session)) previous.stop();
  if (!globalThis.ccboxInline) {
    const items = new Map();
    const ignored = 'nav,aside,header,footer,iframe,pre,code,script,style,svg,[hidden],[aria-hidden=true],[role=dialog],[data-testid*="artifact"],[data-testid*="preview"],[data-testid*="tool-result"],[data-ccbox-inline]';
    const user = '[data-testid="user-message"],[data-message-author-role="user"]';
    const assistant = '[data-message-author-role="assistant"],[data-message-role="assistant"],[data-testid="assistant-message"],[data-testid="assistant-response"],.font-claude-response,.font-claude-message,[data-testid="ask-user-question"],[data-testid="question-card"],[role=radiogroup],[role=group]:has([role=checkbox]),fieldset:has(input[type=checkbox],input[type=radio])';
    const blocks = 'h1,h2,h3,h4,h5,h6,p,li,blockquote,th,td,dt,dd,label,[role=radio],[role=checkbox],[role=option]';
    const composer = 'div.ProseMirror[contenteditable=true],[data-testid="chat-input"][contenteditable=true],textarea[data-testid="chat-input"],textarea[aria-label*="Claude" i],textarea[placeholder*="Claude" i],textarea[placeholder*="输入 / 以使用命令"]';
    const visible = el => {
      const b = el.getBoundingClientRect();
      return b.width && b.height && b.bottom > 0 && b.top < innerHeight && b.right > 0 && b.left < innerWidth &&
        !el.closest(ignored) && el.checkVisibility({opacityProperty:true, visibilityProperty:true, contentVisibilityAuto:true});
    };
    const sensitive = /password|passcode|api[_ -]?key|bearer\s|private key|secret|\btoken\b|验证码|密码|密钥|@|[A-Za-z0-9_-]{30}/i;
    const readDraft = el => (el.tagName === "TEXTAREA" ? el.value : el.innerText).trim();
    function read(el) {
      const parts = [];
      function walk(node) {
        if (node.nodeType === Node.TEXT_NODE) { parts.push(node.data); return; }
        if (node.nodeType !== Node.ELEMENT_NODE || node.matches(ignored+","+user+",input,textarea,[contenteditable=true],button:not([role=radio],[role=checkbox],[role=option])")) return;
        if (node.matches("br")) parts.push("\n");
        if (node !== el && node.matches("ul,ol,table")) return;
        if (node !== el) {
          const css=getComputedStyle(node);
          if (css.display==="none" || css.visibility!=="visible" || css.opacity==="0" || css.contentVisibility==="hidden") return;
        }
        for (const child of node.childNodes) walk(child);
      }
      // Remove only our own suppression while measuring source visibility.
      // The page's hidden children must stay excluded in Chinese-only mode.
      const restore=el.hasAttribute("data-ccbox-zh") && el.querySelector(":scope > :not([data-ccbox-inline])");
      if (restore) el.removeAttribute("data-ccbox-zh");
      try { walk(el); } finally { if (restore) el.setAttribute("data-ccbox-zh",""); }
      return parts.join("").replace(/\s+/g," ").trim();
    }
    const style = document.createElement("style");
    style.textContent = "[data-ccbox-zh]{font-size:0!important;line-height:0!important}[data-ccbox-zh] > :not([data-ccbox-inline]){display:none!important}";
    document.head.append(style);
    function remove(el) {
      const item = items.get(el);
      item?.host?.remove();
      el.removeAttribute("data-ccbox-zh");
      items.delete(el);
    }
    let timer, composing = false, sending = false, warning;
    function clearWarning() {
      warning?.remove();
      warning=null;
    }
    function warn(el,text) {
      clearWarning();
      warning=document.createElement("span");
      warning.dataset.ccboxInline="notice";
      warning.setAttribute("role","status");
      warning.style.cssText="display:block;font-size:13px;line-height:1.5;border-inline-start:2px solid #ed844e;padding-inline-start:.65em";
      warning.textContent=text;
      el.after(warning);
    }
    const editorsOnPage=()=>[...document.querySelectorAll(composer)].filter(el=>visible(el) && !el.closest(user+","+assistant));
    const lifetime = new AbortController();
    const on = (target, type, handler) => target.addEventListener(type,handler,{capture:true,signal:lifetime.signal});
    function stop() {
      clearTimeout(timer);
      clearWarning();
      lifetime.abort();
      observer.disconnect();
      for (const el of items.keys()) remove(el);
      style.remove();
      delete globalThis.ccboxInline;
    }
    const observer = new MutationObserver(() => {
      if (!eligible()) { stop(); return; }
      for (const [el,item] of items) {
        if (!el.isConnected || item.draft && readDraft(el) !== item.raw ||
            item.host && !item.host.isConnected) remove(el);
      }
    });
    observer.observe(document.body,{subtree:true,childList:true,characterData:true});
    on(document,"visibilitychange",stop);
    on(window,"pagehide",stop);
    on(window,"popstate",stop);
    on(document,"compositionstart",e=>{ if (e.target.matches?.(composer)) composing = true; });
    on(document,"compositionend",()=>{ composing = false; });
    on(document,"input",e=>{ clearWarning(); if (items.get(e.target)?.draft) remove(e.target); });
    function render(el,item,mode) {
      if (!item.host) {
        const host = document.createElement("span");
        host.dataset.ccboxInline = item.draft ? "draft" : "reply";
        host.style.cssText="display:block;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.58;margin:5px 0;font-weight:400;text-align:start;letter-spacing:normal;cursor:text;font-size:"+item.size+"px";
        const line = document.createElement("span");
        line.style.cssText="display:block;opacity:.92;border-inline-start:2px solid #ed844e;padding-inline-start:.65em";
        line.lang = item.draft ? "en" : "zh-CN";
        host.attachShadow({mode:"closed"}).append(line);
        if (item.draft) el.after(host);
        else el.append(host);
        item.host = host;
        item.line = line;
      }
      const label=item.translation || item.prefix || "正在翻译，请在英文预览出现后按回车";
      if (item.line.textContent!==label) item.line.textContent=label;
      if (!item.draft) {
        const hide = mode === "zh" && item.translation && !item.partial && !el.querySelector("a,code,button,input,select,ul,ol,table") &&
          !el.matches('label,[role=checkbox],[role=radio],[role=option]');
        el.toggleAttribute("data-ccbox-zh",hide);
        item.line.style.borderInlineStartWidth=hide ? "0" : "2px";
        item.line.style.paddingInlineStart=hide ? "0" : ".65em";
      }
    }
    // A translation response can never send a message. Only a physical,
    // non-IME Enter in this exact composer can commit a reviewed preview.
    on(window,"keydown",e=>{
      const el=e.target;
      if (sending && e.key==="Enter" && el.matches?.(composer)) {
        e.preventDefault();
        e.stopImmediatePropagation();
        return;
      }
      if (!e.isTrusted || e.key !== "Enter" || e.shiftKey || e.ctrlKey || e.altKey || e.metaKey ||
          e.isComposing || e.keyCode===229 || composing || !el.matches?.(composer) ||
          document.activeElement !== el || !eligible() || !/\p{Script=Han}/u.test(readDraft(el))) return;
      if (el.closest(ignored+","+user+","+assistant) || !visible(el)) return;
      const item=items.get(el);
      e.preventDefault();
      e.stopImmediatePropagation();
      if (editorsOnPage().length!==1) return warn(el,"检测到多个输入框，已暂停翻译。请保留一个对话输入框。");
      if (readDraft(el).length>1500) return warn(el,"内容超过 1500 字，请分段翻译。要发送原文，请点击发送按钮。");
      if (sensitive.test(readDraft(el))) return warn(el,"内容可能包含敏感信息，未翻译或发送。要发送原文，请点击发送按钮。");
      if (sending || e.repeat || !item?.draft || !item.translation || item.raw !== readDraft(el)) return;
      const form=el.closest('form,[data-testid="chat-input-container"],[data-testid="composer"]');
      const translated=item.translation.trim();
      if (!translated || !/[a-z]/i.test(translated)) return;
      sending=true;
      if (el.tagName==="TEXTAREA") el.select();
      else getSelection().selectAllChildren(el);
      document.execCommand("insertText",false,translated);
      remove(el);
      setTimeout(()=>{
        sending=false;
        if (lifetime.signal.aborted || !eligible() || document.activeElement!==el ||
            !el.isConnected || readDraft(el)!==translated || !form?.contains(el)) return;
        const send=form.querySelectorAll('button[data-testid="send-button"],button[aria-label="Send message" i],button[aria-label="发送"],button[aria-label="发送消息"]');
        if (send.length===1 && visible(send[0]) && !send[0].disabled && send[0].getAttribute("aria-disabled")!=="true") send[0].click();
      },75);
    });
    function scan(mode,updates) {
      clearTimeout(timer);
      timer=setTimeout(stop,5000);
      const seen=new Set(), pending=[];
      let count=0;
      function collect(el,draft=false) {
        if (seen.has(el) || !visible(el)) return;
        const full=draft ? readDraft(el) : read(el);
        if (!full || sensitive.test(full) || (draft ? composing || full.length>1500 || !/\p{Script=Han}/u.test(full) : !/[a-z]{2}/i.test(full))) return;
        seen.add(el);
        let item=items.get(el);
        const streaming=!draft && el.closest('[data-is-streaming=true]');
        const since=item?.full===full ? item.since : Date.now();
        // Keep a completed sentence stable while Claude appends the next
        // one in the same paragraph. Flush unpunctuated labels on idle.
        const inFlight=streaming && !item?.translation && item?.raw && /[.!?。！？]$/u.test(item.raw) &&
          full.startsWith(item.raw+" ") && el.matches("p");
        const raw=inFlight ? item.raw : streaming && Date.now()-since<450 ?
          full.match(/^.*[.!?。！？](?=\s|$)/u)?.[0] || "" : full;
        if (!item || item.raw!==raw) {
          // Reuse completed sentences only within the same streaming paragraph.
          // Edits invalidate the old key and its translation immediately.
          const completed=item?.translation ? item.raw : item?.completed;
          const append=!draft && el.matches("p") && (streaming || item?.streaming) &&
            completed && /[.!?。！？]$/u.test(completed) && raw.startsWith(completed+" ") &&
            /[a-z]{2}/i.test(raw.slice(completed.length));
          if (append) {
            item={...item,completed,prefix:item.translation || item.prefix,translation:""};
          } else {
            remove(el);
            item={draft,size:Math.max(13,Math.min(18,parseFloat(getComputedStyle(el).fontSize)))};
          }
          Object.assign(item,{raw,key:crypto.randomUUID()});
          items.set(el,item);
        }
        Object.assign(item,{since,full,partial:raw!==full,streaming:!!streaming});
        if (!raw) return;
        const update=updates.find(v=>v.key===item.key);
        if (update && update.text.trim()) item.translation=(item.prefix || "")+update.text;
        if (item.translation || item.prefix || draft) render(el,item,mode);
        if (item.translation || pending.length>=32) return;
        if (draft && Date.now()-item.since<300) return;
        if (raw.length>10000 || count+raw.length>20000) return;
        count+=raw.length;
        pending.push({key:item.key,text:item.completed ? raw.slice(item.completed.length).trim() : raw,draft});
      }
      const editors=editorsOnPage();
      if (editors.length===1 && (editors[0]===document.activeElement || items.has(editors[0]))) {
        collect(editors[0],true);
        if (seen.has(editors[0])) clearWarning();
      }
      const roots = path.startsWith("/chat/") || path.startsWith("/code/session_") ? [...document.querySelectorAll(assistant)] : [];
      for (const root of roots) {
        if (root.closest(user+","+ignored) || root.parentElement?.closest(assistant) || !visible(root)) continue;
        const nodes=[...root.querySelectorAll(blocks)];
        if (!nodes.length) collect(root);
        for (const node of nodes) {
          if (node.closest(ignored+","+user+",[contenteditable=true]") || node.querySelector("p,li,th,td,label,[role=radio],[role=checkbox],[role=option]") && !node.matches("li")) continue;
          if (node.matches("li") && node.querySelector(":scope > p")) continue;
          collect(node);
        }
      }
      for (const [el,item] of items) {
        if (seen.has(el)) continue;
        // Keep completed offscreen rows in place to avoid scroll jumps.
        if (item.translation && !item.draft && el.isConnected && el.closest(assistant) &&
            !el.closest(ignored+","+user) && !visible(el) && items.size<500) continue;
        remove(el);
      }
      return {state:"inline",text:"",blocks:pending,matched:roots.length,composer:editors.length===1};
    }
    globalThis.ccboxInline={session,path,scan,stop};
  }
  return globalThis.ccboxInline.scan(mode,updates);
}
