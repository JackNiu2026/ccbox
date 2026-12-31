export const codeSessionPath = /^\/code\/session_[a-zA-Z0-9_-]+\/?$/;

export function isClaudeChat(tab) {
  if (!tab?.url || tab.incognito || tab.login || tab.blocked) return false;
  try {
    const url = new URL(tab.url);
    return url.origin === "https://claude.ai" && !url.username && !url.password &&
      (/^\/(?:(?:new|chat|project)(?:\/[\w-]+)?\/?)?$/.test(url.pathname) ||
       codeSessionPath.test(url.pathname) || /^\/code(?:\/new)?\/?$/.test(url.pathname));
  } catch { return false; }
}

// Volatile, bounded and single-owner. Never put draft or prompt text into
// browser storage. A desktop window alone is not a conversation identity.
export function translationSessions() {
  const entries = new Map();
  let owner, pending;
  function clear() {
    entries.clear();
    pending = null;
  }
  function get(account, tab, instance, field) {
    if (owner !== account) { clear(); owner = account; }
    if (tab && !isClaudeChat(tab)) { pending = null; return null; }
    const path = tab ? new URL(tab.url).pathname.replace(/\/$/,"") : "";
    const scope = tab ? JSON.stringify([tab.id,tab.document]) : "";
    const key = JSON.stringify([scope,path,instance,field]);
    const reusable = account && (tab ? tab.id && tab.document : field);
    let entry = reusable && entries.get(key);
    const fresh = !entry;
    if (!entry) {
      entry = {draft:"", prompt:"", tab:tab?.id, scope, path};
      if (reusable) {
        if (entries.size >= 24) entries.delete(entries.keys().next().value);
        entries.set(key,entry);
      }
    }
    if (pending && entry !== pending.entry) {
      // A Windows SPA navigation rotates the document token. Never hand off
      // drafts or replies. OCR still requires an exact match in the new frame.
      const destination = pending.entry.path.startsWith("/code") ? codeSessionPath : /^\/chat\/[\w-]+$/;
      if (reusable && fresh && tab?.id === pending.entry.tab && destination.test(path) &&
          (scope === pending.entry.scope || pending.direct) && Date.now() < pending.expires)
        entry.prompt = pending.entry.prompt;
      pending.entry.prompt = "";
      pending = null;
    }
    return entry;
  }
  function sent(entry, prompt, direct = false) {
    entry.prompt = prompt;
    pending = prompt && entry.scope && ["","/new","/code","/code/new"].includes(entry.path)
      ? {entry, direct, expires:Date.now()+10000} : null;
  }
  function cancelNavigation() {
    if (pending) pending.entry.prompt = "";
    pending = null;
  }
  return {get, sent, clear, cancelNavigation};
}

const sensitive = /password|passcode|api[_ -]?key|bearer\s|private key|secret|\btoken\b|验证码|密码|密钥|@|[A-Za-z0-9_-]{30}/i;
export function nativePrompt(text) {
  const value = text.trim();
  return value.length <= 300 && !/[\r\n]|https?:\/\/|(?:reply to|ask|message) claude/i.test(value) &&
    !sensitive.test(value) && value.replace(/[^a-z]/ig,"").length >= 12 && readableEnglish(value) === value ? value : "";
}

