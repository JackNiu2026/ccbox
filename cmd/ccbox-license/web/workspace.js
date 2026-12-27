// Group by the job to be done. Each tab keeps its own route and server permissions.
export function workspaceUI({h, icon, api, query, toast, navigate, linkTo, session, availableRoutes, openDialog, userDialog,
  business, issueDialog, lookupDialog, route, pageHead, stat, table, pager, fmtTime, download, toCSV, stamp, fetchAll, busy}) {
  const action = (text,onclick,kind="")=>h("button",{class:"btn "+kind,type:"button",onclick},text);
  const can = id => availableRoutes().some(p=>p.id===id);
  const owner = ()=>session()?.role==="owner";
  const money = n=>"¥"+(n/100).toLocaleString("zh-CN",{minimumFractionDigits:2,maximumFractionDigits:2});
  const note = text=>h("p",{class:"biz-note"},text);
  const tabs = [
    ["home","工作台","overview",[["overview","经营概览"],["business","数据分析"]]],
    ["people","用户管理","users",[["users","用户列表"],["reminders","到期跟进"],["devices","设备授权"]]],
    ["cards","激活码管理","codes",[["codes","激活码列表"],["batches","批次管理"],["codes","库存预警","inventory"]]],
    ["orders","订单管理","audit",[["sales","全部订单"],["sales","客户端订单","client"],["sales","外部订单","external"],["sales","退款记录","refunds"],["sales","渠道管理","channels"]]],
    ["goods","商品管理","batches",[["products","商品列表"],["products","商品分类","categories"],["products","供应商商品","supplier"],["products","商城设置","storefront"]]],
    ["system","系统管理","settings",[["settings","基础设置"],["updates","版本管理"],["permissions","权限管理"],["audit","操作日志"],["security","安全设置"]]]
  ];
  function groups(){
    return tabs.map(([id,label,glyph,items])=>({id,label,glyph,items:items.filter(([route,,tab])=>
      can(route) && (!["client","channels","inventory"].includes(tab)||business.canEdit()))})).filter(g=>g.items.length);
  }
  function side(){
    return h("nav",{class:"nav","aria-label":"管理导航"},groups().map(g=>
      h("a",{href:linkTo(g.items[0][0]),title:g.label,"aria-label":g.label,dataset:{group:g.id}},icon(g.glyph),h("span",{},g.label))));
  }
  function subnav(current,params){
    const group=groups().find(g=>g.items.some(([id])=>id===current.id));
    for(const link of document.querySelectorAll(".nav a")){
      if(link.dataset.group===group?.id)link.setAttribute("aria-current","page");
      else link.removeAttribute("aria-current");
    }
    if(!group)return null;
    let tab=params.get("tab")||"";
    if(!group.items.some(([id,,key=""])=>id===current.id&&key===tab)){
      params.delete("tab");tab="";
    }
    if(group.items.length<2)return null;
    return h("nav",{class:"subnav","aria-label":group.label},group.items.map(([id,title,key=""])=>
      h("a",{href:linkTo(id)+query({tab:key}),"aria-current":current.id===id&&tab===key?"page":undefined},title)));
  }
  function search(){
    if(!can("search")||document.querySelector("dialog[open]"))return;
    const input=h("input",{type:"search",placeholder:"用户名、订单号、设备、批次或激活码尾号","aria-label":"全局搜索",autocomplete:"off",maxlength:128});
    const results=h("div",{"aria-live":"polite",class:"quick-results"});
    let sequence=0, timer;
    const dialog=openDialog({title:"全局搜索",wide:true,body:[input,results],
      onClose:()=>{clearTimeout(timer);sequence++},footer:action("查询完整激活码",()=>{dialog.close();lookupDialog(route)})});
    function open(item){
      dialog.close();
      if(item.type==="users")return userDialog(item.id,route);
      if(item.type==="client")return navigate("sales",{tab:"client",q:item.id});
      navigate(item.type,{q:item.id});
    }
    const kinds={users:"用户",codes:"激活码",devices:"设备",sales:"外部订单",client:"客户端订单",batches:"批次"};
    function update(){
      const token=++sequence,q=input.value.trim();
      clearTimeout(timer);
      results.replaceChildren(note("输入至少两个字符。完整激活码请使用下方专用查询。"));
      if(q.length<2 || (q.includes("-") && /^[a-f0-9]{32}$/i.test(q.replaceAll("-",""))))return;
      results.replaceChildren(note("正在查询…"));
      timer=setTimeout(async()=>{
        try{
          const key=/^[a-f\d]{32}$/i.test(q)?q.slice(0,20):q;
          const data=await api("search"+query({q:key,size:8}));
          if(token!==sequence||!dialog.open)return;
          results.replaceChildren(...data.items.map(item=>h("button",{type:"button",onclick:()=>open(item)},
            h("small",{},kinds[item.type]),h("span",{},item.label||item.id),h("code",{},item.id.slice(0,12)))));
          if(!data.total)results.append(note("没有找到匹配记录"));
          if(data.total>data.items.length)results.append(action("查看全部 "+data.total+" 条",()=>{dialog.close();navigate("search",{q:key})}));
        }catch(e){if(token===sequence)results.replaceChildren(note(e.message))}
      },250);
    }
    input.addEventListener("input",update);
    input.addEventListener("keydown",e=>{if(e.key==="Enter"){e.preventDefault();results.querySelector("button")?.click()}});
    update();input.focus();
  }
  function tasks(data, pending){
    const entries=[];
    if(pending>0)entries.push(["到期待跟进",pending+" 位用户","reminders",{pending:1}]);
    if(data){
      for(const [days,n] of Object.entries(data.inventory)){
        if(n<=data.threshold)entries.push([days+" 天卡库存偏低","剩余 "+n+" 枚","codes",{tab:"inventory"}]);
      }
      if(data.unmatched)entries.push(["客户端订单待核对",data.unmatched+" 笔","sales",{tab:"client",status:"unmatched"}]);
      if(data.review)entries.push(["退款待审核",data.review+" 笔","sales",{tab:"refunds"}]);
      if(owner()&&data.login_failures)entries.push(["近 24 小时登录失败",data.login_failures+" 次","audit",{action:"login"}]);
      if(owner()&&!data.audit_ok)entries.push(["操作日志读取异常","查看","audit",{}]);
    }
    return entries.length?h("div",{class:"task-list"},entries.map(([name,value,id,params])=>
      h("a",{href:linkTo(id)+query(params),onclick:()=>document.querySelector("dialog[open]")?.close()},
        h("strong",{},name),h("span",{},value,"  ›")))):note("暂无待处理事项");
  }
  async function notifications(){
    const body=h("div",{},note("正在读取…"));
    openDialog({title:"待办提醒",body});
    try{
      const data=business.canEdit()?await api("business"):null;
      const count=data?data.expiring-data.followed:(await api("reminders?pending=1&size=1")).total;
      body.replaceChildren(tasks(data,count));
    }catch(e){body.replaceChildren(note(e.message))}
  }
  function topbar(){
    if(!can("search"))return null;
    return h("div",{class:"workspace-tools"},
      h("button",{type:"button",class:"quick-search",onclick:search,"aria-label":"全局搜索"},icon("search"),h("span",{},"搜索用户、订单、设备或卡尾号"),h("kbd",{},"Ctrl K")),
      h("button",{type:"button",class:"btn ghost",onclick:notifications,"aria-label":"待办提醒"},icon("bell"),h("span",{},"待办")),
      business.canEdit()?action("生成激活码",()=>issueDialog(route),"primary"):action("查询激活码",()=>lookupDialog(route),"primary"));
  }
  document.addEventListener("keydown",e=>{
    if(session()&&can("search")&&(e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="k"){
      e.preventDefault();search();
    }
  });
  function card(title,...children){
    return h("section",{class:"card biz-panel"},h("h2",{},title),...children);
  }
  async function home(view,params,alive){
    const edit=business.canEdit();
    const [base,report,pending]=await Promise.all([api("overview"),edit?api("business").catch(()=>null):null,
      edit?null:api("reminders?pending=1&size=1")]);
    if(!alive())return;
    const today=report?.days.at(-1),prev=report?.days.at(-2);
    const change=(a,b)=>b?"较昨日 "+(a>b?"+":"")+((a-b)*100/b).toFixed(1)+"%":"昨日暂无基数";
    const todo=report?report.expiring-report.followed:pending?.total;
    const links=h("div",{class:"biz-actions"},
      action("查询用户",search),action("查询激活码",()=>lookupDialog(route)),
      edit&&action("登记订单",()=>business.fromCode({})),
      can("products")&&action("新增商品",()=>navigate("products",{create:1})));
    view.append(pageHead("工作台","数据更新于 "+fmtTime(base.generated)+" · 按北京时间统计",action("刷新",route)),
      report?h("div",{class:"stats focus-stats"},
        stat("今日实收",money(today.gross),change(today.gross,prev.gross),"var(--brand)"),
        stat("本月净收入",money(report.month.gross-report.month.refunds),"本月退款 "+money(report.month.refunds),"var(--ok)"),
        stat("有效付费用户",report.active_paid,"累计付费账户 "+report.buyers,"var(--info)"),
        stat("今日新增用户",today.registered,change(today.registered,prev.registered),"var(--brand)")):
        h("div",{class:"stats"},stat("注册用户",base.users.total),stat("有效设备",base.devices.active),
          stat("激活码已兑换",base.codes.redeemed),stat("7 天内到期用户",base.users.expiring)),
      h("div",{class:"grid-2 workspace-pair"},card("待办事项",edit&&!report?note("经营数据读取失败，请刷新重试。"):tasks(report,todo)),
        card("快捷操作",links,note("发放激活码不会产生收入。已收款的外部订单需要单独登记。"))));
    if(report){
      view.append(h("div",{class:"grid-2"},business.chart("近 30 天 · 实收",report.days,"gross",money),
        business.chart("近 30 天 · 注册",report.days,"registered")),
        h("div",{class:"grid-2"},card("转化与续费",h("div",{class:"stats"},
          stat("试用转付费率",business.percent(report.converted,report.trials),report.converted+" / "+report.trials+" 次试用"),
          stat("续费账户占比",business.percent(report.renewed,report.buyers),report.renewed+" / "+report.buyers+" 位买家"))),
        business.distribution("累计渠道订单",Object.fromEntries(Object.entries(report.channels).map(([k,v])=>[k,v.orders])),"暂无记录")));
    }
  }
  function dateFilter(params){
    const date=n=>new Date(Date.now()+28800000-n*86400000).toISOString().slice(0,10);
    const today=date(0);
    const field=(label,value)=>h("input",{type:"date","aria-label":label,required:true,value,max:today});
    const start=field("开始日期",params.get("from")||date(29)),end=field("结束日期",params.get("to")||today);
    const ranges=[["今日",today,today],["昨日",date(1),date(1)],["近 7 天",date(6),today],["近 30 天",date(29),today],["本月",today.slice(0,8)+"01",today]];
    return h("form",{class:"toolbar date-range",onsubmit:e=>{
      e.preventDefault();
      if(end.value<start.value||end.valueAsNumber-start.valueAsNumber>365*86400000)return toast("日期范围应为 1 到 366 天","error");
      navigate("business",{from:start.value,to:end.value});
    }},h("div",{class:"chips"},ranges.map(([title,from,to])=>
      h("button",{type:"button","aria-pressed":String(start.value===from&&end.value===to),onclick:()=>navigate("business",{from,to})},title))),
      start,"至",end,h("button",{class:"btn",type:"submit"},"应用"));
  }
  async function inventory(view,params,alive){
    const info=await api("business");
    if(!alive())return;
    view.append(pageHead("库存预警","仅统计未售出、未兑换的激活码。",action("设置预警线",()=>business.limitEditor(info))),
      card("当前库存",table(["授权时长","可用库存","预警线","状态","操作"],Object.entries(info.inventory).map(([days,n])=>
        h("tr",{},h("td",{},days+" 天"),h("td",{},n),h("td",{},info.threshold),
        h("td",{},h("span",{class:"biz-status"+(n<=info.threshold?" warn":"")},n<=info.threshold?"库存偏低":"充足")),
        h("td",{},action("补充库存",()=>issueDialog(route,Number(days)),"small")))))));
  }
  const orderStates={paid:"已收款",refunded:"有退款",pending:"待支付",cancelled:"已取消",expired:"已过期",review:"退款审核中",
    checking:"核对中",refunding:"退款中",processing:"交付中",exception:"待人工复核"};
  const orderTitle=o=>o.product||("CCBox · "+o.days+" 天授权");
  function orderDetails(o){
    const detail=[["订单号",o.id],["来源",o.channel],["用户",o.username||o.account||"待关联"],["商品",orderTitle(o)],
      ["状态",orderStates[o.state]||o.state],["实收",money(o.fee)],["支付流水",o.transaction],["付款时间",fmtTime(o.paid)],
      ["退款",money(o.refund||0)],["退款时间",o.returned&&fmtTime(o.returned)],["批次",o.batch],["登记人",o.operator]];
    const dialog=openDialog({title:"订单详情",body:h("dl",{class:"kv"},detail.filter(([,v])=>v).flatMap(([k,v])=>[h("dt",{},k),h("dd",{},v)])),
      description:o.mismatch?"兑换账户与登记账户不一致，未计入该账户的购买统计。":o.duplicate?"同编号外部订单已排除，请检查登记记录。":o.mock?"模拟支付，不计收入。":null,
      footer:[o.account&&action("用户详情",()=>{dialog.close();userDialog(o.account,route)}),
        action(o.source==="client"?"查看客户端订单":"查看外部订单",()=>{dialog.close();navigate("sales",{tab:o.source,q:o.id})},"primary")]});
  }
  async function orders(view,params,alive){
    const tab=params.get("tab")||"";
    if(tab==="external")return business.orders(view,params,alive);
    if(tab==="channels"){
      const info=await api("sales?size=1");
      if(!alive())return;
      view.append(pageHead("渠道管理","管理外部订单的销售渠道。停用后保留历史记录。",action("管理渠道",()=>business.channelEditor(info),"primary")),
        card("销售渠道",table(["名称","状态"],Object.entries(info.channels).map(([name,enabled])=>
          h("tr",{},h("td",{},name),h("td",{},enabled?"启用":"停用"))))));
      return;
    }
    const scope=tab==="refunds"?"refunds":"all";
    const filters={account:params.get("account")||"",q:params.get("q")||"",source:params.get("source")||"",status:params.get("status")||""};
    const data=await api("sales"+query({...filters,scope,page:params.get("page")}));
    if(!alive())return;
    const search=h("input",{type:"search","aria-label":"订单搜索",value:filters.q,placeholder:"订单号、账户、商品或流水"});
    const select=(label,list,value)=>h("select",{"aria-label":label},Object.entries(list).map(([k,v])=>h("option",{value:k,selected:k===value},v)));
    const source=select("订单来源",{"":"全部来源",external:"外部订单",client:"客户端订单"},filters.source);
    const state=select("订单状态",{"":"全部状态",...(tab?{review:"退款审核中",refunding:"退款中",refunded:"有退款"}:orderStates)},filters.status);
    const exportRows=async e=>{
      try{
        const rows=await busy(e.currentTarget,"导出中…",()=>fetchAll("sales",{scope,...filters}));
        download("ccbox-orders-"+stamp()+".csv",toCSV([["订单号","渠道","账户","商品","状态","实收（分）","已退（分）","支付时间","备注"],
          ...rows.map(o=>[o.id,o.channel,o.username||o.account,orderTitle(o),orderStates[o.state]||o.state,o.fee,o.refund||0,fmtTime(o.paid),o.mock?"模拟支付":o.mismatch?"兑换账户不一致":o.duplicate?"已合并同号记录":""])]),"text/csv");
      }catch(err){toast(err.message,"error")}
    };
    view.append(pageHead(tab?"退款记录":"全部订单",business.canEdit()?"汇总客户端和外部订单。匹配已支付客户端订单号或流水号的手工记录仅保留在外部台账。":"仅显示权限范围内的外部订单。",
      action("导出 CSV",exportRows),business.canEdit()&&action("登记订单",()=>business.recordSale(data.channels),"primary")),
      filters.account&&note("当前仅显示账户 "+filters.account+" 的订单，重置可查看全部。"),
      h("form",{class:"toolbar biz-actions",onsubmit:e=>{
        e.preventDefault();navigate("sales",{tab,account:filters.account,q:search.value.trim(),source:business.canEdit()?source.value:"",status:state.value});
      }},search,business.canEdit()&&source,state,h("button",{type:"submit",class:"btn"},"查询"),action("重置",()=>navigate("sales",{tab}))),
      h("section",{class:"card"},data.items.length?table(["订单 / 时间","用户","商品","来源","实收 / 已退","状态","操作"],
        data.items.map(o=>h("tr",{},h("td",{},o.id,note(fmtTime(o.created))),h("td",{},o.username||o.account?.slice(0,12)||"待关联",o.mismatch&&h("span",{class:"biz-status warn"},"兑换账户不一致")),
          h("td",{},orderTitle(o)),h("td",{},o.channel,o.duplicate&&note("已合并同号记录")),
          h("td",{},money(o.fee),o.refund>0&&note("已退 "+money(o.refund))),h("td",{},orderStates[o.state]||o.state),
          h("td",{},action("详情",()=>orderDetails(o),"small"))))):h("p",{class:"empty-mini"},"暂无匹配订单"),
        pager(data,page=>navigate("sales",{...filters,tab,page}))));
  }
  return {side,subnav,topbar,home,dateFilter,inventory,orders,orderDetails};
}
