import { createHash } from "node:crypto";

// The browser owns these ephemeral cookies. Only the origin of a login page
// may enter the workbench tab list, including for popups and redirects.
export class LoginBrowser {
  constructor(cdp, { navigateWait = 3000, accounts } = {}) {
    this.accounts = accounts;
    this.cdp = cdp;
    this.navigateWait = navigateWait;
    this.contexts = new Map();
  }

  tab(raw, previous) {
    if (!previous?.login && !this.contexts.has(raw.browserContextId)) return raw;
    let origin = "about:blank";
    try {
      const url = new URL(raw.url);
      if (["https:", "http:"].includes(url.protocol)) origin = url.origin;
    } catch {}
    return { ...raw, login: true, url: origin, title: "账号授权" };
  }

  async open(login, address, activate) {
    if (typeof login !== "string" || !/^[a-f0-9-]{16,64}$/.test(login)) throw new Error("登录任务无效");
    const url = new URL(address);
    if (url.protocol !== "https:" || url.username || url.password ||
        !["claude.ai", "claude.com", "console.anthropic.com", "platform.claude.com", "platform.anthropic.com"].includes(url.hostname))
      throw new Error("仅可打开官方登录地址");
    const saved = login.length === 32;
    if (saved && !this.accounts?.flows.has(login)) throw new Error("授权任务已结束");
    if (saved) {
      const existing = this.accounts.flows.get(login);
      const challenge = createHash("sha256").update(url.href).digest("hex");
      if (existing.challenge && existing.challenge !== challenge) throw new Error("授权任务已变化");
      if (existing.opening) return existing.opening;
      if (existing.id) {
        await this.accounts.activate(existing.id);
        return {id:existing.id};
      }
      existing.challenge = challenge;
      existing.opening = this.openContext(login, url, activate, existing);
      try { return await existing.opening; }
      finally { delete existing.opening; }
    }
    await this.finish(login);
    return this.openContext(login, url, activate);
  }

  async openContext(login, url, activate, saved) {
    const { browserContextId } = await this.cdp("Target.createBrowserContext", { disposeOnDetach: true }, undefined, 12000);
    const expiry = setTimeout(() => this.close(browserContextId).catch(() => {}), 15 * 60_000);
    expiry.unref();
    this.contexts.set(browserContextId, { login, expiry });
    try {
      if (saved && this.accounts.flows.get(login) !== saved) throw new Error("授权任务已结束");
      const { targetId } = await this.cdp("Target.createTarget", { browserContextId, url: "about:blank", newWindow: true }, undefined, 12000);
      const sessionId = await activate({ targetId, browserContextId, type: "page", url: saved ? url.origin : url.href });
      if (saved) {
        await this.accounts.open(login, targetId, url.href);
        return {id:targetId};
      }
      const navigation = this.cdp("Page.navigate", { url: url.href }, sessionId, 30000);
      let timer;
      try {
        // Once the private tab is visible, a slow proxy must not hold up
        // the workbench or dispose of the user's authorization session.
        await Promise.race([navigation, new Promise(resolve => { timer = setTimeout(resolve, this.navigateWait); })]);
      } finally {
        clearTimeout(timer);
      }
      return { id: targetId };
    } catch {
      await this.close(browserContextId).catch(() => {});
      throw new Error(saved ? "独立账号浏览器未能启动，请检查环境和线路" : "临时登录页面未能打开");
    }
  }

  async finish(login) {
    await this.accounts?.finish(login);
    for (const [id, entry] of this.contexts) {
      if (entry.login === login) await this.close(id);
    }
  }

  async close(id) {
    const entry = this.contexts.get(id);
    if (!entry) return;
    if (entry.closing) return entry.closing;
    entry.closing = (async () => {
      await this.accounts?.finish(entry.login);
      await this.cdp("Target.disposeBrowserContext", { browserContextId: id });
      clearTimeout(entry.expiry);
      this.contexts.delete(id);
    })();
    try { await entry.closing; } finally { delete entry.closing; }
  }
}
