import { html, api, fmtNum, plural, fmtDate, sleeve, avatar, hours, hourLabel } from './lib.js';
import { seg } from './seg.js';
import { appTag, mergeApps } from './apps.js';
import { tr, LOC } from './i18n.js';
import { editionOf } from './wrapedition.js';
import { $, MONTHS, ic, empty, bars, by, topList, tile } from './ui.js';

/** Home links to the Year overview (href); there the bigger card (big) opens the story. */
export function wrapCta(y, artists, { href, big } = {}) {
  const ed = editionOf(y), a = artists[0];
  // before 2026 the card looks like the story of v0.4.5: the #1 artist blurred behind it
  const inner = html`${ed === 'classic' && a?.image ? html`<span class="w-bg" aria-hidden="true">${avatar(a.id, a.title, a.image, 128)}</span>` : ''}<span class="w-rings">${artists.slice(0, 5).map((a, i) => html`<span class="w-ring" style="--i:${i}">${avatar(a.id, a.title, a.image, 128)}</span>`)}</span><span class="w-txt"><b>${tr('Playtrail Rewind {y}', { y })}</b></span><span class="w-go">${ic('next')}</span>`;
  return href ? html`<a class="wcta" href="${href}" data-edition="${ed}">${inner}</a>` : html`<button class="wcta${big ? ' lg' : ''}" type="button" data-wrap="${y}" data-edition="${ed}">${inner}</button>`;
}

/** The year in numbers: records and comparisons from the same data Playtrail Rewind uses. */
function yearCards(d, w, prev) {
  const card = (icon, big, label, sub = '') => html`<div class="ycard"><span class="yic" aria-hidden="true">${ic(icon)}</span><b class="num">${big}</b><span class="yl">${label}</span>${sub ? html`<small>${sub}</small>` : ''}</div>`;
  const day = (s) => new Date(s + 'T12:00').toLocaleDateString(LOC, { day: 'numeric', month: 'long' });
  const cards = [];
  if (prev) { const pct = Math.round((d.total - prev) * 100 / prev); cards.push(card('chart', `${pct > 0 ? '+' : ''}${pct}%`, tr('compared to {y}', { y: d.year - 1 }), plural(prev, 'listen', 'listens'))); }
  if (w.longestStreak > 1) cards.push(card('flame', fmtNum(w.longestStreak), tr('days in a row'), tr('your longest streak')));
  if (w.busiestCount) cards.push(card('trophy', fmtNum(w.busiestCount), tr('on your busiest day'), day(w.busiestDay)));
  cards.push(card('clock', fmtNum(Math.round(d.total / Math.max(1, d.activeDays))), tr('per active day'), tr('on average')));
  if (w.repeat && w.repeatCount > 1) cards.push(card('music', `${w.repeatCount}×`, w.repeat.title, tr('on repeat on {d}', { d: day(w.repeatDay) })));
  if (w.ageYear && w.ageShare >= 50) cards.push(card('disc', String(w.ageYear), tr('average release year'), tr('of what you played')));
  return html`<div class="ycards">${cards}</div>`;
}

/** When in the day you listen, in words. */
function dayPart(hrs) {
  const parts = [['night', 0], ['morning', 6], ['afternoon', 12], ['evening', 18]].map(([k, h]) => [k, hrs.slice(h, h + 6).reduce((a, b) => a + b, 0)]);
  const say = { night: tr('Mostly in the night'), morning: tr('Mostly in the morning'), afternoon: tr('Mostly in the afternoon'), evening: tr('Mostly in the evening') };
  return say[parts.sort((a, b) => b[1] - a[1])[0][0]];
}

/** Which apps played the year, with their share. */
function yearApps(apps) {
  const sum = apps.reduce((a, x) => a + x.count, 0) || 1;
  return html`<div class="list">${apps.slice(0, 5).map((a) => { const pct = Math.round(a.count * 100 / sum); return html`<div class="row yapp"><div class="meta">${appTag(a.name, 'both', false)}<div class="yapp-bar"><i style="width:${pct}%"></i></div></div><div class="r num">${pct}%</div></div>`; })}</div>`;
}

