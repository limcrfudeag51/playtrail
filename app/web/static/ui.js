import { html, raw, esc, plural, hm, ago, dayLabel, dur, sleeve, avatar, imgTag } from './lib.js';
import { still } from './spring.js';
import { appTag, shownApp } from './apps.js';
import { tr, LOC, WEEK, CALENDAR } from './i18n.js';

export const $ = (s) => document.querySelector(s);
export const PERIODS = [['day', tr('Day')], ['week', tr('Week')], ['month', tr('Month')], ['year', tr('Year')], ['all', tr('All')]];
/** Per period: the start of the sentence on Home, and what it says when there is nothing. */
export const WHEN = {
  day: ['Today you listened', 'Nothing played yet today.'],
  week: CALENDAR ? ['This week you listened', 'Nothing played yet this week.'] : ['In the last 7 days you listened', 'Nothing played in the last 7 days.'],
  month: CALENDAR ? ['This month you listened', 'Nothing played yet this month.'] : ['In the last 30 days you listened', 'Nothing played in the last 30 days.'],
  year: ['This year you listened', 'Nothing played yet this year.'],
  all: ['In total you listened', 'Nothing played yet.'],
};
/** A period as the server wants it, with the way to count a week and a month from Settings. */
export const periodQuery = (p) => 'period=' + p + (CALENDAR ? '&calendar=' + WEEK : '');
export const anim = { charts: true, still: false }; // chart bars only grow on a page change, not on Day/Week/Month
export const ls = { // storage can be blocked (private window): then nothing is remembered
  get: (k) => { try { return localStorage.getItem(k); } catch { return null; } },
  set: (k, v) => { try { localStorage.setItem(k, v); } catch { /* not saved */ } },
};
export const state = { period: ls.get('playtrail-period') || 'week', libPeriod: ls.get('playtrail-library-period') || 'all', tab: 'artist', me: null, now: null, kept: {} }; // kept: per page how far "Load more" got, so going back shows the same

export const MONTHS = Array.from({ length: 12 }, (_, i) => new Date(2000, i, 1).toLocaleDateString(LOC, { month: 'short' }).replace('.', ''));
export const W0 = WEEK === 'sun' ? 7 : 6; // getDay() + W0, mod 7: how far a day is from the start of the week
export const WD = Array.from({ length: 7 }, (_, i) => new Date(2024, 0, (WEEK === 'sun' ? 0 : 1) + i).toLocaleDateString(LOC, { weekday: 'short' }).replace('.', '').slice(0, 2)); // 1 Jan 2024 was a Monday
export const ymd = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

/** Playtrail Rewind season: 15 December up to and including 15 January, by the clock of this device (nothing is looked up online).
 *  The year it is about, so in January the year before; 0 outside the season: then Home has no button and Settings no switch for it. */
export const rewindYear = (d = new Date()) => {
  const day = (d.getMonth() + 1) * 100 + d.getDate();
  return day >= 1215 ? d.getFullYear() : day <= 115 ? d.getFullYear() - 1 : 0;
};
export const reduced = still;