function safeReplyLines(text) {
  return text.replace(/https?:\/\/\S+|`[^`]*`/gi," ").split(/\n/)
    .filter(line => !sensitive.test(line)).map(line=>line.trim().replace(/\s+/g," "));
}

// Detect continuous vertical dividers instead of assuming that the app
// sidebar is always open. Text strokes rarely span most sampled rows.
export function conversationBounds(data, width, height) {
  const luminance = (x,y) => data[(y*width+x)*4+1];
  let left = .022, right = .978;
  let bestLeft = 0, bestRight = 0;
  for (let x=2; x<width*.84; x++) {
    const fraction = x/width;
    if (fraction<.1 || fraction>.32 && fraction<.36) continue;
    let edge = 0, contrast = 0;
    for (let y=0; y<height; y++) {
      const delta = Math.abs(luminance(x,y)-luminance(x-1,y));
      if (delta>=6) { edge++; contrast+=Math.min(40,delta); }
    }
    if (edge<height*.70) continue;
    const score = edge*32+contrast;
    if (fraction<=.32 && score>bestLeft) {
      left=fraction+.012;
      bestLeft=score;
    } else if (fraction>=.36 && score>bestRight) {
      right=fraction-.012;
      bestRight=score;
    }
  }
  if (right-left<.22) left=.022;
  return {left,right};
}

// English OCR can turn Chinese tool activity into plausible Latin words.
// Score entire lines so a mixed-language sentence can still survive.
export function recognizedLines({blocks, text}) {
  if (!blocks?.length) return text;
  return blocks.flatMap(block => block.paragraphs.flatMap(paragraph => paragraph.lines))
    .filter(line => line.confidence >= 45)
    .map(line => line.text.trim()).join("\n");
}

// On older guests and desktop windows OCR sees rendered pixels. Keep only
// prose within the detected conversation, never raw screen text or images.
export function visibleEnglish(text, sent = "") {
  const lines = [];
  const norm = value => value.toLowerCase().replace(/[^a-z0-9]/g,"");
  const prompt = norm(sent);
  for (const line of safeReplyLines(text)) {
    if (/^(?:reply to claude|ask claude|message claude|claude can make mistakes|what can i help with)/i.test(line)) break;
    const value = line.replace(/^[^a-z0-9]+/i,"").replace(/^(?:oo|0o|o0)\s+(?=[A-Z])/,"").replace(/\s*\|$/,"").trim();
    if (prompt && norm(value) && (norm(value)===prompt || norm(value).length>=12 && prompt.includes(norm(value)))) continue;
    if (!value || /^(?:git |npm |pnpm |yarn |sudo |curl |cd |echo |docker |pip |python |bash |powershell |running |copy |new chat$|search chats$|open sidebar$|skip$|send$)/i.test(value) ||
        /[{}<>]|=>|[\\/][\w.-]+[\\/]|(?:[\w.-]+[=:])\S+|(?:\d[\s-]*){6,}|\b(?:private|confidential)\b/i.test(value)) continue;
    const prose = readableEnglish(value);
    if (prose) lines.push(prose);
    else if (/^(?:text|layout|design|background|other|size|colors?|motion|content|options?|recommended|custom|style|images?|animation|continue|none|both|all)$/i.test(value)) lines.push(value);
  }
  return lines.join("\n").replace(/([a-z,])\n(?=[a-z])/g,"$1 ").replace(/-\n(?=[a-z])/g,"-");
}

export function readableEnglish(text) {
  return safeReplyLines(text)
    .map(line => line.replace(/\p{Script=Han}+/gu," ").trim().replace(/\s+/g," ")).filter(line =>
    ((line.match(/[a-z]{2,}/ig) || []).length >= 2 || /^(hello|yes|no|thanks|sorry|done)[.!]?$/i.test(line)) &&
    !/^(?:new chat|search chats|start chat|copy code|try again|claude can make mistakes.*)$/i.test(line) &&
    !/[{}`]|=>|\w+\(.*\);|^(?:import|export|const|let|var|function|class|def|return)\s/u.test(line)
  ).join(" ");
}

// Take a snapshot at submission, before the translation request completes.
// A changed context after commit means the text may be in the field already.
// Never retry that insertion or send Enter to the next field.
export async function sendTranslation({valid, caret, compose, run}, translation) {
  const [target, text] = await Promise.all([caret(), translation]);
  const matches = state => valid() && state?.available && !state.password &&
    state.context && state.context === target.context;
  if (!matches(target) || !text?.trim() || /[\p{Cc}\u2028\u2029]/u.test(text) ||
      new TextEncoder().encode(text).length > 8192) throw new Error("Invalid input target or text");
  const session = crypto.randomUUID().replaceAll("-", "");
  await compose({mode:"begin", context:target.context, session, sequence:0});
  try {
    if (!valid()) throw new Error("Target changed");
    await compose({mode:"commit", text, session, sequence:1});
  } catch (error) {
    await compose({mode:"cancel", session, sequence:2}).catch(() => {});
    throw error;
  }
  try {
    return await run(async sendKey => {
      if (!matches(await caret())) return false;
      await sendKey(0xff0d, "Enter", true);
      await sendKey(0xff0d, "Enter", false);
      return true;
    });
  } catch { return false; }
}

