// A private child pipe, never a remote debugging port. Only this controller
// can call CDP. The per-instance Unix socket speaks the fixed translation
// protocol, not CDP, and never accepts a target, a script or a URL.
import {createServer} from "node:http";
import {chmod,unlink} from "node:fs/promises";
import {pathToFileURL} from "node:url";
import {BrowserPipe} from "./browser-phone.mjs";
import {inlineClaude} from "./browser-inline.mjs";

export function desktopReader(send) {
  let attached, current;
  const hidden={state:"hidden",blocks:[],text:""};
  async function release() {
    const old=attached;
    attached=current=null;
    if (old) await send("Target.detachFromTarget",{sessionId:old}).catch(()=>{});
  }
  return async input=>{
    if (!["both","zh","off"].includes(input.mode) || !/^[a-f0-9-]{36}$/.test(input.session) ||
        !Array.isArray(input.updates) || input.updates.length>8 ||
        input.updates.some(v=>!/^[a-f0-9-]{36}$/.test(v.key) || typeof v.text!=="string" || v.text.length>12000))
      throw Error("Invalid translation");
    const {targetInfos}=await send("Target.getTargets");
    const candidates=targetInfos.filter(t=>{
      if (!["page","webview"].includes(t.type) || !t.url.startsWith("https://claude.ai/")) return false;
      const {pathname}=new URL(t.url);
      return /^\/(?:(?:chat\/|code\/session_)[\w-]+|new|code(?:\/new)?)?\/?$/.test(pathname);
    });
    // Never guess between conversations or inspect a login or preview window.
    if (candidates.length!==1) { await release(); return hidden; }
    const {targetId,url}=candidates[0];
    const path=new URL(url).pathname;
    try {
      if (current!==targetId) {
        await release();
        attached=(await send("Target.attachToTarget",{targetId,flatten:true})).sessionId;
        current=targetId;
      }
      const {frameTree:{frame}}=await send("Page.getFrameTree",{},attached);
      if (frame.url!==url) return hidden;
      const {executionContextId}=await send("Page.createIsolatedWorld",{frameId:frame.id,worldName:"ccbox-translation"},attached);
      const invoke="("+inlineClaude.toString()+")("+JSON.stringify(path)+","+JSON.stringify(input)+")";
      const {result,exceptionDetails}=await send("Runtime.evaluate",{
        contextId:executionContextId,returnByValue:true,timeout:1200,
        expression:'document.hasFocus() ? '+invoke+' : (globalThis.ccboxInline?.stop(), null)'
      },attached);
      if (exceptionDetails) throw Error("Unable to render translation");
      if (input.mode==="off") await release();
      return result.value || hidden;
    } catch (error) { await release(); throw error; }
  };
}

async function launch() {
  const runtime=process.env.XDG_RUNTIME_DIR;
  if (!/^\/run\/(?:cage-desktop|ccbox-claude-desktop-[234])$/.test(runtime)) throw Error("Invalid runtime");
  const socket=runtime+"/translation.sock";
  const pipe=new BrowserPipe("/usr/bin/python3",["-I","/usr/local/bin/client_runtime.py","claude-desktop",...process.argv.slice(2),"--remote-debugging-pipe"],{optional:true});
  let busy=false;
  const read=desktopReader(pipe.send.bind(pipe));
  const server=createServer(async(req,res)=>{
    if (req.method!=="POST" || req.url!=="/sync" || req.headers["content-type"]!=="application/json" ||
        !(Number(req.headers["content-length"])<=65536) || busy) return res.writeHead(409).end();
    busy=true;
    try {
      let data="";
      req.setEncoding("utf8");
      for await (const chunk of req) data+=chunk;
      const value=await read(JSON.parse(data));
      res.writeHead(200,{"Content-Type":"application/json"}).end(JSON.stringify(value));
    } catch { res.writeHead(409).end(); }
    finally { busy=false; }
  });
  server.requestTimeout=3000;
  server.on("error",()=>server.close());
  pipe.process.once("exit",code=>{ server.close(); process.exitCode=code??1; });
  pipe.process.once("error",()=>{process.exitCode=1;});
  // An Electron distribution that ignores the flag must still run normally.
  try {
    await unlink(socket).catch(()=>{});
    await pipe.send("Browser.getVersion");
    if (!pipe.dead) server.listen(socket,()=>{ void chmod(socket,0o600).catch(()=>server.close()); });
  } catch { /* No capability signal. Keep the existing desktop controls. */ }
}
if (process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) await launch();