// simple drawings of our own, no official logos
const IC = {
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z"/>',
  shield: '<path d="M12 2.8l7.5 2.9v5.6c0 4.7-3.2 8.2-7.5 9.9-4.3-1.7-7.5-5.2-7.5-9.9V5.7z"/><path d="m8.8 11.8 2.3 2.3 4.2-4.4"/>',
  lock: '<rect x="5" y="10.5" width="14" height="10" rx="2.5"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3M12 14.5v2"/>',
  devices: '<rect x="2.5" y="4.5" width="14" height="10" rx="2"/><path d="M6 18.5h5M8.5 14.5v4"/><rect x="15" y="9" width="6.5" height="11" rx="1.8"/>',
  table: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 9.5h18M3 14.8h18M9.5 9.5V20"/>',
  home: '<path d="m3 10.5 9-7 9 7V20a1 1 0 0 1-1 1h-5v-6.5h-6V21H4a1 1 0 0 1-1-1z"/>',
  mic: '<rect x="9" y="2.5" width="6" height="11" rx="3"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21"/>',
  disc: '<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="2.5"/>',
  music: '<path d="M9 18V5.5l11-2V16"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>',
  clock: '<circle cx="12" cy="12" r="9.5"/><path d="M12 6.5V12l3.5 2"/>',
  annual: '<rect x="3" y="5" width="18" height="16" rx="4"/><path d="M7 3v4m10-4v4M3 10h18m-13 7v-2m4 2v-4m4 4v-3"/>',
  chart: '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20.5 20.5-4.2-4.2"/>',
  gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>',
  moon: '<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5Z"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  down: '<path d="m6 9.5 6 6 6-6"/>',
  up: '<path d="M12 19V5M6 11l6-6 6 6"/>', under: '<path d="M12 5v14M6 13l6 6 6-6"/>', // arrows that move something
  next: '<path d="m9.5 5.5 6.5 6.5-6.5 6.5"/>',
  back: '<path d="m14.5 5.5-6.5 6.5 6.5 6.5"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-12M9 7V4h6v3"/>',
  ear: '<path d="M7 9.5a5 5 0 0 1 10 0c0 3.2-2.5 3.8-3.4 5.6-.8 1.7-.6 4.4-3 4.4-1.7 0-2.6-1.3-2.6-2.7"/><path d="M10.5 9.5a1.5 1.5 0 0 1 3 0"/>',
  key: '<circle cx="8" cy="15" r="4.5"/><path d="m11.2 11.8 8.3-8.3M16.5 6.5l2.5 2.5M14 9l2 2"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><circle cx="9" cy="10" r="2"/><path d="m21 16-5-5-9 9"/>',
  inbox: '<path d="M12 3v11M7.5 9.5 12 14l4.5-4.5"/><path d="M3 14v4.5A2.5 2.5 0 0 0 5.5 21h13a2.5 2.5 0 0 0 2.5-2.5V14"/>',
  copy: '<rect x="8" y="8" width="13" height="13" rx="2.5"/><path d="M16 8V5.5A2.5 2.5 0 0 0 13.5 3h-8A2.5 2.5 0 0 0 3 5.5v8A2.5 2.5 0 0 0 5.5 16H8"/>',
  box: '<path d="M3 7.5 12 3l9 4.5v9L12 21l-9-4.5z"/><path d="m3 7.5 9 4.5 9-4.5M12 12v9"/>',
  palette: '<path d="M12 3a9 9 0 0 0 0 18c1.4 0 2-.9 2-1.8 0-1.4-1.2-1.7-1.2-3 0-1 .8-1.7 1.8-1.7H17a4 4 0 0 0 4-4C21 6.4 17 3 12 3Z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>',
  users: '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 4.6a3.5 3.5 0 0 1 0 6.8M18 14a6.5 6.5 0 0 1 3.5 6"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
  download: '<path d="M12 3v12M7 10.5l5 5 5-5M4 20h16"/>',
  upload: '<path d="M12 16V4M7 8.5l5-5 5 5M4 20h16"/>',
  clip: '<path d="m20 11.5-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.3 3.3 0 0 1 4.7 4.7l-8.5 8.5a1.7 1.7 0 0 1-2.4-2.4l7.8-7.8"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/>',
  logout: '<path d="M14 4h4.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H14M10 16.5 5.5 12 10 7.5M5.5 12H15"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  split: '<path d="M12 21v-6.5l-7-7M12 14.5l7-7M5 12.5v-5h5M19 12.5v-5h-5"/>',
  grip: '<path d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01"/>',
  check: '<path d="m5.5 12.5 4.5 4.5 9-10"/>',
  plug: '<path d="M9 3v5M15 3v5M6.5 8h11v3a5.5 5.5 0 0 1-11 0zM12 16.5V21"/>',
  open: '<path d="M5 12h13M13 6.5l5.5 5.5-5.5 5.5"/>',
  newtab: '<path d="M14 4h6v6M20 4l-9 9M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
  link: '<path d="M10 14a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1 1M14 10a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1-1"/>',
  flame: '<path d="M12 21a6.5 6.5 0 0 0 6.5-6.5c0-4.5-4-6.5-4.5-11-3 2-6 5.5-5.5 9-1-.5-1.8-1.5-2-2.5A6.5 6.5 0 0 0 12 21Z"/>',
  trophy: '<path d="M7.5 4h9v5a4.5 4.5 0 0 1-9 0zM7.5 6H4v1.5A3.5 3.5 0 0 0 7.5 11M16.5 6H20v1.5a3.5 3.5 0 0 1-3.5 3.5M12 13.5V18M8 21h8M9.5 18h5"/>',
};
const CHEVRONS = ['down', 'next', 'back']; // drawn a little firmer, see svg.i.cv in app.css
export const ic = (n) => raw(`<svg class="i${CHEVRONS.includes(n) ? ' cv' : ''}" aria-hidden="true" viewBox="0 0 24 24">${IC[n]}</svg>`);

