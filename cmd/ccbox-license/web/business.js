// Operator tools use the admin console's text-only DOM helpers and same-origin API.
export function businessUI({h,api,query,navigate,route,toast,table,pager,stat,pageHead,openDialog,userDialog,fmtTime,role}) {
  const money = n => '¥'+(n/100).toFixed(2);
  const percent = (n,d) => d ? (100*n/d).toFixed(1)+'%' : '—';
  const canEdit = () => ['owner','operations'].includes(role());
  const action = (text,onclick,primary=false) => h('button',{type:'button',class:'btn'+(primary?' primary':''),onclick},text);
  const row = (...cells) => h('tr',{},cells.map(c=>h('td',{},c)));
  const note = text=>h('p',{class:'biz-note'},text);
  const panel = (title,...body)=>h('section',{class:'card biz-panel'},h('h2',{},title),...body);
  const stats = (...cards)=>h('div',{class:'stats'},...cards);
  const input = (name,placeholder,attrs={})=>h('input',{name,placeholder,'aria-label':placeholder,...attrs});
  const field = (label,control)=>h('label',{class:'field'},label,control);
  const select = (label,options,value='')=>h('select',{'aria-label':label},options.map(([key,title])=>h('option',{value:key,selected:key===value},title)));
  const buttons = (...list)=>h('div',{class:'biz-actions'},list);
  const status = (text,alert=false)=>h('span',{class:'biz-status'+(alert?' warn':'')},text);
  function edit(title,description,fields,submit,save) {
    const error=h('div',{role:'alert',class:'form-error'});
    const send=h('button',{class:'btn primary',type:'submit'},submit);
    const form=h('form',{class:'biz-form',onsubmit:async e=>{
      e.preventDefault();
      if(send.disabled)return;
      send.disabled=true;
      try {await save();dialog.close();toast('已保存');route();}
      catch(failure){error.textContent=failure.message;}
      finally{send.disabled=false;}
    }},fields,error,send);
    const dialog=openDialog({title,description,body:form,canClose:()=>!send.disabled});
  }

  function chart(title,days,key,format=String){
    if(!days.some(d=>d[key]>0))return panel(title,note('所选日期内暂无记录'));
    const max=Math.max(1,...days.map(d=>d[key]));
    return panel(title,h('div',{class:'biz-chart'},days.map(d=>{
      const label=d.date+' · '+format(d[key]);
      return h('span',{class:'biz-bar',title:label,tabindex:0,'aria-label':label},
        h('i',{style:'height:'+100*d[key]/max+'%'}));
    })),h('div',{class:'biz-axis'},days[0].date,h('strong',{},format(days.reduce((s,d)=>s+d[key],0))),days.at(-1).date));
  }
  function distribution(title,values,empty){
    const items=Object.entries(values).sort((a,b)=>b[1]-a[1]);
    const max=Math.max(1,...items.map(x=>x[1]));
    return panel(title,items.length?items.map(([k,v])=>h('div',{class:'biz-line'},h('span',{},k),
      h('progress',{value:String(v),max:String(max),'aria-label':k}),h('strong',{},String(v)))):note(empty));
  }
  function customer(info){
    if(!info)return note('台账暂时不可用，请稍后再查。');
    return h('dl',{class:'kv'},
      h('dt',{},'试用开始'),h('dd',{},info.trial?fmtTime(info.trial):'无关联记录'),
      h('dt',{},'客户确认版本'),h('dd',{},info.version||'未登记'),
      h('dt',{},'已确认订单'),h('dd',{},info.totals.orders+' 笔 · 含续费 '+info.totals.renewals+' 笔'),
      h('dt',{},'累计净收款'),h('dd',{},money(info.totals.gross-info.totals.refunds)),
      h('dt',{},'本期到期跟进'),h('dd',{},info.follow.at?fmtTime(info.follow.at)+' · '+info.follow.actor:'无记录'));
  }
  function signals(data){
    const low=Object.entries(data.inventory).filter(([,v])=>v<=data.threshold);
    return buttons(status('授权账本读取正常'),status(data.audit_ok?'日志可读':'日志异常',!data.audit_ok),
      ...(data.login_failures?[status('近 24 小时登录失败 '+data.login_failures+' 次',data.login_failures>=5)]:[]),
      status(data.sandbox?'模拟支付环境 · 不计入实收':data.catalog_enabled?'微信、支付宝及外部订单':'外部订单手工核账'),
      ...low.map(([k,v])=>status(k+' 天卡库存 '+v+' 枚',true)),
      status('7 天内待跟进 '+(data.expiring-data.followed)+' 人',data.expiring>data.followed));
  }
  async function dashboard(view,params,alive,dateFilter){
    const data=await api('business'+query({from:params.get('from'),to:params.get('to')}));
    const sum=key=>data.days.reduce((n,d)=>n+d[key],0);
    if(!alive())return;
    const days=data.days, channels=Object.entries(data.channels), batches=Object.entries(data.batches);
    const groupTable=items=>table(['来源','订单','续费','实收','已退','净收款'],items.map(([k,v])=>row(k,v.orders,v.renewals,money(v.gross),money(v.refunds),money(v.gross-v.refunds))));
    const {today,yesterday,month}=data;
    const compare=(value,prior)=> prior
      ? '较昨日 '+(value>prior?'+':'')+((value-prior)*100/prior).toFixed(1)+'%'
      : '昨日暂无基数';
    view.append(pageHead('数据分析','北京时间 · 统计已登记的外部订单和已核实的微信、支付宝交易，同号去重。发码、试用和模拟支付不计入收入。',
      action('刷新',()=>route()),canEdit()&&action('销售订单',()=>navigate('sales'),true)),
      stats(stat('今日实收',money(today.gross),compare(today.gross,yesterday.gross),'var(--brand)'),
        stat('本月净收入',money(month.gross-month.refunds),'本月退款 '+money(month.refunds),'var(--ok)'),
        stat('今日新增用户',today.registered,compare(today.registered,yesterday.registered),'var(--info)'),
        stat('今日兑换',today.redeemed,'今日启动试用 '+today.trials+' 次')),
      h('h2',{class:'section-title'},'按日期分析'),
      dateFilter(params),
      stats(stat("期间实收",money(sum('gross')),sum('orders')+" 笔订单"),
        stat("期间退款",money(sum('refunds')),"按退款时间"),
        stat("期间净收入",money(sum('gross')-sum('refunds')),"未扣渠道费用"),
        stat("注册 / 试用",sum('registered')+" / "+sum('trials'),"兑换 "+sum('redeemed')+" 枚")),
      h('div',{class:'grid-2'},chart('新增账户',days,'registered'),chart('启动试用',days,'trials'),
        chart('实收金额',days,'gross',money),chart('续费订单',days,'renewals')),
      h('h2',{class:'section-title'},'实时状态与累计指标'),
      signals(data),
      stats(stat('有效付费账户',data.active_paid,'累计付费账户 '+data.buyers+' 个'),
        stat('试用转付费',percent(data.converted,data.trials),data.converted+' / '+data.trials+' 次试用 · 已关联 '+data.linked),
        stat('续费账户占比',percent(data.renewed,data.buyers),data.renewed+' / '+data.buyers+' 个有净付款的账户'),
        stat('近 1 / 7 / 30 天活跃',data.activity.join(' / '),'按最近登录或设备联系去重')),
      h('div',{class:'grid-2'},distribution('渠道订单分布',Object.fromEntries(channels.map(([k,v])=>[k,v.orders])),'暂无渠道'),
        distribution('绑定设备平台',data.platforms,'暂无绑定设备'),
        distribution('客户确认版本 · 每账户最近一次',data.versions,'暂无记录。可从销售订单按已核对的账户登记。'),
        panel('卡库存 · 预警线 '+data.threshold+' 枚',Object.entries(data.inventory).map(([k,n])=>h('p',{},k+' 天卡　',status(n+' 枚未售未兑换',n<=data.threshold))))),
      panel('渠道累计销售',groupTable(channels)),
      panel('批次累计销售',batches.length?groupTable(batches):note('订单关联激活码标识后，按发码批次统计。')),
      note('登录失败取最近 1 MiB 内最多 5000 条日志。试用转化按试用后有净付款的关联账户计算，未关联订单可能低估结果。续费占比按有续费记录的买家计算。活跃数据为授权服务可观测的账户联系，无法覆盖离线使用。版本来自客服登记。退款按登记日冲减，不含渠道手续费。'));
  }

  function recordSale(channels,preset={}){
    const id=input('id','外部订单号',{required:true,maxlength:64});
    const channel=select('渠道',Object.entries(channels).filter(([,on])=>on).map(([k])=>[k,k]));
    const days=select('时长',[['7','7 天'],['30','30 天']],String(preset.duration_days||7));
    const amount=input('fee','实付金额（元）',{required:true,type:'number',min:'0.01',max:'999999.99',step:'0.01',value:days.value==='7'?39:99});
    days.onchange=()=>{amount.value=days.value==='7'?39:99};
    const account=input('account','用户 ID（可从用户详情复制）',{value:preset.account||'',maxlength:32});
    const code=input('code','激活码标识（不是激活码原文）',{value:preset.id||'',maxlength:64});
    const kind=select('业务',[['new','新购'],['renew','续费']]);
    const paid=input('paid','付款时间',{type:'datetime-local',required:true,value:new Date(Date.now()-new Date().getTimezoneOffset()*60000).toISOString().slice(0,16)});
    edit('登记已收款订单','请先核对渠道流水。此处只做账，不会收款、发码或延长授权。',
      [field('订单号',id),field('销售渠道',channel),field('业务',kind),field('服务时长',days),field('实付金额（元）',amount),field('付款时间（本地时间）',paid),field('账户与激活码标识至少填一个',account),field('激活码标识',code)],'确认登记',()=>api('sales',{id:id.value.trim(),account:account.value.trim(),code:code.value.trim(),channel:channel.value,kind:kind.value,days:+days.value,fee:Math.round(+amount.value*100),paid:Math.floor(new Date(paid.value).getTime()/1000)}));
  }
  function refund(o){
    const fee=input('refund','已退款金额',{type:'number',required:true,min:'0.01',max:o.fee/100,step:'0.01'});
    edit('登记已退款金额',o.id+' · 原实收 '+money(o.fee)+'。每笔仅可登记一次。请确认已从原渠道退款。此操作不会转账或扣减授权。',[field('实际退款（元）',fee)],'确认已退款',()=>api('sales',{id:o.id,kind:'refund',refund:Math.round(+fee.value*100)}));
  }
  function version(account){
    const value=input('version','例如 1.3.1',{required:true});
    edit('登记客户版本','请按客户实际提供的版本填写，不会推送更新。',[field('桌面版本',value)],'保存',()=>api('versions',{account,version:value.value.trim()}));
  }
  function channelEditor(data){
    const channel=input('channel','输入渠道名称',{required:true,maxlength:20});
    const enabled=select('状态',[['1','启用'],['0','停用']]);
    edit('销售渠道','停用仅影响新订单，历史销售记录保持不变。',
      [buttons(...Object.entries(data.channels).map(([k,on])=>action(k+(on?'':' · 已停用'),()=>{channel.value=k; enabled.value=on?'1':'0'}))),field('新增或选择已有渠道',channel),field('状态',enabled)],'保存渠道',()=>api('channels',{channel:channel.value.trim(),enabled:enabled.value==='1'}));
  }
  function limitEditor(data){
    const value=input('threshold','库存预警线',{required:true,type:'number',min:0,max:100000,value:String(data.threshold)});
    edit('库存预警','7 天卡或 30 天卡余量小于等于阈值时，在工作台和数据分析中提示。',[field('剩余枚数',value)],'保存',()=>api('channels',{threshold:+value.value}));
  }

  function filterForm(id,values,controls){
    return h('form',{class:'toolbar biz-actions',onsubmit:e=>{
      e.preventDefault();
      navigate(id,{...values,...Object.fromEntries(Object.entries(controls).map(([k,v])=>[k,v.value.trim()]))});
    }},Object.values(controls),h('button',{class:'btn',type:'submit'},'查询'),action('重置',()=>navigate(id,values)));
  }
  async function orders(view,params,alive){
    const filters=Object.fromEntries(params),data=await api('sales'+query(filters));
    if(!alive())return;
    const list=data.items.map(o=>row(h('div',{},o.id,note(fmtTime(o.paid)+' · '+o.operator)),o.channel,
      h('div',{},o.username||'待关联',o.mismatch&&status('兑换账户不一致',true),o.batch&&note('批次 '+o.batch)),
      (o.kind==='renew'?'续费':'新购')+' · '+o.days+' 天',money(o.fee),o.refund?'已退 '+money(o.refund):'已收款',
      buttons(o.account&&action('用户',()=>userDialog(o.account,route)),o.account&&canEdit()&&action('版本',()=>version(o.account)),
        !o.refund&&role()==='owner'&&action('登记退款',()=>refund(o)))));
    view.append(pageHead('外部订单','仅登记已核对的外部渠道收款和退款。登记不会自动扣款或延长授权。',
      canEdit()&&action('登记订单',()=>recordSale(data.channels),true)),
      filterForm('sales',{tab:'external'},{
        q:input('q','订单、账户、卡标识或批次',{value:filters.q}),
        channel:select('渠道',[['','全部渠道'],...Object.keys(data.channels).map(k=>[k,k])],filters.channel),
        kind:select('类型',[['','全部类型'],['new','新购'],['renew','续费']],filters.kind),
        status:select('状态',[['','全部状态'],['paid','已收款'],['refunded','含退款']],filters.status)
      }),panel('收款记录',list.length?table(['订单号 / 登记人','渠道','账户 / 批次','业务','实收','状态','操作'],list):note('没有符合条件的销售记录。'),
        pager(data,page=>navigate('sales',{...filters,page}))));
  }
  async function reminders(view,params,alive){
    const filters=Object.fromEntries(params),data=await api('reminders'+query(filters));
    if(!alive())return;
    const list=data.items.map(u=>row(u.username,fmtTime(u.expires),u.follow.at?u.follow.actor+' · '+fmtTime(u.follow.at):'待跟进',
      buttons(action('用户记录',()=>userDialog(u.id,route)),!u.follow.at&&action('标记已跟进',async()=>{
        try{await api('reminders',{account:u.id,expires:u.expires});route()}catch(e){toast(e.message,'error')}
      }))));
    view.append(pageHead('到期跟进','列出 7 天内即将到期的账户。只记录人工跟进，不自动联系客户。',
      action(filters.pending?'显示全部':'只看待跟进',()=>navigate('reminders',filters.pending?{}:{pending:1}))),
      panel('即将到期',list.length?table(['账户','到期时间','跟进人 / 时间','操作'],list):note('没有待处理的账户。'),pager(data,page=>navigate('reminders',{...filters,page}))));
  }
  async function search(view,params,alive){
    const filters=Object.fromEntries(params);
    const control=input('q','搜索订单、账户、设备、卡尾号或批次',{value:filters.q,minlength:2,required:true,maxlength:128});
    view.append(pageHead('全局查询','支持输入编号片段。请勿输入密码、激活码原文或其他凭证。'),filterForm('search',{},{q:control}));
    if(!filters.q){control.focus();return}
    const data=await api('search'+query(filters));
    if(!alive())return;
    const names={client:'客户端订单',sales:'销售订单',users:'用户',devices:'设备',codes:'激活码',batches:'批次'};
    const rows=data.items.map(x=>row(names[x.type],x.label,x.id,buttons(
      action('查看',()=>x.type==='users'?userDialog(x.id,route):x.type==='client'?navigate('sales',{tab:'client',q:x.id}):navigate(x.type,{q:x.id})),
      x.account&&x.type!=='users'&&action('关联账户',()=>userDialog(x.account,route)))));
    view.append(panel('匹配记录',rows.length?table(['类型','内容','编号','操作'],rows):note('没有匹配结果。'),pager(data,page=>navigate('search',{...filters,page}))));
  }
  async function fromCode(code){
    try{const {channels}=await api('sales?size=1');recordSale(channels,code)}catch(e){toast(e.message,'error')}
  }
  return {limitEditor,channelEditor,recordSale,dashboard,customer,orders,reminders,search,fromCode,version,signals,filterForm,input,canEdit};
}
