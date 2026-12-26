import test from "node:test";
import assert from "node:assert/strict";
import { archivedTargetsMatch } from "./archive-targets.mjs";
test("stale single and bulk confirmations cannot delete a changed target",()=>{
 const a={id:"a",title:"alpha",workspace:"a",pinned:true},b={...a,id:"b"};
 assert.ok(archivedTargetsMatch([a,b],[b,a],true));
 for(const patch of [{title:"new"},{workspace:"x"},{deleting:true},{worktree:"x"},{pinned:false}])
   assert.equal(archivedTargetsMatch([a,b],[a,{...b,...patch}],true),false);
 assert.equal(archivedTargetsMatch([b],[a]),false);
});
