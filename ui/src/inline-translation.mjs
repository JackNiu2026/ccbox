import {translateText} from "./translation.mjs";

// Short fragments around preserved product labels have little context.
// Do not send a lone conjunction or a suffix to a sentence translator.
const connectors=new Map([["and","和"],["or","或"],["and/or","和/或"],["versus","与"],["vs","与"],["vs.","与"]]);
const uiNouns=new Map([
  ["page","页面"],["pages","页面"],["button","按钮"],["buttons","按钮"],
  ["tab","标签页"],["tabs","标签页"],["link","链接"],["links","链接"],
  ["menu","菜单"],["menus","菜单"],["dialog","对话框"],["field","字段"],["fields","字段"],
  ["screen","界面"],["screens","界面"],["section","部分"],["sections","部分"],
]);
const actions=new Map([
  ["draft","起草"],["create","创建"],["edit","编辑"],["update","更新"],["remove","移除"],
  ["add","添加"],["delete","删除"],["open","打开"],["rename","重命名"],["check","检查"],
]);

// Keep Chinese product names and labels verbatim. Each cell stays independent,
// including one-word values, and hard line breaks never join adjacent cells.
export async function translateBlock(block, translate, signal) {
  const source = block.draft ? "zh" : "en";
  // Keep each sentence together for the model. If the backend rewrites,
  // drops or duplicates a marker, fall back to the text between labels.
  const linkedLabels=/\p{Script=Han}\s+(?:and|or|and\/or|versus|vs\.?)\s+\p{Script=Han}/iu.test(block.text);
  if (!block.draft && !linkedLabels && block.text.length<=1200 && /\p{Script=Han}/u.test(block.text) &&
      !/\[\[|[\r\n]/.test(block.text)) {
    const labels=[];
    const masked=block.text.replace(/\p{Script=Han}+/gu,name=>"[[#"+labels.push(name)+"]]");
    const value=await translateText(masked,source,translate,signal);
    const tokens=value.match(/\[\[#\d+\]\]/g) || [];
    if (tokens.length===labels.length && labels.every((_,i)=>tokens.includes("[[#"+(i+1)+"]]"))) {
      return value.replace(/\[\[#(\d+)\]\]/g,(_,n)=>labels[Number(n)-1]);
    }
  }
  const pieces = block.draft ? [block.text] :
    block.text.split(/(\p{Script=Han}[\p{Script=Han}，、。！？]*|\r?\n+)/u);
  for (let i=0; i<pieces.length; i+=2) {
    const part=pieces[i];
    if (linkedLabels && !block.draft) {
      const word=part.trim().toLowerCase();
      const local=(i===0 ? actions : i===pieces.length-1 ? uiNouns : connectors).get(word);
      if (local) { pieces[i]=local; continue; }
    }
    if (source==="en" && !/[a-z]{2}/i.test(part)) continue;
    const chunks=[];
    let tail=part;
    while (tail.length>1500) {
      let cut=tail.lastIndexOf(" ",1500);
      if (cut<500) cut=1500;
      if (/[\uD800-\uDBFF]/.test(tail[cut-1])) cut--;
      chunks.push(tail.slice(0,cut));
      tail=tail.slice(cut);
    }
    chunks.push(tail);
    const result=[];
    for (const chunk of chunks) result.push(await translateText(chunk,source,translate,signal));
    pieces[i]=result.join("");
  }
  const value=pieces.join("").trim();
  if (!value || value.length>6000 || block.draft && !/[a-z]/i.test(value)) throw Error("Invalid translation");
  return value;
}

// Page polling stays independent of the model. A slow result cannot hold up
// navigation checks, draft translation or removal of superseded text.
export function followInline({sync, translate, report, mode, signal}) {
  const session=crypto.randomUUID();
  const jobs=new Map(), cache=new Map(), ready=new Map();
  let timer, retryAt=0, failure=null, stopped=false;
  const stop=()=>{
    if (stopped) return;
    stopped=true;
    clearTimeout(timer);
    for (const job of jobs.values()) job.abort();
    jobs.clear();
    ready.clear();
    cache.clear();
    void sync({session,mode:"off",updates:[]}).catch(()=>{});
  };
  signal.addEventListener("abort",stop,{once:true});
  function start(block,group,keys) {
    const controller=new AbortController();
    const task={keys,signal:controller.signal,abort:()=>controller.abort()};
    jobs.set(group,task);
    const cached=async (text,source,active)=>{
      const key=source+"\n"+text;
      if (!block.draft && cache.has(key)) {
        const hit=cache.get(key);
        cache.delete(key);
        cache.set(key,hit);
        return hit;
      }
      const value=await translate(text,source,active);
      active.throwIfAborted();
      if (!block.draft) {
        if (cache.size>=256) cache.delete(cache.keys().next().value);
        cache.set(key,value);
      }
      return value;
    };
    translateBlock(block,cached,task.signal).then(text=>{
      if (task.signal.aborted) return;
      if (text.length>6000) throw Error("Invalid translation");
      for (const key of task.keys) ready.set(key,text);
      if (Date.now()>=retryAt) failure=null;
    }).catch(error=>{
      if (task.signal.aborted) return;
      failure=error;
      retryAt=Date.now()+(error.status===429 ? 30000 : 3500);
    }).finally(()=>{if (jobs.get(group)===task) jobs.delete(group);});
  }
  async function tick() {
    if (stopped) return;
    let delay=400;
    try {
      const updates=[...ready].slice(0,2).map(([key,text])=>({key,text}));
      const result=await sync({session,mode:mode(),updates},signal);
      if (stopped) return;
      if (result.state==="changed") throw Object.assign(Error(),{status:410});
      if (!["inline","hidden"].includes(result.state)) throw Object.assign(Error(),{status:501});
      for (const item of updates) ready.delete(item.key);
      const pending=result.blocks||[];
      const current=new Set(pending.map(b=>b.key));
      for (const key of ready.keys()) if (!current.has(key)) ready.delete(key);
      // A repeated cell can disappear or be recycled independently. Bind a
      // shared translation to the current set of visible DOM keys only.
      const groups=new Map();
      for (const block of pending) {
        if (ready.has(block.key)) continue;
        const group=block.draft ? "draft:"+block.key : "reply:"+block.text;
        if (!groups.has(group)) groups.set(group,{block,keys:[]});
        groups.get(group).keys.push(block.key);
      }
      for (const [group,task] of jobs) {
        if (groups.has(group)) task.keys=groups.get(group).keys;
        else { task.abort(); jobs.delete(group); }
      }
      if (Date.now()>=retryAt) {
        for (const [group,{block,keys}] of groups) {
          if (jobs.has(group) || jobs.size>=(block.draft?3:2)) continue;
          start(block,group,keys);
        }
        if (!pending.length) failure=null;
      }
      report(failure,result);
      if (pending.length || ready.size) delay=220;
    } catch (error) {
      if (stopped) return;
      for (const task of jobs.values()) task.abort();
      jobs.clear();
      ready.clear();
      report(error);
      if ([403,410,501].includes(error.status)) { stop(); return; }
      delay=1600;
    }
    if (!stopped) timer=setTimeout(tick,delay);
  }
  void tick();
}
