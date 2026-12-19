const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const test=require('node:test'),assert=require('node:assert/strict');
const {months,csv,sampleChange}=require('../static/js/insights.js');
const {monthlySpend}=require('../static/js/dashboard.js');
test('one owner and two keys do not double bill a partial selection',()=>{
 const accounts=['a','b'].map(k=>({groupKey:k,AccessKeyId:k,ownerKey:'same',billing:{monthly_cost:2,cost_currency:'USD'},rate:{usd:7}}));
 const value=monthlySpend(accounts,[{groupKey:'a'},{groupKey:'b'}],['a']);
 assert.equal(value.total,14);assert.equal(value.average,7);
});
test('history separates unobserved time and missing bills',()=>{
 const m=months({traffic:[{day:'2026-11-30',runtime:1800,stopped:3600,node:2,total:22},{day:'2026-12-01',runtime:180,node:2,total:3}],costs:[{day:'2026-12-01',amount:3,currency:'USD',parts:{ECS:3}}]},7);
 assert.equal(m[0].spent,21);assert.equal(m[1].spent,null);assert.equal(m[1].idle,1);assert.equal(m[0].traffic,3);
 assert.ok(csv([['=1+2']]).includes("'=1+2"));
 const end=Date.now()/1000,window=[{At:end-60,GB:4,Source:'CMS'},{At:end,GB:4.1,Source:'CMS'}];
 assert.equal(sampleChange({window},1),'0.100 GB');assert.equal(sampleChange({window},15),'—');
});
test('insights setup loads on F5 reload for settings/accounts/rotation and guards saveCSV in privacy mode',async()=>{
 const vueSrc=fs.readFileSync(path.join(__dirname,'../static/vue.global.prod.js'),'utf8');
 const insightsSrc=fs.readFileSync(path.join(__dirname,'../static/js/insights.js'),'utf8');
 let downloaded=0;
 const mockEl=()=>({style:{},setAttribute(){},getAttribute(){return ''},click(){downloaded++},children:[{}]});
 const ctx={
   console,window:{},self:{},setTimeout:(fn,ms)=>{const t=setTimeout(fn,ms);t.unref?.();return t;},clearTimeout,Blob,
   URL:{createObjectURL:()=>'blob:test',revokeObjectURL(){}},
   document:{createElement:mockEl,createElementNS:mockEl,createTextNode:mockEl,createComment:mockEl,querySelector:()=>null},
   navigator:{userAgent:''},SVGElement:function(){},Element:function(){}
 };
 ctx.globalThis=ctx;
 vm.runInNewContext(vueSrc,ctx);
 ctx.Vue=ctx.Vue||ctx.window.Vue;
 vm.runInNewContext(insightsSrc,ctx);
 const {ref,nextTick}=ctx.Vue;
 const calls=[];
 const toasts=[];
 const loggedIn=ref(false);
 const activeTab=ref('settings');
 const privacy=ref(true);
 const api={
   async getJSON(action,params){
     calls.push({action,params});
     return {options:{dry_run:'0'},rate:{usd:7.1},traffic:[{day:'2026-12-01',region:'cn-hongkong',node:1,archived:false,gb:1,total:1,runtime:3600,observed:3600}],costs:[]};
   },
   async postJSON(){return {success:true}}
 };
 const extra=ctx.ECSInsights.setup({
   API:api,activeTab,loggedIn,notifyToast:(m,t)=>toasts.push({m,t}),
   askConfirm:async()=>({ok:true}),fetchConfig:async()=>{},fetchStatusData:async()=>{},
   summary:ref({}),billingSummary:ref({total:0}),scopeInstances:ref([]),isDark:ref(false),
   config:ref({Accounts:[]}),pools:ref([]),privacy
 });
 assert.equal(calls.length,0,'must not fetch insights while logged out');
 // Simulate F5 reload on Settings tab: loggedIn flips false -> true while activeTab is already 'settings'
 loggedIn.value=true;
 await nextTick();
 await new Promise(r=>setTimeout(r,10));
 assert.equal(calls.length,1,'must load insights immediately when auth hydrates on settings tab');
 assert.equal(calls[0].action,'get_insights');
 // Also verify immediate load when already loggedIn on accounts tab (no TDZ error on optionsDirty)
 const calls2=[];
 ctx.ECSInsights.setup({
   API:{...api,async getJSON(action,params){calls2.push({action,params});return {options:{},rate:{},traffic:[],costs:[]}}},
   activeTab:ref('accounts'),loggedIn:ref(true),notifyToast:()=>{},
   askConfirm:async()=>({ok:true}),fetchConfig:async()=>{},fetchStatusData:async()=>{},
   summary:ref({}),billingSummary:ref({total:0}),scopeInstances:ref([]),isDark:ref(false),
   config:ref({Accounts:[]}),pools:ref([]),privacy:ref(false)
 });
 await nextTick();
 assert.equal(calls2.length,1,'immediate watch must load insights when already logged in on accounts tab');
 // saveCSV guard in privacy mode
 extra.saveCSV();
 assert.equal(downloaded,0,'saveCSV must not download when privacy mode is enabled');
 assert.equal(toasts.length,1);
 privacy.value=false;
 extra.saveCSV();
 assert.equal(downloaded,1,'saveCSV should download when privacy mode is disabled');
});
test('months handles null or missing parts without crashing',()=>{
 const m=months({
   traffic:[],
   costs:[
     {day:'2026-12-01',amount:2,currency:'CNY',parts:null},
     {day:'2026-12-02',amount:1,currency:'USD',parts:undefined},
     {day:'2026-12-03',amount:3,currency:'CNY',parts:{ECS:3}}
   ]
 },7);
 assert.equal(m.length,1);
 assert.equal(m[0].spent,12);
 assert.equal(m[0].days.size,3);
 assert.deepEqual(m[0].parts,{ECS:3});
});
