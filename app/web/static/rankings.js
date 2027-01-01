import {tr,LOC,CALENDAR,WEEK} from './i18n.js'
import { plural, html, raw, get, avatar, sleeve, fmtNum, imgTag } from './lib.js'
import {seg} from './seg.js'
import {calHook,step,weekOf,weekNo,weekDates} from './history.js'
import {$,addViewObs,reveal,filterMenu,bindFilterMenu,rankChange,state,ls,PERIODS,periodQuery,empty,by,ic,ymd} from './ui.js'
import {loveMark} from './loved.js';

const categories=[['artist',tr('Artists')],['album',tr('Albums')],['track',tr('Tracks')]]
export const libraryTabs=kind=>seg([...categories.map(([k,t])=>[k,t,'/'+k+'s']),['charts',tr('Charts'),'/charts']],kind,{cls:'libseg',label:tr('Library')})
export function comparisonLabel(period){
 const label={day:'Compared with yesterday so far',week:CALENDAR?'Compared with last week so far':'Compared with the previous 7 days',month:CALENDAR?'Compared with last month so far':'Compared with the previous 30 days',year:'Compared with the same period last year',all:'All listens'}
 return tr(label[period])
}
/** What a period you picked yourself is compared with: the one before it, or that one so far. */
const beforeLabel=(period,running)=>running?tr(period==='week'?'Compared with last week so far':'Compared with last month so far'):tr({day:'Compared with the day before',week:'Compared with the week before',month:'Compared with the month before',year:'Compared with the year before'}[period])
const NOW={day:tr('Today'),week:CALENDAR?tr('This week'):tr('Last 7 days'),month:CALENDAR?tr('This month'):tr('Last 30 days'),year:tr('This year')}
const key='playtrail-ranking'
const podiumSize = 3; // 2-1-3 reads as a podium; a fourth and fifth step broke the reading order
const limits = [10, 25, 50, 100, 0]; // 0: everything, a part at a time
const part = 100, shown = '/charts'; // how many at a time, and where state.kept remembers how far you had loaded
const saved = ls.get(key), savedLimit = ls.get(key + '-limit');
state.tab = categories.some(([id]) => id === saved) ? saved : 'artist';
state.rise = false; // what went up instead of what was played most
state.vs = {}; // per unit the two periods next to each other, each as its first day
state.at = ''; // a day in the period you picked under Most played; empty: now
state.limit = limits.find((n) => String(n) === savedLimit) ?? 25;
export function setRanking(kind,limit=state.limit){
 state.tab=kind;state.limit=Number(limit)
 ls.set(key,kind);ls.set(key+'-limit',String(limit))
}
const noon=day=>new Date(day+'T12:00:00')
const linked=new Set() // first days of weeks from a link: whoever made it may start the week on another day
const startOf=(unit,day)=>unit==='week'&&linked.has(day)?day:unit==='year'?day.slice(0,4)+'-01-01':unit==='month'?day.slice(0,8)+'01':unit==='week'?weekOf(day):day
const before=(unit,start)=>unit==='week'?step(start,-7):startOf(unit,step(start,-1))
const weekFrom=start=>noon(start).getDay()?'mon':'sun'
const last=(unit,start)=>{const d=noon(start);return unit==='month'?ymd(new Date(d.getFullYear(),d.getMonth()+1,0)):unit==='week'?step(start,6):start}
const spanText=(unit,start,short)=>{
 const a=noon(start),day='numeric',month=short?'short':'long'
 const year=short&&unit==='day'&&a.getFullYear()===new Date().getFullYear()?undefined:'numeric' // on a phone this year goes without saying
 if(unit==='year')return a.toLocaleDateString(LOC,{year:'numeric'})
 if(unit==='month')return a.toLocaleDateString(LOC,{month,year})
 return a.toLocaleDateString(LOC,{weekday:'short',day,month,year})
}
const bothSizes=(long,short)=>html`<span class="cplong">${long}</span><span class="cpshort">${short}</span>`
const pickers=['a','b']
/** start is empty for the period that is running now. */
const picker=(k,unit,start)=>html`<div class="menu" data-cal="${k}"><button class="btn ghost" type="button" aria-haspopup="dialog" aria-expanded="false">${!start?NOW[unit]:unit==='week'?html`<span class="cpweek">${tr('Week {n}',{n:weekNo(start)})} <small>${weekDates(start)}</small></span>`:bothSizes(spanText(unit,start),spanText(unit,start,true))}${ic('down')}</button>
 <div class="pop cal" role="dialog" aria-label="${tr(k==='b'?'Choose what to compare with':'Choose a period')}" hidden></div></div>`