// Keep Markdown code and URLs intact.
export async function translateText(text, source, translate, signal) {
  const pieces = text.split(/(^[ \t]{0,3}(?:```|~~~)[^\n]*(?:\n[\s\S]*?(?:^(?:```|~~~)[ \t]*$|(?![\s\S])))?|`[^`\n]+`|https?:\/\/[^\s]+)/gm);
  const language = source === "zh" ? /\p{Script=Han}/u : /[A-Za-z]{2}/;
  for (let i = 0; i < pieces.length; i += 2) {
    signal.throwIfAborted();
    const part = pieces[i];
    if (!language.test(part)) continue;
    let value = await translate(part.trim(), source, signal);
    signal.throwIfAborted();
    // Subtitle-trained models occasionally insert ASS style overrides into
    // Chinese prose. Strip only generated tags, never user code or drafts.
    if (source === "en" && !part.includes("{\\")) {
      value = value?.replace(/\{\\(?:fn|fs|bord|shad|fsc[xy]|pos\(|an\d|[1-4]?[ca]&)[^{}\r\n]*\}/gi, "");
    }
    if (!value?.trim()) throw new Error("Empty translation");
    pieces[i] = part.replace(part.trim(), () => value.trim());
  }
  return pieces.join("");
}

// Desktop pixels stay local. Only consider lines below the English message
// that this composer actually submitted. Do not fall back to whole-frame text.
export function desktopReply(text, prompt, prior = "") {
  const norm = value => value.toLowerCase().replace(/[^a-z0-9]/g, "");
  const anchor = norm(prompt);
  if (!anchor) return "";
  const lines = text.split("\n");
  let index = -1;
  for (let i = lines.length - 1; i >= 0; i--) {
    let candidate = "";
    for (let j = i; j >= 0 && candidate.length < anchor.length; j--) {
      candidate = norm(lines[j]) + candidate;
      if (candidate === anchor) { index = i; break; }
    }
    if (index !== -1) break;
  }
  let prefix = "";
  let following = lines.slice(index+1);
  if (index === -1) {
    // Once the question scrolls away, require a long verbatim overlap
    // with the last recognized answer before considering more text.
    const tail = prior.trim().split(/\s+/).slice(-12);
    if (tail.length < 7 || norm(tail.join(" ")).length < 36) return "";
    const words = [...text.matchAll(/\S+/g)];
    const end = words.findIndex((_, i) => tail.every((word,j) => words[i+j]?.[0] === word));
    if (end < 0) return "";
    const last = words[end + tail.length - 1];
    following = text.slice(last.index + last[0].length).split("\n");
    prefix = prior;
  }
  const reply = [];
  for (const line of following) {
    if (/(?:reply to|ask|message) claude|claude (?:can make mistakes|is ai)|^\s*(?:copy|retry|edit|sonnet|opus|haiku)\b/i.test(line)) break;
    reply.push(line);
  }
  return [prefix, readableEnglish(reply.join("\n"))].filter(Boolean).join(" ");
}

// Grow only the untranslated tail, so a streaming update doesn't invalidate
// batches already returned by the service.
export function batchReply(chunks, previous, separator = " ") {
  const text = chunks.join(" ");
  const prefix = previous.join(" ").replaceAll("\n"," ");
  if (text === prefix) return previous;
  const reuse = prefix && text.startsWith(prefix+" ");
  const result = reuse ? [...previous] : [];
  let group = "";
  const tail = reuse ? text.slice(prefix.length+1) : "";
  for (const next of reuse ? replyChunks(tail,tail) : chunks) {
    if (group && group.length + next.length + 1 > 1200) {
      result.push(group);
      group = "";
    }
    group += (group ? separator : "") + next;
  }
  if (group) result.push(group);
  return result;
}

// Translate completed sentences immediately. Wait one sample before sending a
// trailing fragment. Reuse already translated sentences as Claude streams.
export function replyChunks(text, previous) {
  const stable = text === previous;
  const parts = safeReplyLines(text).join("\n").trim().split(/(?<=[.!?])\s+|\n+/);
  if (!stable && !/[.!?]$/.test(parts.at(-1))) parts.pop();
  const chunks = [];
  for (let part of parts) {
    while (part.length > 1200) {
      let end = part.lastIndexOf(" ",1200);
      if (end < 600) end = 1200;
      chunks.push(part.slice(0,end));
      part = part.slice(end).trim();
    }
    if (part) chunks.push(part);
  }
  return chunks;
}
