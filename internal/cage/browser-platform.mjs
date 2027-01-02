// One Chromium process and persistent user data directory per platform account.
// A page keeps its owner across redirects, popups and external identity providers.
import { lstat, mkdir, realpath, readdir, rm } from "node:fs/promises";
import { randomUUID } from "node:crypto";
import { join, resolve } from "node:path";

const platforms = new Set(["claude", "codex", "antigravity", "grok"]);

async function profileDirectory(path, create = true) {
  if (create) await mkdir(path, {recursive:true, mode:0o700});
  const info = await lstat(path);
  if (!info.isDirectory() || info.isSymbolicLink() || await realpath(path) !== resolve(path) ||
      (process.getuid && (info.uid !== process.getuid() || (info.mode & 0o077))))
    throw new Error("Invalid platform browser directory");
  return info;
}

export class PlatformBrowsers {
  constructor({directory, launch, downloadPath, event}) {
    this.directory = directory;
    this.launch = launch;
    this.downloadPath = downloadPath;
    this.event = event;
    this.users = new Map();
    this.targets = new Map();
    this.downloads = new Map();
    this.sequence = 0;
    this.tickets = new Map();
  }

  // The agent serializes new-tab requests. Retire a process before reopening
  // its directory, including while Chromium is flushing the last tab.
  async open(platform, browserProfile) {
    if (!platforms.has(platform)) throw new Error("Invalid browser platform");
    if (browserProfile !== undefined && (typeof browserProfile !== "string" || !/^[a-f0-9]{24}$/.test(browserProfile)))
      throw new Error("Invalid browser profile");
    // Keep unassigned directories intact. Never give an existing cookie jar to
    // a newly registered account, even when it is the platform's first user.
    const key = browserProfile ? platform + "-" + browserProfile : platform;
    this.tickets.delete(key);
    let user = this.users.get(key);
    if (user?.closing || user?.pipe.dead) {
      await user.pipe.closed;
      user = null;
    }
    if (user) {
      const {targetId} = await user.pipe.send("Target.createTarget",{url:"about:blank",background:false});
      this.targets.set(targetId,user);
      return targetId;
    }
    const data = join(this.directory,key);
    await profileDirectory(this.directory);
    await profileDirectory(data);
    const pipe = this.launch(data);
    user = {key, platform, browserProfile, pipe, prefix:"platform-" + ++this.sequence + ":"};
    this.users.set(key,user);
    pipe.onEvent = event => this.receive(user,event);
    pipe.closed.then(() => {
      if (this.users.get(key) === user) this.users.delete(key);
      for (const [guid,owner] of this.downloads) if (owner===user) this.downloads.delete(guid);
      for (const [targetId, owner] of this.targets) {
        if (owner === user) this.receive(user,{method:"Target.targetDestroyed",params:{targetId}});
      }
    });
    try {
      await pipe.send("Browser.getVersion",{},undefined,15000);
      await pipe.send("Browser.setDownloadBehavior",{behavior:"allowAndName",downloadPath:this.downloadPath,eventsEnabled:true});
      await pipe.send("Target.setDiscoverTargets",{discover:true});
      const {targetInfos} = await pipe.send("Target.getTargets");
      const page = targetInfos.find(t=>t.type==="page" && t.url==="about:blank");
      if (!page || this.users.get(key)!==user) throw new Error("Platform browser not ready");
      this.targets.set(page.targetId,user);
      return page.targetId;
    } catch (error) {
      await pipe.close();
      throw error;
    }
  }

  receive(user,event) {
    const {method,params} = event;
    if (event.sessionId) event = {...event,sessionId:user.prefix+event.sessionId};
    if (method==="Target.targetCreated" || method==="Target.targetInfoChanged") {
      const t = params.targetInfo;
      if (t.type!=="page") return;
      this.targets.set(t.targetId,user);
      params.targetInfo = {...t,platform:user.platform,browserProfile:user.browserProfile};
    } else if (method==="Target.targetDestroyed") {
      if (this.targets.get(params.targetId)!==user) return;
      this.targets.delete(params.targetId);
      if (![...this.targets.values()].includes(user) && this.users.get(user.key)===user) {
        user.closing = true;
        void user.pipe.close().catch(()=>{});
      }
    }
    if (method==="Browser.downloadWillBegin") this.downloads.set(params.guid,user);
    if (method==="Browser.downloadProgress" && params.state!=="inProgress") this.downloads.delete(params.guid);
    this.event(event);
  }