/** The name someone chose for themselves, else the name they log in with. */
export const profileName = (me) => me?.username || '';
/** Logged-in user's circular avatar: uploaded picture, else their initial or a person icon. */
export function userAvatar(me, size = 128) {
  const ch = [...profileName(me).trim()][0]?.toUpperCase() || '';
  const fb = ch ? html`<span class="uav-in" aria-hidden="true">${ch}</span>` : ic('user');
  return html`<span class="av uav${me?.avatar ? ' has-img' : ''}">${fb}${raw(imgTag(me?.avatar, size))}</span>`;
}

/* ---------- small building blocks ---------- */
export const empty = (icon, title, sub = '') => html`<div class="void"><span class="ring">${ic(icon)}</span><b>${tr(title)}</b>${sub ? html`<span>${tr(sub)}</span>` : ''}</div>`;

/** What was asked did not come: says so in place of the old answer, with a button to ask again. */
export function trouble(box, e, again) {
  box.innerHTML = html`<div class="void" role="alert"><span class="ring">${ic('search')}</span><b>${tr('Something went wrong')}</b><span>${e.message}</span><button class="btn" type="button" style="margin-top:8px">${tr('Try again')}</button></div>`.__raw;
  box.querySelector('button').addEventListener('click', again);
}

export function bars(counts, labelAt, opts = {}) {
  const max = Math.max(...counts, 0), top = max || 1, last = counts.length - 1, hi = opts.hi ?? last;
  const mid = max >= 2 ? Math.round(max / 2) : ''; // with 0 or 1 plays a middle number would only repeat the top one
  return html`<div class="chart ${(opts.grow ?? anim.charts) ? 'grow' : ''}"><div class="ax num"><span>${max || ''}</span><span>${mid}</span><span>0</span></div>
    <div class="plot" ${opts.wide ? raw('style="gap:clamp(6px,1.4vw,18px)"') : ''}>${counts.map((v, i) => html`<button type="button" class="b ${i === hi ? 'hi' : ''}${v ? '' : ' z'}" style="--i:${i};${v ? `height:${Math.max((v / top) * 100, 1.5)}%` : ''}" aria-label="${labelAt(i)}: ${plural(v, 'listen', 'listens')}" data-tip="${labelAt(i)}: ${plural(v, 'listen', 'listens')}" ${raw(opts.month && v ? `data-ym="${opts.month(i)}"` : '')}></button>`)}</div></div>
    <div class="xl"><span>${labelAt(0)}</span><span>${labelAt(Math.floor(last / 2))}</span><span>${opts.lastLabel || labelAt(last)}</span></div>`;
}
/** The month of a bar as "2026-10"; a click on it opens that month in the Year overview (app.js). */
export const monthAt = (from) => (i) => { const [y, m] = from.split('-').map(Number); return ymd(new Date(y, m - 1 + i, 1)).slice(0, 7); };
export const monthLabelAt = (from) => (i) => { const [y, m] = from.split('-').map(Number); return new Date(y, m - 1 + i, 1).toLocaleDateString(LOC, { month: 'short', year: '2-digit' }); };

/** The artist names under a title: each one opens its artist page (a click inside a row link, caught in the click handler). */
export const by = (it) => (it.ar?.length ? it.ar.map((r, i) => html`${i ? ', ' : ''}<span class="by" data-artist="${r.id}">${r.title}</span>`) : it.sub || '');

