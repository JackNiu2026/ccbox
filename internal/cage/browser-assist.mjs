// Runs only in the authenticated guest browser controller. No CDP address,
// script, selector, cookie API or filesystem path is exposed to the model.
function eligible(value) {
  const url = new URL(value);
  const host = url.hostname.toLowerCase().replace(/\.$/, "");
  const preview = ["localhost", "127.0.0.1"].includes(host) &&
    ["3000","4173","5173","8000","8080"].includes(url.port);
  if (!/^https?:$/.test(url.protocol) || url.username || url.password ||
      (!preview && (url.protocol !== "https:" || !host.includes(".") ||
        /^\d+\.\d+\.\d+\.\d+$/.test(host) || host.includes(":") ||
        /(^|\.)(localhost|internal|local|claude\.ai|anthropic\.com)$/.test(host))) ||
      /(^|\/)(login|sign[-_]?in|oauth2?|auth|password|checkout|payment|mfa|verify)(\/|$)/i.test(decodeURIComponent(url.pathname)))
    throw new Error("Private or unsupported page");
  return url;
}

export function checkTarget(tab, input) {
  if (!tab || !tab.id || !tab.document || tab.kind !== "web" || tab.login || tab.incognito || tab.blocked ||
      tab.id !== input.id || tab.document !== input.document || tab.url !== input.url)
    throw new Error("Browser target changed");
  eligible(tab.url);
}

// Runs in an isolated Chromium world. References are valid for the original
// visible DOM node only. A replacement node never inherits a user's approval.
function pageAction(request) {
  const {op, url, ref, text, file, data, destination} = request;
  if (location.href !== url || document.visibilityState !== "visible" || !document.body)
    throw Error("Page changed");
  const visible = el => {
    const box = el.getBoundingClientRect();
    const style = getComputedStyle(el);
    return el.isConnected && box.width > 0 && box.height > 0 &&
      style.visibility === "visible" && style.opacity !== "0" && !el.closest("[hidden],[inert],[aria-hidden=true]");
  };
  const sensitive = el => el.matches('input[type=password],input[type=hidden]') ||
    /pass(word|code)?|otp|one.time|verification|cc-|credit.card|cvc|cvv|secret|token|密码|验证码|银行卡/i.test(
      [el.id, el.name, el.autocomplete, el.placeholder, el.getAttribute("aria-label")].join(" "));
  if (Array.from(document.querySelectorAll("input,textarea")).some(el=>visible(el) && sensitive(el)))
    throw Error("Authentication requires human input");
  const describe = el => {
    const role = el.matches("input[type=file]") ? "file" : el.tagName.toLowerCase();
    const label = String(el.getAttribute("aria-label") || el.innerText || el.placeholder || el.title || el.name || role)
      .trim().replace(/\s+/g," ").slice(0,90);
    return {role, label, ...(role==="select" && {options:Array.from(el.options).slice(0,40).map(o=>o.text.slice(0,80))})};
  };
  if (op==="snapshot" || op==="extract" || op==="save") {
    const content = document.body.innerText.slice(0,7000);
    if (op!=="snapshot") return {text:content};
    const map = globalThis.ccboxElements = new Map();
    const elements = [];
    for (const el of document.querySelectorAll("a[href],button,input,textarea,select,[role=button],[role=link]")) {
      if (!visible(el) || sensitive(el) || el.disabled) continue;
      const item = describe(el);
      const key = String(elements.length+1)+"-"+crypto.getRandomValues(new Uint32Array(1))[0].toString(16);
      map.set(key,{el,signature:JSON.stringify(item),href:el.href,action:el.form?.action});
      elements.push({ref:key,...item});
      if (elements.length>=60) break;
    }
    return {text:JSON.stringify({title:document.title.slice(0,160),content,elements})};
  }
  if (op==="screenshot") {
    if (Array.from(document.querySelectorAll("iframe, input, textarea,[contenteditable]"))
        .some(el=>visible(el) && (el.matches("iframe,[contenteditable]") || el.value))) throw Error("Private screen");
    return {text:"Ready"};
  }
  if (op==="tabs") return {text:JSON.stringify({title:document.title.slice(0,160),origin:location.origin})};
  if (op==="scroll") window.scrollBy({top:request.delta,behavior:"instant"});
  else if (op==="open") location.assign(destination);
  else if (op==="back") history.back();
  else {
    const row=globalThis.ccboxElements?.get(ref);
    const el=row?.el;
    if (!el || !visible(el) || sensitive(el) || el.disabled || el.href!==row.href ||
        el.form?.action!==row.action || JSON.stringify(describe(el))!==row.signature)
      throw Error("Refresh snapshot");
    if (op==="preview") return {text:describe(el).label};
    el.scrollIntoView({block:"center",behavior:"instant"});
    const rect=el.getBoundingClientRect();
    const hit=document.elementFromPoint(rect.x+rect.width/2,rect.y+rect.height/2);
    if (!hit || !el.contains(hit)) throw Error("Obscured element");
    if (op==="click" || op==="download") {
      if (el.matches('input[type=file]') || (op==="download" && !el.matches("a[href]")))
        throw Error("Invalid target");
      if (el.href && !/^https?:$/.test(new URL(el.href).protocol)) throw Error("Unsafe link");
      el.click();
    } else if (op==="type" || op==="select") {
      if (el.readOnly || !(op==="select" ? el.matches("select") :
          el.matches("textarea") || (el.matches("input") && ["text","search","url","email","number","tel"].includes(el.type))))
        throw Error("Invalid field");
      const proto=el.matches("select") ? HTMLSelectElement.prototype : el.matches("textarea") ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
      const value=op==="select" ? Array.from(el.options).find(o=>!o.disabled && (o.text===text || o.value===text))?.value : text;
      if (value===undefined) throw Error("Invalid choice");
      Object.getOwnPropertyDescriptor(proto,"value").set.call(el,value);
      el.dispatchEvent(new Event("input",{bubbles:true}));
      el.dispatchEvent(new Event("change",{bubbles:true}));
    } else if (op==="upload" && el.matches("input[type=file]")) {
      const transfer=new DataTransfer();
      transfer.items.add(new File([Uint8Array.from(atob(data),c=>c.charCodeAt(0))],file));
      el.files=transfer.files;
      el.dispatchEvent(new Event("input",{bubbles:true}));
      el.dispatchEvent(new Event("change",{bubbles:true}));
    } else throw Error("Unsupported action");
  }
  return {text:"OK"};
}

