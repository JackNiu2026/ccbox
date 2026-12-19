export function assistTarget(tab, active) {
  if (!tab?.id || tab.id !== active || !tab.document || tab.kind !== "web" ||
      tab.login || tab.blocked || tab.incognito) return false;
  try {
    const url = new URL(tab.url);
    if (url.username || url.password || /(^|\/)(login|sign[-_]?in|oauth2?|auth|password|checkout|payment|mfa|verify)(\/|$)/i.test(decodeURIComponent(url.pathname))) return false;
    const host = url.hostname.replace(/\.$/, "");
    if (["localhost","127.0.0.1"].includes(host))
      return /^https?:$/.test(url.protocol) && ["3000","4173","5173","8000","8080"].includes(url.port);
    return url.protocol === "https:" && host.includes(".") && !/^[\d.]+$/.test(host) &&
      !/(^|\.)(localhost|internal|local|claude\.ai|anthropic\.com)$/.test(host);
  } catch { return false; }
}

export function assistTerminals(tabs) {
  return tabs.filter(t => t.kind === "terminal" && t.terminalKind === "claude" &&
    t.browser_assist && !t.closed && t.sessionId);
}

export function needsApproval(reply) {
  return reply.confirm !== false || !["snapshot", "tabs", "extract", "wait", "scroll"].includes(reply.task.op);
}
