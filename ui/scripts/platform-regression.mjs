// Serve only the compiled UI on a random loopback port. No installed workbench.
import {createServer} from "node:http";
import {readFile} from "node:fs/promises";
import {spawn} from "node:child_process";
import {once} from "node:events";
import {fileURLToPath} from "node:url";

const web=new URL("../../internal/workbench/web/",import.meta.url);
const types={js:"application/javascript",css:"text/css",svg:"image/svg+xml",png:"image/png",webp:"image/webp",html:"text/html",woff2:"font/woff2"};
const server=createServer(async(req,res)=>{
  const path=new URL(req.url,"http://127.0.0.1").pathname;
  if (!/^\/(assets\/[-.\w]+|index.html)?$/.test(path)) return res.writeHead(404).end();
  const name=path==="/"?"index.html":path.slice(1);
  try {
    res.setHeader("Content-Type",types[name.split(".").at(-1)]||"application/octet-stream");
    res.end(await readFile(new URL(name,web)));
  } catch {res.writeHead(404).end();}
});
await readFile(new URL("index.html",web));
server.listen(0,"127.0.0.1");
await once(server,"listening");
try {
  for(const name of ["browser-accounts","browser-lifecycle","ai-clients","platform-management","alipay-page",
    "storage-recovery","claude-desktop-update","claude-accounts-navigation","browser-close","claude-desktop"]){
    const file=fileURLToPath(new URL("./"+name+"-smoke.mjs",import.meta.url));
    const child=spawn(process.execPath,[file],{stdio:"inherit",env:{...process.env,CAGE_UI_URL:"http://127.0.0.1:"+server.address().port}});
    const [code]=await once(child,"exit");
    console.log(code===0?"OK":"FAIL",name);
    if(code!==0) process.exitCode=1;
  }
} finally { server.close(); }