const delBtn = (p) => (state.me?.authed ? html`<button class="del" type="button" data-del="${p.trackId}/${p.ts}" title="${tr('Delete this listen')}" aria-label="${tr('Delete this listen')}">${ic('trash')}</button>` : '');
/** A row that has buttons is a div with a link inside (a button inside a link is invalid HTML); other rows are plain links. */
export const trackRow = (p, withTime, n = 1) => withTime
  ? html`<div class="row"><a class="rl" href="/album/${p.albumId}"><span class="time num">${hm(p.ts)}</span>${sleeve(p.albumId, p.title, p.image, 128)}
  <div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r" title="${shownApp(p.client) || ''}">${appTag(p.client)}</div></a>${delBtn(p)}</div>`
  : html`<a class="row" href="/album/${p.albumId}" ${raw(state.me?.authed ? `data-listen="${p.trackId}/${p.ts}"` : '')}>${sleeve(p.albumId, p.title, p.image, 128)}
  <div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r">${n > 1 ? html`<b>${n}×</b> · ` : ''}${ago(p.ts)}</div></a>`;

/** Same track several times in a row (a loop, a repeat) becomes one group; items are newest first. */
export const runs = (items) => items.reduce((out, p) => { const g = out[out.length - 1]; if (g && g[0].trackId === p.trackId && dayLabel(g[0].ts) === dayLabel(p.ts)) g.push(p); else out.push([p]); return out; }, []); // a repeat over midnight splits per day
const rng = (g) => { const a = hm(g[0].ts), z = hm(g[g.length - 1].ts); return html`<span>${z}</span>${a !== z ? html`<span>–${a}</span>` : ''}`; };
const inRun = new Map(); // "trackId/ts" -> listen, to turn a group back into a row
/** One app for the whole group: name it once, on the group's own line. */
const oneApp = (g) => (g.every((p) => shownApp(p.client) === shownApp(g[0].client)) ? g[0].client : null);
// home: the Recently played list, which has no time column and says "5 min ago" instead
const runRow = (g, home = false) => {
  g.forEach((p) => inRun.set(p.trackId + '/' + p.ts, p));
  const app = oneApp(g);
  return html`<div class="run${home ? ' home' : ''}"><div class="row head" ${raw(home && state.me?.authed ? `data-listen="${g[0].trackId}/${g[0].ts}"` : '')}><a class="rl" href="/album/${g[0].albumId}">${home ? '' : html`<span class="time num rng">${rng(g)}</span>`}${sleeve(g[0].albumId, g[0].title, g[0].image, 128)}
  <div class="meta"><div class="t">${g[0].title}</div><div class="s">${by(g[0])}</div></div><div class="r">${home ? ago(g[0].ts) : app ? appTag(app) : ''}</div></a><button class="runbtn num" type="button" aria-expanded="false" aria-label="${tr('{n} plays, show when', { n: g.length })}"><b>${g.length}×</b>${ic('down')}</button></div>
  <div class="subs" inert><div>${g.map((p) => html`<div class="row sub" data-ts="${p.ts}"><span class="time num">${hm(p.ts)}</span><div class="meta"><div class="s">${app ? '' : p.client ? appTag(p.client) : tr('Played')}</div></div>${delBtn(p)}</div>`)}</div></div></div>`;
};
export const histRow = (g) => (g.length > 1 ? runRow(g) : trackRow(g[0], true));
export const recentRow = (g) => (g.length > 1 ? runRow(g, true) : trackRow(g[0], false));
/** After a delete inside a group the count and the time range follow. */
export function refreshRun(run) {
  const ts = [...run.querySelectorAll('.sub')].map((r) => +r.dataset.ts);
  const one = ts.length === 1 && inRun.get(run.querySelector('[data-del]')?.dataset.del);
  const home = run.classList.contains('home');
  if (one) { run.outerHTML = trackRow(one, !home).__raw; return; }
  if (home) run.querySelector('.head .r').textContent = ago(Math.max(...ts));
  else run.querySelector('.rng').innerHTML = rng([{ ts: Math.max(...ts) }, { ts: Math.min(...ts) }]).__raw;
  run.querySelector('.runbtn b').textContent = ts.length + '×';
  run.querySelector('.runbtn').setAttribute('aria-label', tr('{n} plays, show when', { n: ts.length }));
}
export function bindRuns(box) {
  box.addEventListener('click', (e) => {
    const b = e.target.closest('.runbtn'); if (!b) return;
    const run = b.closest('.run'), open = run.classList.toggle('open');
    b.setAttribute('aria-expanded', String(open)); run.querySelector('.subs').inert = !open;
  });
}