  // Window numbers are process-local. Namespace sessions too, so a stale
  // event or input after a restart can never reach a replacement process.
  route(shared) {
    return async (method,params={},session,timeout) => {
      const key = session || params.windowId;
      let user = method==="Browser.cancelDownload" ? this.downloads.get(params.guid) : this.targets.get(params.targetId);
      if (typeof key==="string" && key.startsWith("platform-")) {
        user = [...this.users.values()].find(item=>key.startsWith(item.prefix));
        if (!user) throw new Error("Platform browser closed");
        if (session) session = session.slice(user.prefix.length);
        else params = {...params,windowId:Number(key.slice(user.prefix.length))};
      }
      if (!user) return shared(method,params,session,timeout);
      const result = await user.pipe.send(method,params,session,timeout);
      if (method==="Target.attachToTarget") return {...result,sessionId:user.prefix+result.sessionId};
      if (method==="Browser.getWindowForTarget") return {...result,windowId:user.prefix+result.windowId};
      return result;
    };
  }

  cookies(id,cdp) {
    const user = this.targets.get(id);
    if (!user) return cdp;
    // Storage methods have no target or session. They must go to the
    // selected pipe even when Chromium omits the default context ID.
    return (method,params,session) => session ? cdp(method,params,session) : user.pipe.send(method,params);
  }

  // Serialized with newTab by the agent. Only enumerate existing managed
  // directories. A launch invalidates the confirmation, even after closing.
  async inventory() {
    try { await profileDirectory(this.directory,false); }
    catch (e) { if (e.code==="ENOENT") return []; throw e; }
    const users = [];
    this.tickets.clear();
    for (const entry of await readdir(this.directory,{withFileTypes:true})) {
      const key=entry.name;
      const parts=/^([a-z]+)(?:-([a-f0-9]{24}))?$/.exec(key);
      if (!parts || !platforms.has(parts[1]) || !entry.isDirectory()) continue;
      const info=await profileDirectory(join(this.directory,key),false);
      const running=this.users.has(key);
      const ticket=running ? undefined : randomUUID();
      if (ticket) this.tickets.set(key,{ticket,dev:info.dev,ino:info.ino,until:Date.now()+60000});
      users.push({platform:parts[1],browserProfile:parts[2],running,ticket});
    }
    return users;
  }

  async forget(platform,profile,ticket) {
    if (!platforms.has(platform) || (profile!==undefined && (typeof profile!=="string" || !/^[a-f0-9]{24}$/.test(profile))))
      throw new Error("Invalid browser profile");
    const key=profile ? platform+"-"+profile : platform;
    const previous=this.tickets.get(key);
    if (!previous || ticket!==previous.ticket || previous.until<Date.now() || this.users.has(key))
      throw new Error("浏览器用户状态已变化，请刷新后重试");
    this.tickets.delete(key);
    await profileDirectory(this.directory,false);
    const dir=join(this.directory,key);
    const info=await profileDirectory(dir,false);
    if (info.dev!==previous.dev || info.ino!==previous.ino || this.users.has(key))
      throw new Error("浏览器资料已变化，请重新检查");
    // A lock can also indicate an orphaned process outside the controller.
    try { await lstat(join(dir,"SingletonLock")); throw new Error("请先关闭此浏览器用户"); }
    catch (e) { if (e.code!=="ENOENT") throw e; }
    await rm(dir,{recursive:true});
    return {ok:true};
  }

  async shutdown() {
    await Promise.allSettled([...this.users.values()].map(user=>user.pipe.close()));
  }
}
