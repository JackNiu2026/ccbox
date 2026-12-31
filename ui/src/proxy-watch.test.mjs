import test from "node:test";
import assert from "node:assert/strict";
import { createProxyReader, waitProxyJob } from "./proxy-watch.mjs";

test("C10 ignore a stale poll after a newer import or unmount", async()=>{
 const reader=createProxyReader();
 for(const rejected of [false,true]){
   const old=Promise.withResolvers();
   const pending=reader.read(()=>old.promise);
   assert.equal(await reader.read(async()=>"imported"),"imported");
   if(rejected)old.reject(Error("late error"));else old.resolve("stale");
   assert.equal(await pending,undefined);
 }
 const result=reader.read(async()=>"before close");
 reader.invalidate();
 assert.equal(await result,undefined);
});
test("C11 observation stops on abort or a different job",async()=>{
 const c=new AbortController();let calls=0;
 const pending=waitProxyJob("current",async()=>{calls++;return {id:"current",running:true}},c.signal);
 c.abort();
 await assert.rejects(pending,{name:"AbortError"});
 assert.equal(calls,0);
 await assert.rejects(waitProxyJob("current",async()=>({id:"other"}),new AbortController().signal),/替代/);
 assert.equal((await waitProxyJob("current",async()=>({id:"current"}),new AbortController().signal)).id,"current");
});