export function topList(items, kind) {
  if (!items.length) return empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.');
  const top = Math.max(1, items[0].count);
  return html`<div class="list rank">${items.map((it, i) => {
    const href = kind === 'artist' ? `/artist/${it.id}` : `/album/${it.albumId || it.id}`;
    const movement=rankChange(it);
    const lead = kind === 'artist' ? avatar(it.id, it.title, it.image) : sleeve(it.albumId || it.id, it.title, it.image);
    return html`<a class="row" href="${href}"><span class="rk num">${i + 1}</span>${lead}<div class="meta"><div class="t">${it.title}</div>${it.sub ? html`<div class="s">${by(it)}</div>` : ''}${items.length > 1 ? html`<div class="bar2"><i style="width:${Math.max(3, Math.round(100 * it.count / top))}%"></i></div>` : ''}</div>${movement}<div class="r num">${it.count}×</div></a>`;
  })}</div>`;
}

export const tile = (it, kind, extra = '', plays = false, rank = '') => kind === 'artist'
  ? html`<a class="tile c" href="/artist/${it.id}">${rank}${avatar(it.id, it.title, it.image, 300)}<div class="t">${it.title}</div><div class="s num">${extra || plural(it.count, 'play', 'plays')}</div></a>`
  : html`<a class="tile" href="/album/${it.id}">${sleeve(it.id, it.title, it.image, 300)}${plays && it.count ? html`<span class="badge num" title="${tr('Played {n}×', { n: it.count })}">${it.count}×</span>` : ''}<div class="t">${rank}${it.title}</div><div class="s">${extra || by(it)}</div></a>`;

export const nowCard = (now) => {
  if (!now) return html``;
  const inner = html`${sleeve(now.albumId, now.title, now.image, 128)}<div class="meta"><div class="t">${now.title}</div><div class="s">${by(now)}</div></div><div class="r"><span class="eq"><i></i><i></i><i></i></span>${tr('Now')}<span class="nowt num" hidden></span></div>${raw('<progress class="nowp" max="1" aria-hidden="true" hidden></progress>')}`;
  return now.albumId ? html`<a class="row" href="/album/${now.albumId}">${inner}</a>` : html`<div class="row static">${inner}</div>`; // a track not yet in the library has no album page
};

/** What /now answered: the track, and for a known length how far it is. The time runs on in the browser between two answers. */
export function setNow(r) {
  state.now = r.now;
  state.nowFrom = r.elapsed == null ? null : performance.now() - r.elapsed * 1000;
  tickNow();
}
function tickNow() {
  const text = document.querySelector('#nowslot .nowt'), bar = document.querySelector('#nowslot .nowp');
  if (!text) return;
  const len = state.now?.length || 0, at = len && state.nowFrom != null ? Math.min(len, Math.max(0, Math.floor((performance.now() - state.nowFrom) / 1000))) : null;
  text.hidden = !len; text.textContent = !len ? '' : at == null ? dur(len) : `${dur(at) || '0:00'} / ${dur(len)}`;
  bar.hidden = at == null; if (at != null) bar.value = at / len;
}
setInterval(tickNow, 1000);

/** A listen of the track that plays right now is already shown as "Now": the list leaves it out until it stops. */
export const notNow = (items, now) => (now ? items.filter((p) => !(p.ts >= now.ts - 30 && (now.trackId ? p.trackId === now.trackId : p.title === now.title && p.albumId === now.albumId))) : items);

export const facts = (rows) => html`<div class="facts num">${rows.map(([v, l]) => html`<div><b>${v}</b><span>${tr(l)}</span></div>`)}</div>`;

