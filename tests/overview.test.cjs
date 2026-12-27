const {test}=require('node:test')
const assert=require('node:assert/strict')
const ui=require('../static/js/overview.js')
const now=1885000000
test('the closest pool drives the display without hiding unknown coverage',()=>{
 const pools=[{available:true,max:200,used:190,cmsAt:now},{available:true,max:200,used:199,cdtAt:now-2500},{available:false,max:20,used:0}]
 const status=ui.protection(pools,95,now,600)
 assert.equal(status.critical.distance,-9)
 assert.equal(status.risk,true)
 assert.equal(status.unknown,2)
 assert.equal(status.status,'采样不全')
 assert.equal(ui.protection([],95,now,600).critical,null)
 assert.equal(ui.protection([],95,now,600).status,'等待采样')
})
test('source coverage distinguishes missing values, zero samples and partial sums',()=>{
 const result=ui.sources([{max:200,available:true,cms:0,cmsCount:1,cmsAt:now,cdt:125,confirmed:true},{max:20,available:false,probe:100}],now)
 assert.equal(result[0].coverage,'1 / 2 池')
 assert.equal(result[0].ratio,62.5)
 assert.equal(result[1].value,0)
 assert.equal(result[1].age,'刚刚')
 assert.equal(result[2].value,null)
})
test('markers are range-bound and anonymous, grouped by display bucket',()=>{
 const data=[{kind:'限速',time:'2026-12-27 01:52',at:now-80},{kind:'换班',time:'2026-12-27 01:20',at:now-1900},{kind:'sensitive',at:now-1},{kind:'换班',at:now-100000}]
 const list=ui.eventsForRange(data,'24h',now)
 assert.equal(list.length,2)
 assert.deepEqual(ui.markers([{full_time:'2026-12-27 01:00'}],'24h',list),[{xAxis:0,name:'限速'}])
 assert.deepEqual(ui.markers([{date:'2026-12-26'}],'30d',list),[])
})