export async function assist(send, current, input) {
  const guard=()=>checkTarget(current(),input);
  guard();
  if (input.op==="open" && eligible(input.destination).origin!==eligible(input.url).origin)
    throw Error("Select the new site in the workbench");
  if (input.op==="wait") {
    await new Promise(resolve=>setTimeout(resolve,Math.min(2000,Math.max(100,input.delta || 500))));
    guard();
    return {text:"OK"};
  }
  const {frameTree:{frame}}=await send("Page.getFrameTree",{});
  const {executionContextId}=await send("Page.createIsolatedWorld",{frameId:frame.id,worldName:"ccbox-browser-assist"});
  guard();
  const evaluate=async()=>{
    const {result,exceptionDetails}=await send("Runtime.evaluate",{
      contextId:executionContextId, returnByValue:true,
      expression:"("+pageAction.toString()+")("+JSON.stringify(input)+")",
      timeout:2500,
    });
    if (exceptionDetails || typeof result?.value?.text!=="string") throw Error("Page unavailable or requires user control");
    return result.value;
  };
  const value=await evaluate();
  if (["tabs","preview","extract","snapshot","save"].includes(input.op)) guard();
  if (input.op!=="screenshot") return value;
  guard();
  const {cssVisualViewport:v}=await send("Page.getLayoutMetrics",{});
  const {data}=await send("Page.captureScreenshot",{format:"jpeg",quality:48,captureBeyondViewport:false,
    clip:{x:v.pageX,y:v.pageY,width:v.clientWidth,height:v.clientHeight,scale:Math.min(1,640/v.clientWidth)}});
  guard();
  await evaluate();
  if (!data || data.length>60000) throw Error("Screenshot too large");
  return {image:data};
}