const HEAT = ['--heat0', '--heat1', '--heat2', '--heat3', '--heat4', '--heat5', '--heat6'];
// made once: a year has 365 days, and making one for every day took most of the time of the Year overview
const dayShort = new Intl.DateTimeFormat(LOC, { weekday: 'short', day: 'numeric', month: 'long' }), dayLong = new Intl.DateTimeFormat(LOC, { weekday: 'long', day: 'numeric', month: 'long' });
/** Heat step 0-6 for n listens on a day, against the busiest day mx. */
export const heatLevel = (n, mx) => (n === 0 ? 0 : Math.min(6, 1 + Math.floor(Math.sqrt(n / mx) * 5.999)));
export function heatmap(heat) {
  const first = new Date(heat.from + 'T12:00:00');
  const offset = (first.getDay() + W0) % 7; // the grid starts on the chosen first day
  const cells = [...Array(offset).fill(null), ...heat.counts, ...Array(heat.ahead || 0).fill(null)]; // ahead: days still to come keep their place
  while (cells.length % 7) cells.push(null);
  const cols = cells.length / 7, mx = Math.max(...heat.counts, 1);
  const dayAt = (i) => { const d = new Date(first); d.setDate(d.getDate() + i - offset); return d; };
  const weekAt = (c) => dayAt(Math.max(c * 7, offset)), monthOf = (c) => weekAt(c).getMonth();
  const cell = (n, i) => { if (n === null) return '<i style="visibility:hidden"></i>';
    const d = dayAt(i), tipText = `${dayShort.format(d)}: ${plural(n, 'listen', 'listens')}`;
    const aria = `${dayLong.format(d)}: ${plural(n, 'listen', 'listens')}`;
    return `<button type="button" tabindex="${i === offset + heat.counts.length - 1 ? 0 : -1}" data-day="${ymd(d)}" style="background:var(${HEAT[heatLevel(n, mx)]})" aria-label="${esc(aria)}" data-tip="${esc(tipText)}"></button>`; };
  // month name above the first week of each month, never two names touching: a few days left of the first month give way to the next one
  const starts = Array.from({ length: cols }, (_, c) => c).filter((c) => !c || monthOf(c) !== monthOf(c - 1)), named = starts[1] < 2 ? starts.slice(1) : starts;
  const months = named.filter((c, i) => c < cols - 1 && (!i || c - named[i - 1] >= 2)).map((c) => `<span style="grid-column:${c + 1}">${esc(weekAt(c).toLocaleDateString(LOC, { month: 'short' }))}</span>`).join('');
  return html`<div class="heatw"><div></div><div class="heatm" style="grid-template-columns:repeat(${cols},minmax(0,1fr))" aria-hidden="true">${raw(months)}</div>
    <div class="heatd" aria-hidden="true"><span>${WD[0]}</span><span></span><span>${WD[2]}</span><span></span><span>${WD[4]}</span><span></span><span>${WD[6]}</span></div>
    <div class="heat" style="grid-template-columns:repeat(${cols},minmax(0,1fr))">${raw(cells.map(cell).join(''))}</div></div>
    <div class="legend" aria-hidden="true">${tr('Less')} ${raw(HEAT.map((h) => `<i style="background:var(${h})"></i>`).join(''))} ${tr('More')}</div>`;
}

/* ---------- popups, observers, and small animations ---------- */
export const popIsOpen = (pop) => !pop.hidden && !pop.classList.contains('out');
export const popShut = (pop) => {
  if (!popIsOpen(pop)) return;
  if (reduced()) { pop.hidden = true; return; }
  pop.classList.add('out');
  setTimeout(() => { if (!pop.classList.contains('out')) return; pop.hidden = true; pop.classList.remove('out'); }, 120);
};
export const popOpen = (pop) => { pop.classList.remove('out'); pop.hidden = false; };