/** Another period to look at brings the one before it along; another one to compare with leaves the first alone. */
function choose(k,unit,day){
 const start=startOf(unit,day),vs=state.vs[unit]
 if(k==='b')vs.b=start;else{vs.a=start;vs.b=before(unit,start)}
}
/** Where now starts in the calendar; empty for the last 7 or 30 days, which are no calendar week or month. */
const nowStart=(unit,today)=>!CALENDAR&&(unit==='week'||unit==='month')?'':startOf(unit,today)
/** The first day of the period you picked, or empty when that is simply now. */
const chosen=(unit,today)=>{
 if(!state.at||!NOW[unit])return ''
 const start=startOf(unit,state.at)
 return start===nowStart(unit,today)?'':start
}
/** The comparison and the picked period live in the address, so a reload, a bookmark or a shared link shows the same one. */
export function chartsFromUrl(){
 if(location.pathname!=='/charts')return
 const q=new URLSearchParams(location.search),unit=q.get('climbers'),today=ymd(new Date())
 const real=d=>/^\d{4}-\d\d-\d\d$/.test(d)&&!isNaN(noon(d))&&ymd(noon(d))===d&&d<=today
 state.rise=['day','week','month'].includes(unit)&&real(q.get('from'))&&real(q.get('than'))
 state.at=''
 if(unit==='week'||q.get('period')==='week')for(const d of [q.get('from'),q.get('than')])if(real(d)&&noon(d).getDay()<2)linked.add(d)
 if(!state.rise){
  if(NOW[q.get('period')]&&real(q.get('from'))){state.period=q.get('period');state.at=q.get('from');if(categories.some(([k])=>k===q.get('kind')))state.tab=q.get('kind')}
  return
 }
 state.period=unit;state.vs[unit]={a:startOf(unit,q.get('from')),b:startOf(unit,q.get('than'))}
 if(categories.some(([k])=>k===q.get('kind')))state.tab=q.get('kind')
}
chartsFromUrl()
export async function chartsPage(changeLimit,change,redraw){
 const {tab,limit,rise}=state, artist=tab==='artist'
 const units=rise?PERIODS.filter(([k])=>['day','week','month'].includes(k)):PERIODS
 const period=units.some(([k])=>k===state.period)?state.period:'month',today=ymd(new Date())
 if(rise&&!state.vs[period]){const a=startOf(period,today);state.vs[period]={a,b:before(period,a)}}
 const at=rise?'':chosen(period,today),vs=rise?{...state.vs[period]}:null,running=rise&&[vs.a,vs.b].some(x=>last(period,x)>=today)
 const ask=rise?`climbers?kind=${tab}&unit=${period}&from=${vs.a}&than=${vs.b}`:at?`top?kind=${tab}&period=${period}&from=${at}&calendar=${period==='week'?weekFrom(at):WEEK}`:`top?compare=1&kind=${tab}&${periodQuery(period)}`
 const from=(offset,fresh)=>get(`${ask}&limit=${part}&offset=${offset}`,fresh),want=limit?0:state.kept[shown]||part // back from an artist or album: as far as you had loaded
 const all=async fresh=>(await Promise.all(Array.from({length:want/part},(_,i)=>from(i*part,fresh)))).flat(),twice=list=>new Set(list.map(x=>x.id)).size<list.length
 let items=limit?await get(`${ask}&limit=${limit}`):await all()
 if(!limit&&twice(items))items=await all(true) // the parts are from before and after a listen: one stands there twice and another is missing
 const rest=!limit&&items.length>=want // there may be more than is on the page
 const was=x=>html`<span class="cpwas">${fmtNum(x.count-x.up)}× → ${fmtNum(x.count)}×</span>`
 function row(x,i,hero){
  const href=artist?'/artist/'+x.id:'/album/'+x.albumId
  const art=artist?avatar(x.id,x.title,x.image,hero?500:128):sleeve(x.albumId,x.title,x.image,hero?500:128)
  const info=html`<div class="cpname"><strong>${tab==='track'?loveMark(x.loved,x.id):''}${x.title}</strong>${x.sub?html`<small>${by(x)}</small>`:''}</div>`
  return hero?html`<a href="${href}" class="cphero p${i+1}"><div class="cpimage">${art}<b>${i+1}</b></div>${info}<div class="cpstat">${rise?html`<span class="rankchange up">+${fmtNum(x.up)}×</span> ${was(x)}`:html`${fmtNum(x.count)}× ${rankChange(x)}`}</div><i class="cpstep" aria-hidden="true"></i></a>`:
  html`<a href="${href}" class="cpline"><span class="cpno">${i+1}</span>${art}${info}${rise?html`${was(x)}<b class="rankchange up">+${fmtNum(x.up)}×</b>`:html`${rankChange(x)}<b>${fmtNum(x.count)}×</b>`}</a>`
 }
 return {title:tr('Charts'),tint:items[0]?.image,back:['/'+tab+'s',categories.find(([k])=>k===tab)[1]],body:html`
 <div class="cptitle"><h1 class="ttl">${tr("Charts")}</h1><div class="cpright">${seg(categories,tab,{attr:'data-tab',label:tr('Category')})}${filterMenu(limits.map(n => [String(n), n ? 'Top ' + n : tr('Everything')]), String(limit))}</div></div>
 <div class="cpcontrols cptime${rise?' cpvs':''}">${seg(units,period,{attr:'data-per',label:tr('Period')})}${rise?html`${picker('a',period,vs.a)}<span>${tr('vs')}</span>${picker('b',period,vs.b)}<button class="btn ghost sq" type="button" data-rise="off" title="${tr('Stop comparing')}" aria-label="${tr('Stop comparing')}">${ic('close')}</button>`:NOW[period]?html`${picker('at',period,at)}${at?html`<button class="btn ghost sq" type="button" data-now title="${NOW[period]}" aria-label="${NOW[period]}">${ic('close')}</button>`:''}`:''}${rise?'':html`<button class="btn ghost" type="button" data-rise="on">${tr('Compare')}</button>`}</div>
 ${items.length?html`<p class="cphint">${[rise?running&&tr('Both counted up to the same moment'):at?beforeLabel(period,last(period,at)>=today):comparisonLabel(period),!rest&&plural(items.length,tab,tab+'s')].filter(Boolean).join(' · ')}</p>`:''}
 <div class="cpwrap">
 ${!items.length?(rise?empty('chart','Nothing went up','Nothing was played more than in the other period.'):at&&last(period,at)<today?empty('ear','Nothing played in this period','Choose another period.'):empty('ear','Nothing in this period yet','As soon as you listen to something, it shows up here.')):html`
 <div class="cppodium${items[0]?.image?' lit':''}">${items[0]?.image?html`<div class="cpglow" aria-hidden="true">${[items[1],items[0],items[2]].map(x=>raw(x?.image?imgTag(x.image,128):'<i></i>'))}</div>`:''}${items.slice(0, podiumSize).map((x,i)=>row(x,i,true))}</div>
 <div class="cpresults">
 ${items.slice(podiumSize).map((x,i)=>row(x,i+podiumSize,false))}
 ${items.length<limit&&!rise?html`<p class="cpnote">${tr('This is everything you played in this period.')}</p>`:''}
 </div>
 ${rest?html`<button class="btn ghost more" type="button" id="more">${tr('Load more')}</button>`:''}`}</div>`,after(){
  if(location.pathname==='/charts')history.replaceState(history.state,'','/charts'+(rise?`?climbers=${period}&from=${vs.a}&than=${vs.b}&kind=${tab}`:at?`?period=${period}&from=${at}&kind=${tab}`:''))
  bindFilterMenu(value => { if (Number(value) !== limit) changeLimit(value); }); // before the calendars: it clears the clicks outside a menu of the page before, and would take theirs along
  const go=day=>change('at',()=>{state.at=day},(day||today)>(at||today)?1:-1)
  if(!rise&&NOW[period]){
   calHook(document.querySelector('[data-cal=at]'),at||nowStart(period,today),day=>{if(startOf(period,day)!==(at||nowStart(period,today)))go(day)},period)
   document.querySelector('[data-now]')?.addEventListener('click',()=>go(''))
  }
  if(rise)for(const k of pickers)calHook(document.querySelector(`[data-cal=${k}]`),vs[k],day=>{if(startOf(period,day)!==vs[k])change(k,()=>choose(k,period,day),startOf(period,day)>vs[k]?1:-1)},period)
  const more=$('#more'),list=document.querySelector('.cpresults')
  if(!more)return
  let offset=want,busy=false
  const load=async()=>{
   if(busy||more.hidden)return
   busy=true
   try{
    const next=await from(offset,true)
    if(!more.isConnected)return
    if(twice([...items,...next])){state.kept[shown]=offset+part;await redraw();return} // moved over the edge of a part meanwhile
    items.push(...next)
    list.insertAdjacentHTML('beforeend',next.map((x,i)=>row(x,offset+i,false).__raw).join(''))
    offset+=part;state.kept[shown]=offset;more.hidden=next.length<part
    reveal(list)
   }catch{/* the next scroll or click tries again */}finally{busy=false}
  }
  more.addEventListener('click',load)
  if('IntersectionObserver' in window){const obs=new IntersectionObserver(([e])=>{if(e.isIntersecting)load()},{rootMargin:'600px'});obs.observe(more);addViewObs(obs)}
 }}
}