// Fixed, read-only translation operation. Never route it through assist() or
// allow the caller to supply selectors, scripts, or a browser action.
function lastClaudeResponse(path) {
  const hidden = {text:"", state:"hidden"};
  if (location.origin !== "https://claude.ai" || location.pathname !== path) return {text:"",state:"changed"};
  if (document.hidden || document.querySelector('input[type=password], [role=dialog][aria-modal=true]')) return hidden;
  const users = '[data-testid="user-message"],[data-message-author-role="user"]';
  const assistants = '[data-message-author-role="assistant"],[data-testid="assistant-message"],.font-claude-response';
  const cards = '[data-testid="ask-user-question"],[data-testid="question-card"],[role="radiogroup"],[role="group"]:has([role="checkbox"]),fieldset:has(input[type=checkbox],input[type=radio])';
  const ignored = 'nav,aside,header,footer,iframe,pre,code,[contenteditable=true],[hidden],[aria-hidden=true],[data-testid*="artifact"],[data-testid*="preview"],[data-testid*="tool-result"],[role=dialog]';
  const roots = users+","+assistants+","+cards;
  const visible = el => {
    const box = el.getBoundingClientRect();
    return box.width && box.height && box.bottom > 0 && box.top < innerHeight &&
      box.right > 0 && box.left < innerWidth && getComputedStyle(el).visibility === "visible";
  };
  const nodes = [...document.querySelectorAll(roots)].filter(node =>
    !node.closest(ignored) && !node.parentElement?.closest(roots) && visible(node) &&
    (!node.closest("form") || node.matches(cards)));
  const messages = nodes.filter(node => !node.matches(users));
  const last = messages.at(-1);
  if (!last) {
    if (nodes.length) return {text:"",state:"pending"};
    // Code cards sometimes have no semantic message wrapper. Only allow
    // local recognition on a verified, visible session with no known roots.
    if (path.startsWith("/code/") && !document.querySelector(roots+",[role=dialog]"))
      return {text:"",state:"visual"};
    return hidden;
  }
  // Only the isolated world sees these opaque IDs. No prompt, page URL or
  // guest-provided identifier is used as a message key.
  const ids = globalThis.ccboxReplyIds ??= new WeakMap();
  if (!ids.has(last)) ids.set(last,crypto.randomUUID());
  const result = [];
  function visit(el) {
    if (el.nodeType === Node.TEXT_NODE) { result.push(el.nodeValue); return; }
    if (el.nodeType !== Node.ELEMENT_NODE || el.matches(users) || el.matches(ignored) ||
        el.matches('script,style,svg,textarea,input,select,[role=textbox]') ||
        (el.matches('button,[role=button]') && !el.matches('[role=radio],[role=checkbox],[role=option]')) ||
        !visible(el)) return;
    for (const child of el.childNodes) visit(child);
    if (el.matches('p,li,br,h1,h2,h3,h4,div,label,[role=radio],[role=checkbox],[role=option]')) result.push("\n");
  }
  for (const node of messages) { visit(node); result.push("\n"); }
  const text = result.join("").replace(/\n{3,}/g, "\n\n").trim();
  if (text.length > 200000) return {text:"",state:"oversize"};
  return text ? {text, message:ids.get(last)} : hidden;
}

export async function claudeReply(send, current, input) {
  const inline = input.inline;
  if (inline && (!/^[a-f0-9-]{36}$/.test(inline.session) || !["both","zh","off"].includes(inline.mode) ||
      !Array.isArray(inline.updates) || inline.updates.length > 8 ||
      inline.updates.some(v=>typeof v.text!=="string" || v.text.length>12000 || !/^[a-f0-9-]{36}$/.test(v.key))))
    throw Error("Invalid translation");
  function guard() {
    const tab = current();
    if (!tab || !tab.id || !tab.document || tab.kind !== "web" || tab.incognito || tab.login || tab.blocked ||
        tab.id !== input.id || tab.document !== input.document) throw Error("Chat changed");
    const url = new URL(tab.url);
    if (url.origin !== "https://claude.ai" || url.username || url.password ||
        (!/^\/(?:chat\/|code\/session_)[\w-]+\/?$/.test(url.pathname) &&
          !(inline && /^\/(?:new|code(?:\/new)?)?\/?$/.test(url.pathname))) || url.pathname !== input.path) throw Error("Not a chat");
  }
  guard();
  const {frameTree:{frame}} = await send("Page.getFrameTree", {});
  const {executionContextId} = await send("Page.createIsolatedWorld", {frameId:frame.id,worldName:"ccbox-translation"});
  const fn = inline ? (await import("./browser-inline.mjs")).inlineClaude : lastClaudeResponse;
  guard();
  const {result,exceptionDetails} = await send("Runtime.evaluate", {
    contextId:executionContextId, returnByValue:true, timeout:1200,
    expression:"(" + fn.toString() + ")(" + JSON.stringify(input.path) + (inline ? ","+JSON.stringify(inline) : "") + ")",
  });
  guard();
  if (exceptionDetails || typeof result?.value?.text !== "string") throw Error("Unable to read reply");
  return result.value;
}
