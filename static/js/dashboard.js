(function(root,factory){
 const api=factory();
 if(typeof module==='object'&&module.exports)module.exports=api;
 else root.ECSDashboard=api;
})(globalThis, function(){
 'use strict';
 const regions=(id)=>id.startsWith('cn-')&&id!=='cn-hongkong'?20:200;
 const issue=(i)=>i.trafficStop==='failed'?'停机未确认':i.trafficStop==='overdue'?'停机超时':i.trafficStop?'停机待确认':i.sample?.reclaim?'即将回收':i.sample?.burst?'出站突增':i.stale?'采样过期':i.softBreakerState==='sg_pending'?'安全组待复核':i.softBreakerState==='sg_blocked'?'出站拦截':i.softBreakerState?'EIP 已解绑':i.cloudPresence==='missing'?'云端缺失':i.protectionSuspended?'保护已暂停':i.healthStatus==='error'?'状态查询失败':i.trafficStatus==='error'?'流量数据延迟':i.scheduleBlockedByTraffic?'自动开机已暂停':i.rate95?'已达阈值':i.probe?.enabled!==false&&i.probe&&!i.probe.online?'探针离线':'';
 function summary(pools){
   const valid=pools.length>0&&pools.every(b=>b.available!==false&&b.max>0);
   const sum=k=>valid&&pools.every(b=>Number.isFinite(b[k]))?pools.reduce((n,b)=>n+b[k],0):null;
   const used=sum('used'),max=sum('max'),remaining=sum('remaining'),headroom=sum('headroom');
   const closest=headroom==null?null:Math.min(...pools.map(p=>p.headroom));
   return {valid,used,max,remaining,headroom,closest,today:sum('today'),yesterday:sum('yesterday'),daily:sum('dailyBudget'),pct:max?used/max*100:0};
 }
 function protectionLabel(pools,threshold,action,dryRun=false){
   const lines=pools.map(p=>Number(p.max)>0?Number((Number(p.max)*threshold/100).toFixed(4)):null);
   const one=lines.length && lines[0]!=null && lines.every(n=>n===lines[0]);
   const scope=lines.length>1?'每池 ':'';
   const verb=({stop_and_notify:'停机',notify_only:'告警',unbind_eip_and_notify:'解绑保护',block_sg_and_notify:'安全组保护'})[action]||'保护';
   return scope+(one?lines[0]+' GB · ':'')+threshold+'% '+(dryRun?'模拟':verb);
 }
 function forecast(pool,date){
   if(!pool?.available||!(pool.max>0))return '';
   const t=new Date(date.getTime()+8*3600*1000);
   const elapsed=t.getUTCDate()-1+t.getUTCHours()/24+t.getUTCMinutes()/1440;
   const days=new Date(Date.UTC(t.getUTCFullYear(),t.getUTCMonth()+1,0)).getUTCDate();
   if(elapsed<2)return '';
   const projected=pool.used*days/elapsed;
   const over=projected-pool.max;
   if(over<0)return '';
   return over<0.05?'按本月日均用量，预计月底接近额度上限':'按本月日均用量，预计月底超出 '+over.toFixed(1)+' GB';
 }
 const nav=[
   ['dashboard','总览'],['instances','实例'],['accounts','账号与费用'],
   ['rotation','自动化'],['logs','日志'],['settings','设置']
 ].map(([id,label])=>({id,label}));

 // Retain the previous browser preference IDs, with a matching Umaru portrait for each.
 const logos=[
   ['umaru','元气小埋'],['play','打游戏'],['wave','打招呼'],['nap','打盹'],
   ['wink','眨眨眼'],['chips','吃薯片'],['cola','喝可乐'],['star','抱星星'],
   ['shades','戴墨镜'],['book','读手账'],['laptop','用电脑'],['coin','星星眼'],
   ['clock','起床啦'],['shield','守护中'],['tools','修理中'],['blush','害羞']
 ].map(([id,label])=>({id,label}));

 function logo(id){
   if(id==='umaru'||!logos.some(item=>item.id===id))return 'static/img/umaru-avatar.webp';
   return 'static/img/umaru/'+id+'.webp';
 }

 // Fixed CFETS central parity, 2026-12-11. Only the overview uses this estimate.
 const referenceRate=Object.freeze({usd:6.7088,date:'2026-12-11'});
 const yuan=new Intl.NumberFormat('zh-CN',{minimumFractionDigits:2,maximumFractionDigits:2});
 function fmtUSD(value){
   const n=Number(value);
   if(!Number.isFinite(n))return '$0.00';
   const sign=n<0?'-':'';
   const abs=Math.abs(n);
   if(abs>0&&abs<0.01){
     const s=abs.toFixed(4).replace(/(\.\d*?[1-9])0+$|\.0+$/,'$1');
     return Number(s)===0?(sign+'<$0.01'):(sign+'$'+s);
   }
   return sign+'$'+abs.toFixed(2);
 }
 function fmtCNY(value){
   const n=Number(value);
   if(!Number.isFinite(n))return '¥0.00';
   if(n!==0&&Math.abs(n)<0.005)return n<0?'-<¥0.01':'<¥0.01';
   const sign=n<0?'-':'';
   return sign+'¥'+yuan.format(Math.abs(n));
 }
 function costLabel(value){
   if(value==null||typeof value==='boolean'||(typeof value==='string'&&!value.trim()))return '—';
   const n=Number(value);
   if(!Number.isFinite(n))return '—';
   if(n!==0&&Math.abs(n)<0.005)return n<0?'-<¥0.01':'<¥0.01';
   const sign=n<0?'-':'';
   return sign+'¥'+yuan.format(Math.abs(n));
 }
 function monthlySpend(accounts,instances,members=null,liveRate=null){
   // Bill overview is account-wide. Never include it twice when regions repeat.
   const accList=Array.isArray(accounts)?accounts:[];
   const instList=Array.isArray(instances)?instances:[];
   const selected=members?new Set(members):null;
   const matches=entry=>!selected||selected.has(entry.groupKey);
   const rawRate=(liveRate&&Number.isFinite(Number(liveRate.usd))&&Number(liveRate.usd)>0?liveRate:null)
     ||accList.find(a=>Number.isFinite(Number(a.rate?.usd))&&Number(a.rate.usd)>0)?.rate
     ||referenceRate;
   const rateInfo={
     usd:Number(rawRate.usd),
     date:rawRate.date||referenceRate.date,
     source:rawRate.source||''
   };
   const identity=a=>a.ownerKey||((a.siteType||'china')+'|'+(a.AccessKeyId||a.groupKey||''));
   const keys=new Set(accList.filter(matches).map(identity));
   const included=new Set(accList.filter(a=>keys.has(identity(a))).map(a=>a.groupKey));
   const rows=instList.filter(i=>i.cloudPresence!=='missing'&&(!selected||included.has(i.groupKey)));
   const count=new Set(rows.map((i,index)=>i.instanceId?[i.regionId,i.instanceId].join('|'):'row'+index)).size;
   const grouped=new Map();
   for(const a of accList.filter(a=>keys.has(identity(a)))){
     const site=a.siteType||'china';
     const key=identity(a);
     const prev=grouped.get(key);
     if(prev&&prev.status==='ok')continue;
     const raw=a.billing?.monthly_cost;
     const code=String(a.billing?.cost_currency||a.billing?.currency||
       (site==='international'?'USD':'CNY')).trim().toUpperCase();
     const valid=(typeof raw==='number'||(typeof raw==='string'&&raw.trim()!==''))&&Number.isFinite(Number(raw));
     const rate=code==='USD'?rateInfo.usd:code==='CNY'?1:null;
     if(valid&&rate!=null){
       grouped.set(key,{status:'ok',value:Number(raw)*rate,raw:Number(raw),code});
     }else if(valid&&rate==null){
       if(!prev||prev.status==='missing')grouped.set(key,{status:'unsupported',code});
     }else if(!prev){
       grouped.set(key,{status:'missing'});
     }
   }
   const bills=[...grouped.values()];
   const missingData=bills.filter(b=>b.status==='missing').length;
   const unsupportedList=bills.filter(b=>b.status==='unsupported');
   const unsupported=unsupportedList.length;
   const unsupportedCodes=[...new Set(unsupportedList.map(b=>b.code).filter(Boolean))];
   const missing=missingData+unsupported;
   const validBills=bills.filter(b=>b.status==='ok');
   const rawUSD=validBills.filter(b=>b.code==='USD').reduce((sum,b)=>sum+b.raw,0);
   const rawCNY=validBills.filter(b=>b.code==='CNY').reduce((sum,b)=>sum+b.raw,0);
   const hasUSD=validBills.some(b=>b.code==='USD');
   const hasCNY=validBills.some(b=>b.code==='CNY');
   const pureUSD=hasUSD&&!hasCNY;
   const converted=hasUSD;
   const total=missing||!bills.length?null:validBills.reduce((sum,b)=>sum+b.value,0);
   const average=total==null||!count?null:total/count;
   const avgUSD=pureUSD&&!missing&&bills.length&&count>0?rawUSD/count:null;
   const rawSummary=(missing||!bills.length)?'':
     pureUSD?('原币 '+fmtUSD(rawUSD)+' USD'):
     (hasUSD&&hasCNY)?('含 '+fmtUSD(rawUSD)+' USD + '+fmtCNY(rawCNY)+' CNY'):
     '人民币原币 (CNY)';
   const avgSubLabel=(missing||!bills.length||!(count>0))?'':
     (pureUSD&&avgUSD!=null)?('约 '+fmtUSD(avgUSD)+' USD/台 · 1$≈¥'+Number(rateInfo.usd).toFixed(2)):
     converted?('按 1 USD ≈ '+Number(rateInfo.usd).toFixed(2)+' CNY 折算'):
     '人民币/台 (CNY)';
   const rateText='1 USD ≈ '+Number(rateInfo.usd).toFixed(4)+' CNY';
   const rate={usd:rateInfo.usd,date:rateInfo.date,source:rateInfo.source||'参考汇率'};
   const note=(missingData&&unsupported)?('有 '+missingData+' 个账号的消费数据不完整，另有 '+unsupported+' 个账号为暂不支持折算的币种（'+unsupportedCodes.join('/')+'），暂不汇总。'):
     unsupported?('有 '+unsupported+' 个账号使用暂不支持折算的币种（'+unsupportedCodes.join('/')+'），暂不汇总人民币总额。'):
     missingData?('有 '+missingData+' 个账号的消费数据不完整，暂不汇总。'):
     '按关联主账号的完整月账单汇总，按这些账号下全部 '+count+' 台实例均摊（含停机）。'+
     (converted?'美元按 '+rateInfo.date+' '+(rateInfo.source||'参考汇率')+' 1 USD = '+rateInfo.usd+' CNY 折算，仅供参考。':'');
   return {count,total,average,converted,missing,missingData,unsupported,unsupportedCodes,note,rate,rawUSD,rawCNY,hasUSD,hasCNY,pureUSD,avgUSD,rawSummary,avgSubLabel,rateText};
 }
 function poolIndexByMember(pools,instances){
   const out=new Map(),counts=new Map();
   for(const p of (Array.isArray(pools)?pools:[])){
     const members=Array.isArray(p?.members)?p.members:[];
     const meta={...p,members,shared:members.length>1};
     for(const member of members)out.set(member,meta);
   }
   for(const i of instances){
     const pool=out.get(i.groupKey);
     if(!pool)continue;
     counts.set(pool,(counts.get(pool)||0)+1);
     if(counts.get(pool)>1)pool.shared=true;
   }
   return out;
 }
 function bandwidth(i){
   return Number.isFinite(i.internetMaxBandwidthOut)&&i.internetMaxBandwidthOut>=0?i.internetMaxBandwidthOut+' Mbps':'—';
 }
 // Keep ordinary display names. Suppress IDs, addresses and keys embedded in a label.
 function privateLabel(value,accounts=[]){
   const text=String(value||'');
   if(!text)return false;
   if(/(?:\b(?:i|eip|vpc|vsw|sg|eni|acs|ecs|cbwp|d|snap|ram)-[a-z0-9-]{5,}|(?:uid|账号|账户|user|account)[\s:#_-]*\d{3,}|(?:[a-f\d]{1,4}:){2,}[a-f\d:]*|::[a-f\d]+|(?:[a-z0-9_-]+\.)+(?:com|net|org|io|cn|dev|cloud|me|cc|xyz|top)\b|\bLTAI[a-z0-9]+|\d{8,}|(?:\d{1,3}\.){3}\d{1,3}|(?:[a-f\d]{0,4}:){2,}[a-f\d:]+|[^\s@]+@[^\s@]+)/i.test(text))return true;
   return accounts.some(a=>[a.AccessKeyId,a.groupKey,a.remark,a.poolAlias].some(v=>v && text.includes(v)));
 }
 // Free-form messages can include provider payloads. In screenshot mode emit
 // only a known event category, never fragments of the original text.
 function safeLog(value){
   const text=String(value||'');
   for(const [pattern,label] of [
     [/监控心跳|监控已完成/,'监控完成'],[/监控恢复|速率恢复/,'监控恢复'],[/库存不足/,'库存不足'],
     [/回收|重建/,'抢占与重建'],[/费用|账单|余额|预算/,'费用提醒'],[/流量|出站|探针/,'流量监控'],
     [/域名|DDNS|解析/i,'域名解析'],[/轮班|换班|编排/,'实例编排'],[/保护|熔断/,'保护策略'],
     [/通知|推送/,'消息通知'],[/同步|对账/,'数据同步'],[/开机|停机|重启|状态/,'实例状态']
   ])if(pattern.test(text))return label;
   return '事件详情';
 }
 // Crystal texture coordinates use the visible row only, never the hidden value.
 function sandStyle(row){
   const n=Number.isSafeInteger(row)?Math.abs(row)%139:0;
   return {'--sand-x':(n*37%139)+'px','--sand-y':(n*13%34)+'px'};
 }
 // Miniature trend in the mobile screenshot header, excluding missing samples.
 function sparkline(points){
   const list=points.map(p=>p.value).filter(Number.isFinite);
   if(list.length<2)return '';
   const lo=Math.min(...list),hi=Math.max(...list);
   return list.map((v,i)=>{
     const x=2+94*i/(list.length-1);
     const y=lo===hi?13:23-(v-lo)/(hi-lo)*20;
     return (i===0?'M':'L')+x.toFixed(1)+' '+y.toFixed(1);
   }).join(' ');
 }
 return {summary,protectionLabel,issue,safeLog,forecast,regions,nav,logos,logo,monthlySpend,costLabel,referenceRate,privateLabel,poolIndexByMember,bandwidth,sandStyle,sparkline};

});