let menuCtl = null; // closes the open menu on a click outside it; the listeners go away on every page change
let viewObs = [];
export const addViewObs = (o) => { viewObs.push(o); };
export const clearObs = () => { viewObs.forEach((o) => o.disconnect()); viewObs = []; };
export const menuClear = () => { menuCtl?.abort(); menuCtl = null; };
export const menuSignal = () => menuCtl?.signal || menuAbort(); // a second menu on the same page
export const menuAbort = () => {
  menuClear(); menuCtl = new AbortController();
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    document.querySelectorAll('.pop').forEach(popShut);
    const openBtn = document.querySelector('.menu [aria-expanded=true]');
    if (openBtn) { openBtn.setAttribute('aria-expanded', 'false'); openBtn.focus({ preventScroll: true }); }
  }, { signal: menuCtl.signal });
  return menuCtl.signal;
};

/** A menu in a card that would cut it off: it lives in the body and closes on a scroll, like a system menu, because it does not follow its button.
    Returns what puts it next to the button; call that once it is open. */
export const floatPop = (menu, btn, pop, shut) => {
  const signal = menuSignal();
  document.body.append(pop); signal.addEventListener('abort', () => pop.remove());
  addEventListener('scroll', (e) => { if (!pop.contains(e.target)) shut(); }, { capture: true, passive: true, signal }); addEventListener('resize', shut, { signal });
  document.addEventListener('click', (e) => { if (!menu.contains(e.target) && !pop.contains(e.target)) shut(); }, { capture: true, signal }); // capture: another menu's button keeps its click to itself
  return () => {
    const r = btn.getBoundingClientRect(), below = innerHeight - r.bottom - 14, up = pop.offsetHeight > below && r.top > below; // no room below: open upwards
    Object.assign(pop.style, { position: 'fixed', top: up ? 'auto' : r.bottom + 6 + 'px', bottom: up ? innerHeight - r.top + 6 + 'px' : 'auto', left: 'auto', right: document.documentElement.clientWidth - r.right + 'px', transformOrigin: up ? 'bottom right' : 'top right' });
  };
};

export function reveal(root) {
  root.querySelectorAll('img').forEach((i) => { if (i.complete && i.naturalWidth) i.classList.add('on', 'i'); });
}

/** Filter or sort in the library: tiles that stay glide to their new place, new ones rise in one after another. */
export function swapAnimated(grid, markup) {
  const key = (el) => el.getAttribute?.('href') || el.querySelector?.('a[href]')?.getAttribute('href') || '';
  const calm = reduced();
  const before = new Map();
  if (!calm) [...grid.children].forEach((el) => { const k = key(el), r = el.getBoundingClientRect(); if (k && r.bottom > -200 && r.top < innerHeight + 200) before.set(k, r); });
  grid.innerHTML = markup;
  if (calm) return;
  const fresh = [];
  [...grid.children].forEach((el) => {
    const was = before.get(key(el));
    if (!was) { fresh.push(el); return; }
    const r = el.getBoundingClientRect(), dx = was.left - r.left, dy = was.top - r.top;
    if (dx || dy) el.animate([{ transform: `translate(${dx}px,${dy}px)` }, { transform: 'none' }], { duration: 480, easing: 'cubic-bezier(.16,1,.3,1)' });
  });
  riseIn(fresh);
}

/** The items on screen rise in one after another (filtering the library, opening History). */
export function riseIn(els, delay = 0, step = 28) {
  if (reduced() || anim.still) return;
  const near = [...els].filter((el) => { const r = el.getBoundingClientRect(); return r.top <= innerHeight + 200 && r.bottom >= -200; }); // measure everything first: moving one and measuring the next makes the browser start over each time
  near.forEach((el, n) => el.animate([{ opacity: 0, transform: 'translateY(12px) scale(.94)' }, { opacity: 1, transform: 'none' }], { duration: 420, delay: delay + Math.min(n, 14) * step, easing: 'cubic-bezier(.16,1,.3,1)', fill: 'backwards' }));
}

