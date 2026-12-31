import assert from "node:assert/strict";
import test from "node:test";
import {translateBlock,followInline} from "./inline-translation.mjs";

const signal=new AbortController().signal;
test("preserve Chinese labels, even when a model rewrites a marker",async()=>{
  const block={text:"Draft 隐私政策 and 服务条款 pages"};
  assert.equal(await translateBlock(block,async()=>assert.fail("isolated words must stay local"),signal),"起草隐私政策和服务条款页面");
  assert.equal(await translateBlock({text:"Rename 首页 or 产品 tabs"},async()=>assert.fail("isolated words must stay local"),signal),"重命名首页或产品标签页");
  const sentence={text:"Move 首页 above 产品"};
  const calls=[];
  assert.equal(await translateBlock(sentence,async text=>{
    calls.push(text);
    return "把[[#1]]放到[[#2]]上方";
  },signal),"把首页放到产品上方");
  assert.deepEqual(calls,["Move [[#1]] above [[#2]]"]);
  assert.equal(await translateBlock(sentence,async text=>({
    Move:"移动",above:"上方"
  })[text]||"[[#1]][[#1]]",signal),"移动 首页 上方 产品");
});

test("a one-word cell stays separate and long paragraphs respect request limits",async()=>{
  const translate=async text=>{assert.ok(text.length<=1500);return text;};
  for(const text of ["Nothing","a".repeat(1499)+"📰"+"b".repeat(1500)]) {
    assert.equal(await translateBlock({text},translate,signal),text);
  }
});

test("a late translation cannot be applied after the session is stopped",async()=>{
  const controller=new AbortController();
  let finish;
  const events=[];
  const done=new Promise(resolve=>{finish=resolve;});
  followInline({
    mode:()=>"both",signal:controller.signal,report:()=>{},
    sync:async value=>{events.push(value);return {state:"inline",blocks:[{key:"one",text:"Hello"}]};},
    translate:async ()=>{controller.abort();finish();return "你好";}
  });
  await done;
  assert.deepEqual(events.map(e=>e.mode),["both","off"]);
  assert.ok(events.every(e=>!e.updates.length));
});

test("shared cells follow visible keys, while drafts and new sessions stay independent",async t=>{
  const controller=new AbortController();
  t.after(()=>controller.abort());
  const calls=[],result=[];
  let resolveReply,step=0;
  const first=new Promise(resolve=>{resolveReply=resolve;});
  const cell=key=>({key,text:"About 2 minutes"});
  await new Promise((done,fail)=>{
    followInline({
      mode:()=>"both",signal:controller.signal,report:error=>{if(error)fail(error);},
      translate:async (text,source)=>{
        calls.push([source,text]);
        return source==="zh"?"Check it":first;
      },
      sync:async ({mode,updates})=>{
        if (mode==="off") return {};
        result.push(...updates);
        if (++step===1) return {state:"inline",blocks:[cell("a"),cell("b"),{key:"d",draft:true,text:"检查"}]};
        if (step===2) {
          setTimeout(()=>resolveReply("约 2 分钟"),10);
          return {state:"inline",blocks:[cell("b"),cell("c")]};
        }
        if (step===3) return {state:"inline",blocks:[cell("new")]};
        controller.abort();
        done();
        return {};
      }
    });
  });
  assert.deepEqual(calls,[["en","About 2 minutes"],["zh","检查"]]);
  assert.deepEqual(result.map(row=>row.key),["d","b","c","new"]);
  assert.equal(result.at(-1).text,"约 2 分钟");
});
