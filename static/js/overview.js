(function (root, factory) {
  const tools = factory();
  if (typeof module === 'object' && module.exports) module.exports = tools;
  else root.ECSOverview = tools;
})(globalThis, function () {
  'use strict';
  const numeric = v => typeof v === 'number' && Number.isFinite(v);
  const pct = (v, limit) => numeric(v) && limit > 0 ? Math.max(0, Math.min(100, 100 * v / limit)) : 0;
  const dataSources = [
    ['cdt','CDT 账本','cdtAt','confirmed'],
    ['cms','云监控 CMS','cmsAt','cmsCount'],
    ['probe','本地探针','probeAt','probeCount']
  ];

  // A partial aggregate must not turn unobserved pools into zero traffic.
  function sources(pools, now) {
    return dataSources.map(([id, label, clock, counter]) => {
      const rows = pools.filter(p => p.available && (p[counter] || p[id] > 0) && numeric(p[id]));
      const total = rows.reduce((n,p) => n + p[id],0);
      const latest = rows.reduce((n,p) => Math.max(n,p[clock] || 0),0);
      const quota = rows.reduce((n,p) => n + Number(p.max),0);
      const age = latest ? Math.max(0, now-latest) : null;
      return { id,label,value:rows.length ? total : null,ratio:pct(total,quota),
        coverage: rows.length + ' / ' + pools.length + ' 池',
        age: age==null ? '时间未知' : age<60 ? '刚刚' : age<3600 ? Math.floor(age/60)+' 分钟前' :
          age<86400 ? Math.floor(age/3600)+' 小时前' : Math.floor(age/86400)+' 天前' };
    });
  }

  function protection(pools,threshold,now,interval) {
    let critical=null, absent=0, outdated=0;
    for(const p of pools) {
      if(!p.available || !(p.max>0) || !numeric(p.used)){absent++;continue}
      const fresh=Math.max(p.cdtAt||0,p.cmsAt||0,p.probeAt||0);
      if(!fresh || now-fresh>Math.max(900,Number(interval||600)*2)) outdated++;
      const distance=p.max*threshold/100-p.used;
      if(!critical || distance < critical.distance) critical={pool:p,distance};
    }
    const risk=!!critical && critical.distance<=0;
    const status=!pools.length?'等待采样':absent?'采样不全':outdated?'采样待复核':risk?'达到保护线':'未达保护线';
    return {critical,risk,status,unknown:absent+outdated,absent,outdated};
  }

  function eventsForRange(events, range, now) {
    const since = now - (range==='24h'?1:range==='7d'?7:30)*86400;
    return events.filter(e=>e.at>=since && e.at<=now && ['流量停机请求','换班','限速'].includes(e.kind));
  }

  function markers(points,range,events) {
    const map = new Map();
    for(const e of events || []) {
      if(!e.time) continue;
      const key=e.time.slice(0,range==='24h'?13:10);
      const i=points.findIndex(p=>(p.full_time || p.date || '').slice(0,key.length)===key);
      if(i>=0 && !map.has(i)) map.set(i,e.kind);
    }
    return Array.from(map,([xAxis,name])=>({xAxis,name})).slice(0,5);
  }

  function setup({Vue,Charts,pools,visiblePools,poolIndex,nowTick,savedThreshold,syncInterval,overviewCharts,
    trendPoints,dashboardChartRange,activeTab,loggedIn,allowMotion}) {
    const {ref,computed,watch,nextTick,onBeforeUnmount}=Vue;
    const wall=ref(false),evidence=ref(false),wallEl=ref(null),eventPins=ref(true);
    const safety=computed(()=>protection(visiblePools.value,savedThreshold.value,nowTick.value,syncInterval.value));
    const samples=computed(()=>sources(visiblePools.value,nowTick.value));
    const events=computed(()=>eventsForRange(overviewCharts.events||[],dashboardChartRange.value,nowTick.value));
    const pins=computed(()=>eventPins.value?markers(trendPoints.value,dashboardChartRange.value,events.value):[]);
    const poolNumber=p=>pools.value.indexOf(p)+1;
    const wallPool=computed(()=>safety.value.critical?.pool || null);
    const poolRatio=computed(()=>wallPool.value ? pct(wallPool.value.used,wallPool.value.max) : 0);
    const wallRatio=computed(()=>Math.round(poolRatio.value*10)/10);
    const wallTicks=Array.from({length:41},(_,i)=>i*4.5-90);
    const poolCompare=ref(false);
    function selectPool(id){poolIndex.value=id;poolCompare.value=false}
    function renderWall(){
      if(wall.value && wallEl.value && trendPoints.value.length)
        Charts.renderTrafficTrend(wallEl.value,trendPoints.value,dashboardChartRange.value,true,'tech',pins.value);
    }
    watch(wallEl,(el,prev)=>{if(prev&&prev!==el)Charts.dispose(prev)});
    watch([wallEl,wall,trendPoints,pins,allowMotion],()=>nextTick(renderWall));
    watch([activeTab,loggedIn],()=>{wall.value=false;evidence.value=false;poolCompare.value=false});
    onBeforeUnmount(()=>{if(wallEl.value) Charts.dispose(wallEl.value)});
    return {wall,evidence,wallEl,safety,samples,events,pins,eventPins,wallPool,poolNumber,wallRatio,wallTicks,poolCompare,selectPool};
  }

  // Drag only the dedicated handle. Long content remains natively scrollable.
  const swipe = {
    mounted(el,binding) {
      const panel=el.parentElement;
      let pointer=null, start=0, last=0, time=0, offset=0, speed=0;
      function release(e,cancel=false) {
        if(e.pointerId!==pointer)return;
        pointer=null;
        if(!cancel && (offset>panel.offsetHeight*.35 || offset>48 && speed>.55 && performance.now()-time<100)){
          binding.value();
        } else {
          panel.style.removeProperty('transition');
          panel.style.removeProperty('transform');
        }
      }
      el.onpointerdown=e=>{
        if(!e.isPrimary || e.button!==0 || pointer!==null)return;
        pointer=e.pointerId;
        const transform=getComputedStyle(panel).transform;
        offset=transform==='none'?0:new DOMMatrixReadOnly(transform).m42;
        start=e.clientY-offset;last=e.clientY;speed=0;time=performance.now();
        el.setPointerCapture(pointer);
        panel.style.transition='none';
        panel.style.transform='translateY('+offset+'px)';
      };
      el.onpointermove=e=>{
        if(pointer!==e.pointerId)return;
        const now=performance.now();
        speed=(e.clientY-last)/Math.max(1,now-time);last=e.clientY;time=now;
        offset=Math.max(0,e.clientY-start);
        panel.style.transform='translateY('+offset+'px)';
      };
      el.onpointerup=e=>release(e);
      el.onlostpointercapture=el.onpointercancel=e=>release(e,true);
    }
  };
  return {sources,protection,markers,eventsForRange,setup,swipe};
});