/** The row slides away and the rest closes up smoothly. */
export function goneRow(row, after) {
  row.classList.add('leaving'); // a second delete within the animation must not count this row any more
  const sec = row.closest('.dayg');
  const el = sec && !sec.querySelector('.list > :not(.leaving)') ? sec : row; // last line of the day: the whole day card leaves
  const done = () => { el.remove(); after?.(); };
  if (reduced()) { done(); return; }
  el.style.height = el.offsetHeight + 'px'; el.style.overflow = 'hidden'; void el.offsetHeight;
  el.style.transition = 'height .4s var(--out), min-height .4s var(--out), margin-top .4s var(--out), padding .4s var(--out), border-width .4s var(--out), opacity .25s, transform .4s var(--out)';
  Object.assign(el.style, { height: '0px', minHeight: '0px', marginTop: '0px', opacity: '0', transform: 'translateX(40px)', paddingTop: '0px', paddingBottom: '0px', borderBottomWidth: '0px' });
  setTimeout(done, 450);
}

export function rankChange(x){
 const v=x.newEntry?null:x.shift
 if(v===undefined)return ''
 const text=v===null?tr('Not played in the previous period'):v===0?tr('Unchanged'):tr(v>0?'Up {n}':'Down {n}',{n:Math.abs(v)})
 return html`<span class="rankchange ${v===null?'fresh':v>0?'up':v<0?'down':'equal'}" title="${text}" aria-label="${text}">${v===null?tr('New entry'):v===0?'–':(v>0?'↑ ':'↓ ')+(Math.abs(v)>20?'20+':Math.abs(v))}</span>`
}

export const albumRail = (items, numbered = false) => html`<div class="scroll">${items.map((a, i) =>
  tile(a, 'album', '', true, numbered ? html`<span class="album-position num">${i + 1}</span>` : '')
)}</div>`;

// Library sorting and chart length use the same anchored menu.
export function filterMenu(options, value) {
  return html`<div class="menu" id="sortmenu"><button class="btn ghost" id="sortbtn" type="button" aria-haspopup="menu" aria-expanded="false"><span>${options.find(([k]) => k === value)[1]}</span>${ic('down')}</button>
      <div class="pop" role="menu" hidden>${options.map(([k, l]) => html`<button type="button" role="menuitemradio" data-sort="${k}" aria-checked="${String(k === value)}">${l}</button>`)}</div></div>`;
}

export function bindFilterMenu(select) {
  const menu = $('#sortmenu'), pop = menu.querySelector('.pop'), btn = $('#sortbtn');
  const shut = () => { popShut(pop); btn.setAttribute('aria-expanded', 'false'); };
  const open = () => { popOpen(pop); btn.setAttribute('aria-expanded', 'true'); };
  btn.addEventListener('click', e => {
    e.stopPropagation();
    if (popIsOpen(pop)) shut();
    else {
      open();
      if (!e.detail) pop.querySelector('[aria-checked=true]')?.focus();
    }
  });
  document.addEventListener('click', e => { if (!menu.contains(e.target)) shut(); }, { capture: true, signal: menuAbort() });
  menu.addEventListener('keydown', e => {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return;
    e.preventDefault();
    e.stopPropagation();
    open();
    const rows = [...pop.querySelectorAll('button')], i = rows.indexOf(document.activeElement);
    const next = e.key === 'Home' ? 0 : e.key === 'End' ? rows.length - 1 :
      i < 0 ? rows.findIndex(x => x.getAttribute('aria-checked') === 'true') :
      (i + (e.key === 'ArrowDown' ? 1 : -1) + rows.length) % rows.length;
    rows[next]?.focus();
  });
  menu.addEventListener('focusout', e => { if (e.relatedTarget && !menu.contains(e.relatedTarget)) shut(); });
  pop.addEventListener('click', e => {
    const b = e.target.closest('[data-sort]');
    if (!b) return;
    pop.querySelectorAll('[data-sort]').forEach(x => x.setAttribute('aria-checked', String(x === b)));
    btn.querySelector('span').textContent = b.textContent;
    shut();
    btn.focus({ preventScroll: true });
    select(b.dataset.sort);
  });
}

/** What a folded settings card says: its explanation and its status. On a phone the status sits before the explanation (data-st, settings.css). */
export function foldSays(card, note, status) {
  const small = card.querySelector('.ft small');
  if (note !== null) small.textContent = note;
  if (status !== undefined) { small.dataset.st = status; card.querySelector('.fs').textContent = status; }
}
