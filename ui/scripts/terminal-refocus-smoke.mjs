import { createWorkbench } from "./workbench-fixture.mjs";
import assert from "node:assert/strict";
const inputs=[];
const {page,browser,state,errors}=await createWorkbench({
  url: process.env.CAGE_UI_URL, mockWebSockets:false,
  beforeNavigate: page => page.routeWebSocket("**/api/**", ws=>{
    if(!ws.url().includes("/terminals/")) return ws.close();
    ws.onMessage(raw=>{const m=JSON.parse(raw); if(m.type==="input"){inputs.push(m.data); ws.send(Buffer.from("echo-"+m.data));}});
    ws.send(Buffer.from("ready"));
  })
});
try{
  page.setDefaultTimeout(6500);
  state.status.ready=state.status.vm_running=true;
  state.terminals=[{id:"a",workspace:state.settings.workspace,title:"终端 A",kind:"claude"}];
  await page.getByRole("button", { name: "终端与会话", exact: true }).click();
  const tab=page.getByRole("tab",{name:"终端 A",exact:true}).first();
  await tab.click();
  const view=page.locator(".terminal-lane[data-focused=true] .terminal-view:visible");
  await view.locator(".xterm-rows").getByText(/ready/).first().waitFor();
  const input=view.locator(".xterm-helper-textarea");
  for (const key of ["1","2","3"]) {
    if(key==="2") await tab.click();
    if(key==="3") await input.evaluate(node=>{node.blur();node.click()});
    await page.waitForFunction(()=>document.activeElement?.classList.contains("xterm-helper-textarea"),null,{timeout:2500});
    await page.keyboard.press(key);
    await view.locator(".xterm-rows").getByText(new RegExp("echo-"+key)).first().waitFor();
    assert.deepEqual(inputs.splice(0),[key]);
  }
  assert.deepEqual(errors,[]);
  console.log("Terminal refocus passed");
}finally{await browser.close()}
