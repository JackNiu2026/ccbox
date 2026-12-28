// Explicit, persistent Claude sign-in profiles. The workbench keeps a blank
// private tab for focus and lifetime. Only Chromium owns the profile contents.
import { lstat, mkdir, realpath } from "node:fs/promises";
import { join, resolve } from "node:path";

export class AccountWindows {
  constructor({ directory, binary, spawn, onExit = () => {} }) {
    this.directory = directory;
    this.binary = binary;
    this.spawn = spawn;
    this.onExit = onExit;
    this.flows = new Map();
    this.retiring = new Map();
  }

  reserve(flow, profile, number) {
    if (typeof flow !== "string" || !/^[a-f0-9]{32}$/.test(flow) ||
        typeof profile !== "string" || !/^[a-f0-9]{24}$/.test(profile) ||
        this.flows.has(flow) || this.retiring.has(flow) || this.flows.size + this.retiring.size >= 4 ||
        [...this.flows.values(), ...this.retiring.values()].some(item => item.profile === profile)) {
      throw new Error("账号浏览器正在使用或登录任务无效");
    }
    const timer = setTimeout(() => {
      const id = this.flows.get(flow)?.id;
      void this.finish(flow).then(() => { if (id) this.onExit(id); }).catch(() => {});
    }, 15 * 60_000);
    timer.unref();
    const label = Number.isSafeInteger(number) && number > 0 ? "账号授权 · #" + String(number).padStart(2, "0") : "账号授权";
    this.flows.set(flow, {flow, profile, timer, label});
  }

  forTab(id) {
    return id && [...this.flows.values()].find(item => item.id === id);
  }

  async open(flow, id, address) {
    const item = this.flows.get(flow);
    const url = new URL(address);
    if (!item || !id || item.id || !url.search || url.href.length > 8192 || url.protocol !== "https:" || url.username || url.password || url.port ||
        !["claude.ai", "claude.com", "console.anthropic.com", "platform.claude.com", "platform.anthropic.com"].includes(url.hostname) ||
        !/^\/(?:cai\/)?oauth\/authorize\/?$/.test(url.pathname)) throw new Error("授权任务无效");
    item.id = id;
    try {
      const data = join(this.directory, item.profile);
      await mkdir(this.directory, {recursive:true, mode:0o700});
      if (await realpath(this.directory) !== resolve(this.directory)) throw new Error("invalid directory");
      await mkdir(data, {recursive:true, mode:0o700});
      const info = await lstat(data);
      if (!info.isDirectory() || info.isSymbolicLink() || await realpath(data) !== resolve(data) ||
          (process.getuid && (info.uid !== process.getuid() || (info.mode & 0o077)))) throw new Error("invalid profile");
      if (this.flows.get(flow) !== item) throw new Error("expired");
      const pipe = this.spawn(this.binary, [
        "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-extensions",
        "--disable-quic", "--disable-background-networking", "--disable-session-crashed-bubble",
        "--start-fullscreen", "--remote-debugging-pipe", "--user-data-dir=" + data, "about:blank",
      ]);
      item.pipe = pipe;
      pipe.closed.then(() => {
        if (this.flows.get(flow) === item) {
          clearTimeout(item.timer);
          this.flows.delete(flow);
          this.onExit(id);
        }
      });
      const {targetInfos} = await pipe.send("Target.getTargets");
      const page = targetInfos.find(t => t.type === "page" && t.url === "about:blank");
      if (!page || this.flows.get(flow) !== item) throw new Error("not ready");
      const {sessionId} = await pipe.send("Target.attachToTarget", {targetId:page.targetId, flatten:true});
      item.session = sessionId;
      await pipe.send("Browser.setDownloadBehavior", {behavior:"deny"});
      await this.activate(id);
      if (this.flows.get(flow) !== item) throw new Error("expired");
      const navigation = await pipe.send("Page.navigate", {url:url.href}, sessionId);
      if (navigation.errorText || this.flows.get(flow) !== item) throw new Error("navigation failed");
    } catch {
      await this.finish(flow);
      throw new Error("独立账号浏览器未能启动，请检查环境和线路");
    }
  }

  async activate(id) {
    const item = this.forTab(id);
    if (item?.session) await item.pipe.send("Page.bringToFront", {}, item.session);
  }

  async closeTab(id) {
    const item = this.forTab(id);
    if (item) await this.finish(item.flow);
  }

  async finish(flow) {
    const item = this.flows.get(flow);
    if (!item) return this.retiring.get(flow)?.closed;
    clearTimeout(item.timer);
    this.flows.delete(flow);
    if (!item.pipe) return;
    // Chromium may still be flushing its profile and holding the singleton
    // lock. Retire the flow immediately but keep the directory reserved.
    const closed = Promise.resolve().then(() => item.pipe.close());
    this.retiring.set(flow, {profile:item.profile, closed});
    try { await closed; } finally { this.retiring.delete(flow); }
  }

  async shutdown() {
    await Promise.allSettled([...this.flows.keys(), ...this.retiring.keys()].map(flow => this.finish(flow)));
  }
}