function yearNav(d, onYear) {
  const ys = $('#view').querySelector('.yseg'), on = ys?.querySelector('.on'); if (on) ys.scrollLeft = on.offsetLeft - (ys.clientWidth - on.offsetWidth) / 2; // the chosen year in view
  $('#view').querySelector('[data-year]')?.parentElement.addEventListener('click', (e) => {
    const b = e.target.closest('[data-year]'); if (!b || Number(b.dataset.year) === d.year) return;
    e.stopPropagation();
    onYear(Number(b.dataset.year), d.year);
  });
}

export async function yearPage(y, onYear) {
  const d = await api('year' + (y ? '?y=' + y : ''));
  const [w, p] = d.total ? await Promise.all([api('wrapped?y=' + d.year).catch(() => null), d.years.includes(d.year - 1) ? api('year?y=' + (d.year - 1)).catch(() => null) : null]) : [];
  if (!d.total) return { title: tr('Year overview'), body: html`<h1 class="ttl">${tr('Year overview')}</h1>${d.years?.length ? seg(d.years.map((x) => [String(x), String(x)]), String(d.year), { attr: 'data-year', label: tr('Year'), cls: 'yseg' }) : ''}${empty('ear', tr('Nothing played in {y} yet', { y: d.year }), 'Choose another year, or come back later.')}`, after: () => yearNav(d, onYear) };
  const best = d.months.indexOf(Math.max(...d.months));
  const play = (p) => p ? html`<a class="row" href="/album/${p.albumId}">${sleeve(p.albumId, p.title, p.image, 128)}<div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r">${fmtDate(p.ts)}</div></a>` : '';
  return { title: `${tr('Year overview')} ${d.year}`, tint: d.albums[0]?.image, body: html`
    <div class="date">${tr('Year overview')}</div><h1 class="lead">${d.year}: <span class="num cnt" data-count="${d.total}">${fmtNum(d.total)}</span> ${tr(d.total === 1 ? 'listen' : 'listens')}.</h1>
    ${seg(d.years.map((x) => [String(x), String(x)]), String(d.year), { attr: 'data-year', label: tr('Year'), cls: 'yseg' })}
    ${wrapCta(d.year, d.artists, { big: true })}
    <div class="stats"><span class="num"><b>${hours(d.seconds)}</b> ${tr('listened')}</span><span class="num"><b>${fmtNum(d.activeDays)}</b> ${tr(d.activeDays === 1 ? 'active day' : 'active days')}</span><span class="num">${tr('busiest month')} <b>${MONTHS[best]}</b> (${fmtNum(d.months[best])}×)</span></div>
    ${w ? yearCards(d, w, p?.total) : ''}
    <div class="own"><h2>${tr('Per month')}</h2>${bars(d.months, (i) => MONTHS[i], { wide: true, lastLabel: MONTHS[11], hi: best })}
    ${w?.hours?.some(Boolean) ? html`<h2>${tr('Time of day')}</h2><p class="sub muted small">${dayPart(w.hours)}</p>${bars(w.hours, hourLabel, { hi: w.hours.indexOf(Math.max(...w.hours)) })}` : ''}</div>
    <div class="cols"><div><h2>${tr('Top artists')}</h2>${topList(d.artists, 'artist')}</div><div><h2>${tr('Top tracks')}</h2>${topList(d.tracks, 'track')}</div></div>
    <h2>${tr('Top albums')}</h2><div class="scroll">${d.albums.map((a) => tile(a, 'album'))}</div>
    ${w?.apps?.length ? html`<h2>${tr('Where you listened')}</h2>${yearApps(mergeApps(w.apps))}` : ''}
    ${d.summer[0] ? html`<h2>${tr('Summer hit')}</h2>${topList(d.summer, 'track')}` : ''}
    ${d.discoveries.length ? html`<h2>${tr('Discovered in {y}', { y: d.year })}</h2><p class="sub muted small">${plural(d.discoveryCount, 'new artist', 'new artists')}</p>${topList(d.discoveries, 'artist')}` : ''}
    <h2>${tr('First and last listen')}</h2><div class="list">${play(d.firstPlay?.[0])}${d.lastPlay?.[0] && d.lastPlay[0].ts !== d.firstPlay?.[0]?.ts ? play(d.lastPlay[0]) : ''}</div>`,
  after: () => yearNav(d, onYear) };
}
