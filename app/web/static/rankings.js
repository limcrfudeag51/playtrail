import {tr} from './i18n.js'
import { plural, html, raw, api, avatar, sleeve, fmtNum, imgTag } from './lib.js'
import {seg} from './seg.js'
import {filterMenu,bindFilterMenu,rankChange,state,ls,PERIODS,empty,by} from './ui.js'

const categories=[['artist',tr('Artists')],['album',tr('Albums')],['track',tr('Tracks')]]
export const libraryTabs=kind=>seg([...categories.map(([k,t])=>[k,t,'/'+k+'s']),['charts',tr('Charts'),'/charts']],kind,{cls:'libseg',label:tr('Library')})
export function comparisonLabel(period){
 const label={day:'Compared with yesterday so far',week:'Compared with the previous 7 days',month:'Compared with the previous 30 days',year:'Compared with the same period last year',all:'All listens'}
 return tr(label[period])
}
const key='playtrail-ranking'
const podiumSize = 3; // 2-1-3 reads as a podium; a fourth and fifth step broke the reading order
const limits = [10, 25, 50, 100];
const saved = ls.get(key), savedLimit = Number(ls.get(key + '-limit'));
state.tab = categories.some(([id]) => id === saved) ? saved : 'artist';
state.limit = limits.includes(savedLimit) ? savedLimit : 25;
export function setRanking(kind,limit=state.limit){
 state.tab=kind;state.limit=Number(limit)
 ls.set(key,kind);ls.set(key+'-limit',String(limit))
}
export async function chartsPage(changeLimit){
 const {tab,limit,period}=state, artist=tab==='artist'
 const items=await api('top?compare=1&kind='+tab+'&period='+period+'&limit='+limit)
 function row(x,i,hero){
  const href=artist?'/artist/'+x.id:'/album/'+x.albumId
  const art=artist?avatar(x.id,x.title,x.image,hero?500:128):sleeve(x.albumId,x.title,x.image,hero?500:128)
  const info=html`<div class="cpname"><strong>${x.title}</strong>${x.sub?html`<small>${by(x)}</small>`:''}</div>`
  return hero?html`<a href="${href}" class="cphero p${i+1}"><div class="cpimage">${art}<b>${i+1}</b></div>${info}<div class="cpstat">${fmtNum(x.count)}× ${rankChange(x)}</div><i class="cpstep" aria-hidden="true"></i></a>`:
  html`<a href="${href}" class="cpline"><span class="cpno">${i+1}</span>${art}${info}${rankChange(x)}<b>${fmtNum(x.count)}×</b></a>`
 }
 return {title:tr('Charts'),tint:items[0]?.image,back:['/'+tab+'s',categories.find(([k])=>k===tab)[1]],body:html`
 <div class="cptitle"><h1 class="ttl">${tr("Charts")}</h1></div>
 <div class="cpcontrols">${seg(PERIODS,period,{attr:'data-per',label:tr('Period')})}<div class="cpright">${seg(categories,tab,{attr:'data-tab',label:tr('Category')})}${filterMenu(limits.map(n => [String(n), 'Top ' + n]), String(limit))}</div></div>
 ${items.length?html`<p class="cphint">${comparisonLabel(period)} · ${plural(items.length,tab,tab+'s')}</p>`:''}
 <div class="cpwrap">
 ${!items.length?empty('ear','Nothing in this period yet','As soon as you listen to something, it shows up here.'):html`
 <div class="cppodium${items[0]?.image?' lit':''}">${items[0]?.image?html`<div class="cpglow" aria-hidden="true">${[items[1],items[0],items[2]].map(x=>raw(x?.image?imgTag(x.image,128):'<i></i>'))}</div>`:''}${items.slice(0, podiumSize).map((x,i)=>row(x,i,true))}</div>
 <div class="cpresults">
 ${items.slice(podiumSize).map((x,i)=>row(x,i+podiumSize,false))}
 ${items.length<limit?html`<p class="cpnote">${tr('This is everything you played in this period.')}</p>`:''}
 </div>`}</div>`,after(){bindFilterMenu(value => { if (Number(value) !== limit) changeLimit(value); });}}
}
