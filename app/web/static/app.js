import { html, raw, esc, api, dropPictures, AuthError, onAuth, fmtNum, plural, hm, fmtDate, dur, ago, dayLabel, sleeve, avatar, imgTag, hours, announce, toast, confirmModal, hourLabel, updatesOn, checkUpdate } from './lib.js';
import { initPalette, openPalette } from './palette.js';
import { initContextMenu } from './ctxmenu.js';
import { spring, project, rubberband } from './spring.js';
import { tintOf } from './color.js';
import { seg, segs, measure, place } from './seg.js';
import { appTag, ICONS } from './apps.js';
import { isDark, setScheme, syncMeta, layout } from './theme.js';
import { tr, LOC, TIME, WEEK, translateStatic } from './i18n.js';

const $ = (s) => document.querySelector(s);
const view = $('#view');
const PERIODS = [['day', tr('Day')], ['week', tr('Week')], ['month', tr('Month')], ['year', tr('Year')], ['all', tr('All')]];
const WHEN = { day: 'Today', week: 'This week', month: 'This month', year: 'This year', all: 'In total' };
const anim = { charts: true }; // chart bars only grow on a page change, not on Day/Week/Month
const scrollAt = new Map();
const ls = { // storage can be blocked (private window): then nothing is remembered
  get: (k) => { try { return localStorage.getItem(k); } catch { return null; } },
  set: (k, v) => { try { localStorage.setItem(k, v); } catch { /* not saved */ } },
};
const state = { period: ls.get('playtrail-period') || 'week', tab: 'artist', me: null, now: null };
let editMod = null;
const loadEdit = () => (editMod ||= import('./edit.js'));
let heatCache = null;
async function getHeatmap() {
  if (heatCache && Date.now() - heatCache.ts < 60000) return heatCache.data;
  const data = await api('heatmap');
  heatCache = { data, ts: Date.now() };
  return data;
}
const dropHeatCache = () => { heatCache = null; };

// simple drawings of our own, no official logos
const IC = {
  home: '<path d="m3 10.5 9-7 9 7V20a1 1 0 0 1-1 1h-5v-6.5h-6V21H4a1 1 0 0 1-1-1z"/>',
  mic: '<rect x="9" y="2.5" width="6" height="11" rx="3"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21"/>',
  disc: '<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="2.5"/>',
  music: '<path d="M9 18V5.5l11-2V16"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>',
  clock: '<circle cx="12" cy="12" r="9.5"/><path d="M12 6.5V12l3.5 2"/>',
  chart: '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20.5 20.5-4.2-4.2"/>',
  gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>',
  moon: '<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5Z"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  down: '<path d="m6 9.5 6 6 6-6"/>',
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
  plug: '<path d="M9 3v5M15 3v5M6.5 8h11v3a5.5 5.5 0 0 1-11 0zM12 16.5V21"/>',
  open: '<path d="M5 12h13M13 6.5l5.5 5.5-5.5 5.5"/>',
  newtab: '<path d="M14 4h6v6M20 4l-9 9M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
  link: '<path d="M10 14a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1 1M14 10a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1-1"/>',
  flame: '<path d="M12 21a6.5 6.5 0 0 0 6.5-6.5c0-4.5-4-6.5-4.5-11-3 2-6 5.5-5.5 9-1-.5-1.8-1.5-2-2.5A6.5 6.5 0 0 0 12 21Z"/>',
  trophy: '<path d="M7.5 4h9v5a4.5 4.5 0 0 1-9 0zM7.5 6H4v1.5A3.5 3.5 0 0 0 7.5 11M16.5 6H20v1.5a3.5 3.5 0 0 1-3.5 3.5M12 13.5V18M8 21h8M9.5 18h5"/>',
  ...ICONS,
};
export const ic = (n) => raw(`<svg class="i" aria-hidden="true" viewBox="0 0 24 24">${IC[n]}</svg>`);
const NAV = [['home', tr('Home'), '/'], ['mic', tr('Artists'), '/artists'], ['disc', tr('Albums'), '/albums'], ['music', tr('Tracks'), '/tracks'], ['clock', tr('History'), '/history'], ['chart', tr('Charts'), '/charts']];
const TABS = [['home', tr('Home'), '/'], ['disc', tr('Library'), '/artists'], ['clock', tr('History'), '/history'], ['chart', tr('Charts'), '/charts'], ['search', tr('Search'), '#search']];

/* ---------- small building blocks ---------- */
const empty = (icon, title, sub = '') => html`<div class="void"><span class="ring">${ic(icon)}</span><b>${tr(title)}</b>${sub ? html`<span>${tr(sub)}</span>` : ''}</div>`;
const skeleton = (path) => /^\/(artists|albums)$/.test(path)
  ? html`<div class="sk" style="width:220px;height:44px;margin:10px 0 24px"></div><div class="sk-tiles${path === '/artists' ? ' c' : ''}">${Array.from({ length: 12 }, () => html`<span class="sk"></span>`)}</div>`
  : html`<div class="sk" style="width:260px;height:44px;margin:10px 0 24px"></div>${Array.from({ length: 8 }, (_, i) => html`<div class="sk-row"><span class="sk"></span><span class="sk" style="height:16px;width:${60 - (i % 3) * 12}%"></span></div>`)}`;

function bars(counts, labelAt, opts = {}) {
  const max = Math.max(...counts, 0), top = max || 1, last = counts.length - 1, hi = opts.hi ?? last;
  const mid = max >= 2 ? Math.round(max / 2) : ''; // with 0 or 1 plays a middle number would only repeat the top one
  return html`<div class="chart ${(opts.grow ?? anim.charts) ? 'grow' : ''}"><div class="ax num"><span>${max || ''}</span><span>${mid}</span><span>0</span></div>
    <div class="plot" ${opts.wide ? raw('style="gap:clamp(6px,1.4vw,18px)"') : ''}>${counts.map((v, i) => html`<button type="button" class="b ${i === hi ? 'hi' : ''}${v ? '' : ' z'}" style="--i:${i};${v ? `height:${Math.max((v / top) * 100, 1.5)}%` : ''}" aria-label="${labelAt(i)}: ${plural(v, 'listen', 'listens')}" data-tip="${labelAt(i)}: ${plural(v, 'listen', 'listens')}"></button>`)}</div></div>
    <div class="xl"><span>${labelAt(0)}</span><span>${labelAt(Math.floor(last / 2))}</span><span>${opts.lastLabel || labelAt(last)}</span></div>`;
}
const monthLabelAt = (from) => (i) => { const [y, m] = from.split('-').map(Number); return new Date(y, m - 1 + i, 1).toLocaleDateString(LOC, { month: 'short', year: '2-digit' }); };

const delBtn = (p) => (state.me?.authed ? html`<button class="del" type="button" data-del="${p.trackId}/${p.ts}" title="${tr('Delete this listen')}" aria-label="${tr('Delete this listen')}">${ic('trash')}</button>` : '');
/** A row that has buttons is a div with a link inside (a button inside a link is invalid HTML); other rows are plain links. */
const trackRow = (p, withTime, n = 1) => withTime
  ? html`<div class="row"><a class="rl" href="/album/${p.albumId}"><span class="time num">${hm(p.ts)}</span>${sleeve(p.albumId, p.title, p.image, 128)}
  <div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r" title="${p.client || ''}">${appTag(p.client)}</div></a>${delBtn(p)}</div>`
  : html`<a class="row" href="/album/${p.albumId}" ${raw(state.me?.authed ? `data-listen="${p.trackId}/${p.ts}"` : '')}>${sleeve(p.albumId, p.title, p.image, 128)}
  <div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r">${n > 1 ? html`<b>${n}×</b> · ` : ''}${ago(p.ts)}</div></a>`;

/** Same track several times in a row (a loop, a repeat) becomes one group; items are newest first. */
const runs = (items) => items.reduce((out, p) => { const g = out[out.length - 1]; if (g && g[0].trackId === p.trackId && dayLabel(g[0].ts) === dayLabel(p.ts)) g.push(p); else out.push([p]); return out; }, []); // a repeat over midnight splits per day
const rng = (g) => { const a = hm(g[0].ts), z = hm(g[g.length - 1].ts); return html`<span>${z}</span>${a !== z ? html`<span>–${a}</span>` : ''}`; };
const inRun = new Map(); // "trackId/ts" -> listen, to turn a group back into a row
const runRow = (g) => (g.forEach((p) => inRun.set(p.trackId + '/' + p.ts, p)), html`<div class="run"><div class="row head"><a class="rl" href="/album/${g[0].albumId}"><span class="time num rng">${rng(g)}</span>${sleeve(g[0].albumId, g[0].title, g[0].image, 128)}
  <div class="meta"><div class="t">${g[0].title}</div><div class="s">${by(g[0])}</div></div></a><button class="runbtn num" type="button" aria-expanded="false" aria-label="${tr('{n} plays, show when', { n: g.length })}"><b>${g.length}×</b>${ic('down')}</button></div>
  <div class="subs" inert><div>${g.map((p) => html`<div class="row sub" data-ts="${p.ts}"><span class="time num">${hm(p.ts)}</span><div class="meta"><div class="s">${p.client ? appTag(p.client) : tr('Played')}</div></div>${delBtn(p)}</div>`)}</div></div></div>`);
const histRow = (g) => (g.length > 1 ? runRow(g) : trackRow(g[0], true));
/** After a delete inside a group the count and the time range follow. */
function refreshRun(run) {
  const ts = [...run.querySelectorAll('.sub')].map((r) => +r.dataset.ts);
  const one = ts.length === 1 && inRun.get(run.querySelector('[data-del]')?.dataset.del);
  if (one) { run.outerHTML = trackRow(one, true).__raw; return; }
  run.querySelector('.rng').innerHTML = rng([{ ts: Math.max(...ts) }, { ts: Math.min(...ts) }]).__raw;
  run.querySelector('.runbtn b').textContent = ts.length + '×';
  run.querySelector('.runbtn').setAttribute('aria-label', tr('{n} plays, show when', { n: ts.length }));
}
function bindRuns(box) {
  box.addEventListener('click', (e) => {
    const b = e.target.closest('.runbtn'); if (!b) return;
    const run = b.closest('.run'), open = run.classList.toggle('open');
    b.setAttribute('aria-expanded', String(open)); run.querySelector('.subs').inert = !open;
  });
}

function topList(items, kind) {
  if (!items.length) return empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.');
  const top = Math.max(1, items[0].count);
  return html`<div class="list rank">${items.map((it, i) => {
    const href = kind === 'artist' ? `/artist/${it.id}` : `/album/${it.albumId || it.id}`;
    const lead = kind === 'artist' ? avatar(it.id, it.title, it.image) : sleeve(it.albumId || it.id, it.title, it.image);
    return html`<a class="row" href="${href}"><span class="rk num">${i + 1}</span>${lead}<div class="meta"><div class="t">${it.title}</div>${it.sub ? html`<div class="s">${by(it)}</div>` : ''}${items.length > 1 ? html`<div class="bar2"><i style="width:${Math.max(3, Math.round(100 * it.count / top))}%"></i></div>` : ''}</div><div class="r num">${it.count}×</div></a>`;
  })}</div>`;
}

const tile = (it, kind, extra = '', plays = false) => kind === 'artist'
  ? html`<a class="tile c" href="/artist/${it.id}">${avatar(it.id, it.title, it.image, 300)}<div class="t">${it.title}</div><div class="s num">${extra || plural(it.count, 'play', 'plays')}</div></a>`
  : html`<a class="tile" href="/album/${it.id}">${sleeve(it.id, it.title, it.image, 300)}${plays && it.count ? html`<span class="badge num" title="${tr('Played {n}×', { n: it.count })}">${it.count}×</span>` : ''}<div class="t">${it.title}</div><div class="s">${extra || by(it)}</div></a>`;

const nowCard = (now) => {
  if (!now) return html``;
  const inner = html`${sleeve(now.albumId, now.title, now.image, 128)}<div class="meta"><div class="t">${now.title}</div><div class="s">${by(now)}</div></div><div class="r"><span class="eq"><i></i><i></i><i></i></span>${tr('Now')}</div>`;
  return now.albumId ? html`<a class="row" href="/album/${now.albumId}">${inner}</a>` : html`<div class="row static">${inner}</div>`; // a track not yet in the library has no album page
};

/** A listen of the track that plays right now is already shown as "Now": the list leaves it out until it stops. */
const notNow = (items, now) => (now ? items.filter((p) => !(p.ts >= now.ts - 30 && (now.trackId ? p.trackId === now.trackId : p.title === now.title && p.albumId === now.albumId))) : items);

/** The artist names under a title: each one opens its artist page (a click inside a row link, caught in the click handler). */
const by = (it) => (it.ar?.length ? it.ar.map((r, i) => html`${i ? ', ' : ''}<span class="by" data-artist="${r.id}">${r.title}</span>`) : it.sub || '');

/* ---------- pages ---------- */
/** "Your year" on Home in December: story rings of the year's top artists. */
function wrapCta(y, artists) {
  return html`<button class="wcta" type="button" data-wrap="${y}"><span class="w-rings">${artists.slice(0, 5).map((a, i) => html`<span class="w-ring" style="--i:${i}">${avatar(a.id, a.title, a.image, 128)}</span>`)}</span><span class="w-txt"><b>${tr('Your {y}', { y })}</b><small>${tr('Your year in music is ready')}</small></span><span class="w-go">${ic('next')}</span></button>`;
}

/** Home before the first listen: the two ways to get music in, and grey rows where the lists will be. */
const startStep = (n, to, title, sub) => html`<a class="step" href="/settings" data-to="${to}"><span class="n">${n}</span><span class="tx"><b>${tr(title)}</b><small>${tr(sub)}</small></span>${ic('next')}</a>`;
const steps = () => html`<div id="welcome">${startStep(1, 'keys', 'Connect your music', 'Navidrome, Spotify, Tidal and more')}${startStep(2, 'import', 'Import your history', 'From Last.fm, Spotify and others')}</div>`;
const ghosts = (kind) => html`<div class="ghosts ${kind}" aria-hidden="true">${[60, 44, 52, 32, 40].map((w, i) => html`<div style="opacity:${1 - i * 0.17}"><span>${i + 1}</span><i></i><i style="width:${w}%"></i></div>`)}</div>`;

/** "11:28 · Friday 11 December" above Home; ticks along every minute. */
const clock = () => { const d = new Date(); return `${d.toLocaleTimeString(LOC, TIME)} · ${d.toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' })}`; };
setInterval(() => document.querySelectorAll('[data-clock]').forEach((el) => { el.textContent = clock(); }), 10000);

async function home() {
  const dec = new Date().getMonth() === 11, wy = new Date().getFullYear();
  const [d, heat, nowRes, wAr] = await Promise.all([api('home?period=' + state.period), getHeatmap(), api('now'),
    dec ? api('top?kind=artist&period=year&limit=5') : []]);
  const sentence = d.total === 0 ? html`${tr(d.period === 'all' ? 'Nothing played yet.' : 'Nothing played yet ' + WHEN[d.period].toLowerCase() + '.')}`
    : html`${tr(WHEN[d.period] + ' you listened')} <span class="num cnt" data-count="${d.total}">${fmtNum(d.total)}</span> ${tr(d.total === 1 ? 'time' : 'times')}${d.topArtists[0] ? tr(', mostly to {name}', { name: d.topArtists[0].title }) : ''}.`;
  const now = nowRes.now;
  state.now = now;
  state.recentTs = d.recent[0]?.ts || 0;
  state.recentN = 8; state.recentLimit = 40; // "Load more" raises both; a new visit starts small again
  const first = !now && !d.recent.length && state.me?.authed;
  return { title: tr('Home'), tint: d.topArtists[0]?.image || d.topAlbums[0]?.image, body: html`
    <div class="top2"><div class="col-l">
      <div class="date" data-clock>${clock()}</div>
      <h1 class="lead">${first ? tr('Nothing played yet.') : sentence}</h1>
      <div class="perrow">${seg(PERIODS, state.period, { attr: 'data-per', label: tr('Period') })}${first ? '' : html`<a href="/year" class="yrlink">${tr('Year overview')} ${ic('next')}</a>`}</div>
      ${first ? steps() : html`<div class="stats"><span class="num">${ic('clock')}<b>${hours(d.seconds)}</b> ${tr('listened')}</span>${d.streak ? html`<span class="num">${ic('flame')}<b>${d.streak}</b> ${tr(d.streak === 1 ? 'day in a row' : 'days in a row')}</span>` : ''}${d.bestStreak > d.streak ? html`<span class="num">${ic('trophy')}${tr('record')} <b>${d.bestStreak}</b> ${tr(d.bestStreak === 1 ? 'day' : 'days')}</span>` : ''}</div>`}
      ${dec && wAr.length ? wrapCta(wy, wAr) : ''}
    </div><div class="col-r">
      <h2 class="h2s">${tr('Per day')}</h2><p class="sub muted small">${tr('Last 26 weeks')}</p>
      ${heatmap(heat)}
    </div></div>
    <div class="cols"><div><h2><a class="hl" href="/artists">${tr('Artists')} ${ic('next')}</a></h2>${first ? ghosts('artist') : topList(d.topArtists, 'artist')}</div><div><h2><a class="hl" href="/tracks">${tr('Tracks')} ${ic('next')}</a></h2>${first ? ghosts('track') : topList(d.topTracks, 'track')}</div></div>
    ${d.topAlbums.length ? html`<h2><a class="hl" href="/albums">${tr('Albums')} ${ic('next')}</a></h2><div class="scroll">${d.topAlbums.map((a) => tile(a, 'album', '', true))}</div>` : ''}
    <h2><a class="hl" href="/history">${tr('Recently played')} ${ic('next')}</a></h2>
    <div class="list"><div id="nowslot" data-key="${now ? now.albumId + '|' + now.title : ''}">${nowCard(now)}</div>${runs(notNow(d.recent, now)).slice(0, 8).map((g) => trackRow(g[0], false, g.length))}</div>
    ${runs(notNow(d.recent, now)).length > 8 ? html`<button class="btn ghost more" type="button" id="moreRecent">${tr('Load more')}</button>` : ''}
    ${!now && !d.recent.length ? empty('clock', 'Nothing played yet', 'Your listens show up here as soon as they come in.') : ''}`,
  after() {
    const more = $('#moreRecent');
    more?.addEventListener('click', async () => {
      if (more.disabled) return;
      more.disabled = true;
      const had = $('#nowslot').parentElement.querySelectorAll(':scope > .row').length;
      state.recentN += 10; state.recentLimit += 60;
      try {
        const end = await addFresh($('#nowslot'), true, false);
        const rows = $('#nowslot').parentElement.querySelectorAll(':scope > .row');
        riseIn([...rows].slice(had), 0);
        if (end) more.hidden = true;
      } finally { more.disabled = false; }
    });
  } };
}

const reduced = () => matchMedia('(prefers-reduced-motion:reduce)').matches;
const popIsOpen = (pop) => !pop.hidden && !pop.classList.contains('out');
const popShut = (pop) => {
  if (!popIsOpen(pop)) return;
  if (reduced()) { pop.hidden = true; return; }
  pop.classList.add('out');
  setTimeout(() => { pop.hidden = true; pop.classList.remove('out'); }, 120);
};
const popOpen = (pop) => { pop.classList.remove('out'); pop.hidden = false; };
let menuCtl = null; // closes the open menu on a click outside it; the listeners go away on every page change
let viewObs = [];
const clearObs = () => { viewObs.forEach((o) => o.disconnect()); viewObs = []; };
const menuClear = () => { menuCtl?.abort(); menuCtl = null; };
const menuAbort = () => {
  menuClear(); menuCtl = new AbortController();
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    document.querySelectorAll('.pop').forEach(popShut);
    const openBtn = document.querySelector('.menu [aria-expanded=true]');
    if (openBtn) { openBtn.setAttribute('aria-expanded', 'false'); openBtn.focus({ preventScroll: true }); }
  }, { signal: menuCtl.signal });
  return menuCtl.signal;
};
const SORTS = [['plays', tr('Most played')], ['recent', tr('Recently played')], ['least', tr('Least played')], ['oldest', tr('Not played for longest')], ['new', tr('Newly added')], ['az', 'A–Z']];
const KIND_WORD = { artist: ['artist', 'artists'], album: ['album', 'albums'], track: ['track', 'tracks'] };
const libCell = (it, kind, sort) => {
  const extra = sort === 'recent' || sort === 'oldest' ? ago(it.last) : '';
  if (kind === 'track') return html`<div class="row"><a class="rl" href="/album/${it.albumId}">${sleeve(it.albumId, it.title, it.image, 128)}<div class="meta"><div class="t">${it.title}</div><div class="s">${by(it)}${extra ? ' · ' + extra : ''}</div></div><div class="r num">${it.count}×</div></a></div>`;
  return tile(it, kind, extra);
};

/** Filter or sort in the library: tiles that stay glide to their new place, new ones rise in one after another. */
function swapAnimated(grid, markup) {
  const key = (el) => el.getAttribute?.('href') || el.querySelector?.('a[href]')?.getAttribute('href') || '';
  const calm = matchMedia('(prefers-reduced-motion:reduce)').matches;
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
function riseIn(els, delay = 0) {
  if (matchMedia('(prefers-reduced-motion:reduce)').matches) return;
  let n = 0;
  els.forEach((el) => {
    const r = el.getBoundingClientRect();
    if (r.top > innerHeight + 200 || r.bottom < -200) return; // off screen: nothing to see
    el.animate([{ opacity: 0, transform: 'translateY(12px) scale(.94)' }, { opacity: 1, transform: 'none' }], { duration: 420, delay: delay + Math.min(n++, 14) * 28, easing: 'cubic-bezier(.16,1,.3,1)', fill: 'backwards' });
  });
}

async function libraryPage(kind, title) {
  let sort = ls.get('playtrail-sort-' + kind) || 'plays';
  if (!SORTS.some(([k]) => k === sort)) sort = 'plays';
  const [d, c] = await Promise.all([api(`${kind}s?limit=60&sort=${sort}`), api('counts')]);
  const box = kind === 'track' ? 'list' : 'tiles';
  return { title, body: html`<h1 class="ttl">${title}</h1><p class="muted" style="margin:6px 0 20px">${tr('{n} in your library', { n: plural(c[kind + 's'], ...KIND_WORD[kind]) })}</p>
    ${seg([['artist', tr('Artists'), '/artists'], ['album', tr('Albums'), '/albums'], ['track', tr('Tracks'), '/tracks']], kind, { cls: 'libseg', label: tr('Library') })}
    <div class="inline lbar" style="margin-bottom:24px"><input class="field" id="filter" placeholder="${tr('Filter by name')}" aria-label="${tr('Filter by name')}">
    <div class="menu" id="sortmenu"><button class="btn ghost" id="sortbtn" type="button" aria-haspopup="menu" aria-expanded="false"><span>${SORTS.find(([k]) => k === sort)[1]}</span>${ic('down')}</button>
      <div class="pop" role="menu" hidden>${SORTS.map(([k, l]) => html`<button type="button" role="menuitemradio" data-sort="${k}" aria-checked="${String(k === sort)}">${l}</button>`)}</div></div></div>
    <div class="${box}" id="tiles" data-kind="${kind}">${d.length ? d.map((it) => libCell(it, kind, sort)) : empty('ear', 'Nothing in your library yet', 'Connect a player or import your history in Settings.')}</div>
    ${d.length === 60 ? html`<button class="btn ghost more" type="button" id="more">${tr('Load more')}</button>` : ''}`,
  after() {
    let offset = 60, q = '', t, seq = 0, busy = false;
    const grid = $('#tiles'), more = $('#more');
    const load = async (reset) => {
      const mine = ++seq; // a slow earlier answer must not overwrite a newer one
      const rows = await api(`${kind}s?limit=60&offset=${reset ? 0 : offset}&sort=${sort}&q=${encodeURIComponent(q)}`);
      if (mine !== seq) return;
      const h = rows.map((it) => libCell(it, kind, sort).__raw).join('') || (reset ? empty('search', 'Nothing found', 'Try another name or filter.').__raw : '');
      if (reset) { swapAnimated(grid, h); offset = 60; } else { grid.insertAdjacentHTML('beforeend', h); offset += 60; }
      if (more) more.hidden = rows.length < 60;
      reveal(grid);
    };
    const loadMore = async () => {
      if (busy || more.hidden) return;
      busy = true;
      try { await load(false); } catch { /* the next scroll or click tries again */ } finally { busy = false; }
    };
    more?.addEventListener('click', loadMore);
    if (more && 'IntersectionObserver' in window) {
      const obs = new IntersectionObserver(([e]) => { if (e.isIntersecting) loadMore(); }, { rootMargin: '600px' });
      obs.observe(more);
      viewObs.push(obs); // keeps loading by itself and cleans up on a page change
    }
    $('#filter').addEventListener('input', (e) => { clearTimeout(t); t = setTimeout(() => { q = e.target.value; load(true).catch(() => {}); }, 200); });
    const menu = $('#sortmenu'), pop = menu.querySelector('.pop'), btn = $('#sortbtn');
    const shut = () => { popShut(pop); btn.setAttribute('aria-expanded', 'false'); };
    btn.addEventListener('click', (e) => { e.stopPropagation(); if (popIsOpen(pop)) shut(); else { popOpen(pop); btn.setAttribute('aria-expanded', 'true'); } });
    document.addEventListener('click', shut, { signal: menuAbort() });
    pop.addEventListener('click', (e) => {
      const b = e.target.closest('[data-sort]'); if (!b) return;
      sort = b.dataset.sort; ls.set('playtrail-sort-' + kind, sort);
      pop.querySelectorAll('[data-sort]').forEach((x) => x.setAttribute('aria-checked', String(x === b)));
      btn.querySelector('span').textContent = b.textContent; shut(); load(true).catch(() => {});
    });
  } };
}

const ymd = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const step = (day, n) => ymd(new Date(new Date(day + 'T12:00:00').getTime() + n * 864e5));
const dayText = (day) => new Date(day + 'T12:00:00').toLocaleDateString(LOC, { weekday: 'short', day: 'numeric', month: 'long' });
const jumpBar = (day) => html`<div class="inline jump" style="margin:14px 0 6px">
  ${day ? html`<a class="btn ghost sq" href="/history/${step(day, -1)}" aria-label="${tr('Previous day')}">${ic('back')}</a>` : ''}
  <div class="menu" id="calmenu"><button class="btn ghost" id="calbtn" type="button" aria-haspopup="dialog" aria-expanded="false"><span>${day ? dayText(day) : tr('Go to a day')}</span>${ic('down')}</button>
    <div class="pop cal" role="dialog" aria-label="${tr('Choose a day')}" hidden></div></div>
  ${day && day < ymd(new Date()) ? html`<a class="btn ghost sq" href="/history/${step(day, 1)}" aria-label="${tr('Next day')}">${ic('next')}</a>` : ''}
  ${day ? html`<a class="btn ghost" href="/history">${tr('All')}</a>` : ''}</div>`;

/** Calendar in the menu: month back and forward, the future is disabled. */
function calHook(day) {
  const menu = $('#calmenu'), pop = menu.querySelector('.pop'), btn = $('#calbtn');
  const today = ymd(new Date());
  let [y, m] = (day || today).split('-').map(Number); m -= 1;
  let pick = false; // true: choosing a month or year instead of a day
  const hd = (label, nextOff) => `<div class="calh"><button type="button" data-m="-1" aria-label="${tr('Previous')}">${ic('back').__raw}</button><button type="button" class="calt cap" data-pick>${label}</button><button type="button" data-m="1" aria-label="${tr('Next')}"${nextOff ? ' disabled' : ''}>${ic('next').__raw}</button></div>`;
  const draw = () => {
    if (pick) {
      const now = new Date(), cur = ymd(now).slice(0, 7);
      const months = MONTHS.map((n, i) => { const k = `${y}-${String(i + 1).padStart(2, '0')}`; return `<button type="button" data-mo="${i}"${k > cur ? ' disabled' : ''}${k === (day || '').slice(0, 7) ? ' class="sel"' : k === cur ? ' class="td"' : ''}>${n}</button>`; }).join('');
      pop.innerHTML = `<div class="calh"><button type="button" data-y="-1" aria-label="${tr('Previous year')}">${ic('back').__raw}</button><b>${y}</b><button type="button" data-y="1" aria-label="${tr('Next year')}"${y >= now.getFullYear() ? ' disabled' : ''}>${ic('next').__raw}</button></div><div class="calm">${months}</div>`;
      return;
    }
    const first = new Date(y, m, 1), lead = (first.getDay() + W0) % 7, n = new Date(y, m + 1, 0).getDate();
    const title = first.toLocaleDateString(LOC, { month: 'long', year: 'numeric' });
    const cells = Array.from({ length: lead }, () => '<i></i>').concat(Array.from({ length: n }, (_, i) => {
      const d = ymd(new Date(y, m, i + 1));
      return `<button type="button" data-d="${d}"${d > today ? ' disabled' : ''}${d === day ? ' class="sel"' : d === today ? ' class="td"' : ''}>${i + 1}</button>`;
    }));
    pop.innerHTML = hd(title, ymd(new Date(y, m + 1, 1)) > today) + `<div class="calg">${WD.map((x) => `<span>${x}</span>`).join('')}${cells.join('')}</div>`;
  };
  const shut = () => { const inside = pop.contains(document.activeElement); popShut(pop); btn.setAttribute('aria-expanded', 'false'); if (inside) btn.focus({ preventScroll: true }); };
  btn.addEventListener('click', (e) => { e.stopPropagation(); if (popIsOpen(pop)) { shut(); return; } pick = false; draw(); popOpen(pop); btn.setAttribute('aria-expanded', 'true'); (pop.querySelector('.sel,.td') || pop.querySelector('button:not(:disabled)'))?.focus({ preventScroll: true }); }); // focus goes into the calendar
  document.addEventListener('click', (e) => { if (!pop.contains(e.target)) shut(); }, { signal: menuAbort() });
  pop.addEventListener('click', (e) => {
    e.stopPropagation();
    const mv = e.target.closest('[data-m]'), d = e.target.closest('[data-d]'), yr = e.target.closest('[data-y]'), mo = e.target.closest('[data-mo]');
    if (e.target.closest('[data-pick]')) { pick = true; draw(); return; }
    if (yr && !yr.disabled) { y += Number(yr.dataset.y); draw(); return; }
    if (mo && !mo.disabled) { m = Number(mo.dataset.mo); pick = false; draw(); return; }
    if (mv && !mv.disabled) { const t = new Date(y, m + Number(mv.dataset.m), 1); y = t.getFullYear(); m = t.getMonth(); draw(); }
    if (d && !d.disabled) { shut(); navigate('/history/' + d.dataset.d); }
  });
}

function bindDelete(box, onGone) {
  if (!state.me?.authed) return;
  box.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-del]'); if (!b || b.disabled) return;
    e.preventDefault(); e.stopPropagation();
    const row = b.closest('.row'), run = row.closest('.run');
    if (!(await confirmModal(tr('Remove "{title}" at {time} from your history? This can\'t be undone.', { title: (run || row).querySelector('.t').textContent, time: row.querySelector('.time').textContent }), { okLabel: tr('Delete'), danger: true }))) return;
    b.disabled = true; // two quick clicks must not delete twice
    try { await api('listens/' + b.dataset.del, { method: 'DELETE' }); dropHeatCache(); goneRow(run && run.querySelectorAll('.sub:not(.leaving)').length === 1 ? run : row, () => { if (run?.isConnected) refreshRun(run); onGone(); }); }
    catch (err) { b.disabled = false; if (!(err instanceof AuthError)) toast(err.message); } // an expired login already opened the login screen
  });
}

async function historyDay(day) {
  const [y, m, d] = day.split('-').map(Number);
  const start = new Date(y, m - 1, d).getTime() / 1000, end = new Date(y, m - 1, d + 1).getTime() / 1000;
  const items = []; let ts = end, track = 0;
  for (let i = 0; i < 10; i++) { // a day rarely has more than a few hundred listens
    const r = await api(`history?limit=200&ts=${ts}&track=${track}`);
    const part = r.items.filter((p) => p.ts >= start); items.push(...part);
    if (part.length < r.items.length || r.items.length < 200) break;
    ({ ts, trackId: track } = r.items[r.items.length - 1]);
  }
  const label = new Date(y, m - 1, d).toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  return { title: label, back: ['/history', tr('History')], body: html`<h1 class="ttl cap">${label}</h1>
    <p class="muted" id="cnt" style="margin:6px 0 0">${items.length ? plural(items.length, 'listen', 'listens') : tr('Nothing played')}</p>${jumpBar(day)}
    <div id="hist" class="${items.length ? 'st' : ''}">${items.length ? html`<div class="list card">${runs(items).map(histRow)}</div>` : empty('clock', 'Nothing played on this day', 'Choose another day.')}</div>`,
  after() {
    calHook(day); reveal($('#hist')); bindRuns($('#hist'));
    bindDelete($('#hist'), () => { // the counter follows, and the last line leaves the empty-day message, not an empty card
      const left = $('#hist').querySelectorAll('[data-del]').length;
      $('#cnt').textContent = left ? plural(left, 'listen', 'listens') : tr('Nothing played');
      if (!left) $('#hist').innerHTML = empty('clock', 'Nothing played on this day', 'Choose another day.').__raw;
    });
  } };
}

async function historyPage(day) {
  if (day) return historyDay(day);
  const first = await api('history?limit=60');
  return { title: tr('History'), body: html`<h1 class="ttl">${tr('History')}</h1><p class="muted" id="cnt" style="margin:6px 0 0">${plural(first.total, 'listen', 'listens')}</p>${jumpBar('')}<div id="hist" class="${first.items.length ? 'st' : ''}">${first.items.length ? '' : empty('clock', 'Nothing played yet', 'Your listens show up here as soon as they come in.')}</div>
    ${first.items.length === 60 ? html`<button class="btn ghost more" type="button" id="more">${tr('Load more')}</button>` : ''}`,
  after() {
    calHook('');
    const box = $('#hist'); let last = '', cursor = null, list = null;
    let tail = null; // last group on screen: a repeat can run over the page edge
    const add = (items) => {
      for (let g of runs(items)) {
        const d = dayLabel(g[0].ts);
        if (d !== last) {
          last = d; tail = null;
          const sec = document.createElement('section'); sec.className = 'dayg';
          sec.innerHTML = html`<a class="dayh" href="/history/${ymd(new Date(g[0].ts * 1000))}"><b>${d}</b>${ic('next')}</a><div class="list card"></div>`.__raw;
          box.append(sec); list = sec.querySelector('.card');
        }
        if (tail && tail.g[0].trackId === g[0].trackId && tail.el.isConnected) {
          // lines deleted meanwhile must not come back when the group is rebuilt
          const kept = state.me?.authed ? tail.g.filter((p) => tail.el.querySelector(`[data-del="${p.trackId}/${p.ts}"]:not(.leaving *)`)) : tail.g;
          g = [...kept, ...g]; tail.el.remove();
        }
        list.insertAdjacentHTML('beforeend', histRow(g).__raw);
        tail = { g, el: list.lastElementChild };
      }
      if (items.length) cursor = items[items.length - 1];
      reveal(box);
    };
    add(first.items);
    riseIn(box.querySelectorAll('.dayh, .list > *'), 80);
    let total = first.total, loading = false;
    bindRuns(box);
    bindDelete(box, () => {
      $('#cnt').textContent = plural(--total, 'listen', 'listens');
      if (!box.querySelector('.row') && $('#more')?.hidden !== false) box.innerHTML = empty('clock', 'Nothing played yet', 'Your listens show up here as soon as they come in.').__raw;
    });
    const more = $('#more');
    more?.addEventListener('click', async () => {
      if (loading) return; // a double click would fetch the same page twice
      loading = true; more.disabled = true;
      try {
        const d = await api(`history?limit=60&ts=${cursor.ts}&track=${cursor.trackId}`);
        add(d.items); if (d.items.length < 60) more.hidden = true;
      } catch { /* the button stays; try again */ } finally { loading = false; more.disabled = false; }
    });
  } };
}

/** The row slides away and the rest closes up smoothly. */
function goneRow(row, after) {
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
const HEAT = ['--heat0', '--heat1', '--heat2', '--heat3', '--heat4', '--heat5', '--heat6'];
function heatmap(heat) {
  const first = new Date(heat.from + 'T12:00:00');
  const offset = (first.getDay() + W0) % 7; // the grid starts on the chosen first day
  const cells = [...Array(offset).fill(null), ...heat.counts];
  while (cells.length % 7) cells.push(null);
  const cols = cells.length / 7, mx = Math.max(...heat.counts, 1);
  const dayAt = (i) => { const d = new Date(first); d.setDate(d.getDate() + i - offset); return d; };
  const cell = (n, i) => { if (n === null) return '<i style="visibility:hidden"></i>';
    const d = dayAt(i), tipText = `${d.toLocaleDateString(LOC, { weekday: 'short', day: 'numeric', month: 'long' })}: ${plural(n, 'listen', 'listens')}`;
    const aria = `${d.toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' })}: ${plural(n, 'listen', 'listens')}`;
    return `<button type="button" tabindex="${i === offset + heat.counts.length - 1 ? 0 : -1}" data-day="${ymd(d)}" style="background:var(${HEAT[n === 0 ? 0 : Math.min(6, 1 + Math.floor(Math.sqrt(n / mx) * 5.999))]})" aria-label="${esc(aria)}" data-tip="${esc(tipText)}"></button>`; };
  let prev = -1, lastCol = -9; // month name above the first week of each month, never two names touching
  const months = Array.from({ length: cols }, (_, c) => { const d = dayAt(Math.max(c * 7, offset)); const m = d.getMonth(); const t = m !== prev && c < cols - 1 && c - lastCol >= 2 ? (lastCol = c, `<span style="grid-column:${c + 1}">${esc(d.toLocaleDateString(LOC, { month: 'short' }))}</span>`) : ''; prev = m; return t; }).join('');
  return html`<div class="heatw"><div></div><div class="heatm" style="grid-template-columns:repeat(${cols},minmax(0,1fr))" aria-hidden="true">${raw(months)}</div>
    <div class="heatd" aria-hidden="true"><span>${WD[0]}</span><span></span><span>${WD[2]}</span><span></span><span>${WD[4]}</span><span></span><span>${WD[6]}</span></div>
    <div class="heat" style="grid-template-columns:repeat(${cols},minmax(0,1fr))">${raw(cells.map(cell).join(''))}</div></div>
    <div class="legend" aria-hidden="true">${tr('Less')} ${raw(HEAT.map((h) => `<i style="background:var(${h})"></i>`).join(''))} ${tr('More')}</div>`;
}
async function chartsPage() {
  const [rows, heat] = await Promise.all([api(`top?kind=${state.tab}&period=${state.period}&limit=15`), getHeatmap()]);
  return { title: tr('Charts'), body: html`<h1 class="ttl">${tr('Charts')}</h1>
    <div class="tabs">${seg(PERIODS, state.period, { attr: 'data-per', label: tr('Period') })}${seg([['artist', tr('Artists')], ['track', tr('Tracks')], ['album', tr('Albums')]], state.tab, { attr: 'data-tab', label: tr('Category') })}</div>
    <div class="${rows.length ? 'st' : ''}" style="margin-top:12px">${topList(rows, state.tab === 'artist' ? 'artist' : state.tab)}</div>
    <h2>${tr('Activity')}</h2><p class="sub muted small">${tr('Last 26 weeks, each square is one day')}</p>
    ${heatmap(heat)}` };
}

const facts = (rows) => html`<div class="facts num">${rows.map(([v, l]) => html`<div><b>${v}</b><span>${tr(l)}</span></div>`)}</div>`;

const editHooks = { refresh: () => render(location.pathname, scrollY, false, 0, { quiet: true }), go: (p) => navigate(p) };

async function artistPage(id) {
  const [a, m, ed] = await Promise.all([api('artist/' + id), api('monthly?artist=' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.name, tint: a.image, back: ['/artists', tr('Artists')], body: html`
    ${a.image ? html`<div class="banner ar" aria-hidden="true">${raw(imgTag(a.image, 1000))}</div>` : ''}
    <div class="hero">${avatar(a.id, a.name, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(34px,6vw,56px)">${a.name}</h1>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.albums.length), a.albums.length === 1 ? 'album' : 'albums'], [a.first ? fmtDate(a.first) : '-', 'first listen'], [a.last ? ago(a.last) : '-', 'last listen']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('artist', a) : ''}
    <h2>${tr('Per month')}</h2>${bars(m.counts, monthLabelAt(m.from), { wide: true })}
    <h2>${tr('Top tracks')}</h2>${topList(a.tracks, 'track')}
    <h2>${tr('Albums')}</h2><div class="scroll">${a.albums.map((x) => tile(x, 'album'))}</div>`,
  after: () => ed?.bindEdit('artist', a, editHooks) };
}

const trackLine = (t, n) => html`<div class="row trk" style="min-height:52px;cursor:default"><span class="rk num">${n}</span><div class="meta"><div class="t">${t.title}</div></div><div class="r num">${t.count}×</div><div class="r num" style="width:44px">${dur(t.dur)}</div></div>`;
/** Tracks of an album; multi-disc albums (layout from MusicBrainz) get a heading per disc and number from 1 on each disc. */
function discList(a) {
  if (!a.discs?.length) return html`<div class="list">${a.tracks.map((t) => trackLine(t, t.n))}</div>`;
  const byId = new Map(a.tracks.map((t) => [t.id, t]));
  return html`${a.discs.map((d) => html`<h3 class="disc">${d.n ? `${tr('Disc')} ${d.n}${d.title ? ` · ${d.title}` : ''}` : tr('Other')}</h3><div class="list">${d.ids.map((id) => byId.get(id)).filter(Boolean).map((t, i) => trackLine(t, i + 1))}</div>`)}`;
}

async function albumPage(id) {
  const [a, ed] = await Promise.all([api('album/' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.title, tint: a.image, back: ['/albums', tr('Albums')], body: html`
    ${a.image ? html`<div class="banner" aria-hidden="true">${raw(imgTag(a.image, 1000))}</div>` : ''}
    <div class="hero">${sleeve(a.id, a.title, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(32px,5.5vw,52px)">${a.title}</h1>
      <div style="margin-top:6px">${a.artists.map((x, i) => html`${i ? ', ' : ''}<a href="/artist/${x.id}" class="muted" style="font-size:20px;font-weight:600">${x.title}</a>`)}</div>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.tracks.length), a.tracks.length === 1 ? 'track' : 'tracks'], [a.last ? ago(a.last) : '-', 'last played']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('album', a) : ''}
    <h2>${tr('Tracks')}</h2>${discList(a)}`,
  after: () => ed?.bindEdit('album', a, editHooks) };
}

const MONTHS = Array.from({ length: 12 }, (_, i) => new Date(2000, i, 1).toLocaleDateString(LOC, { month: 'short' }).replace('.', ''));
const W0 = WEEK === 'sun' ? 7 : 6; // getDay() + W0, mod 7: how far a day is from the start of the week
const WD = Array.from({ length: 7 }, (_, i) => new Date(2024, 0, (WEEK === 'sun' ? 0 : 1) + i).toLocaleDateString(LOC, { weekday: 'short' }).replace('.', '').slice(0, 2)); // 1 Jan 2024 was a Monday
/** The year in numbers: records and comparisons from the same data Wrapped uses. */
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
function dayPart(hours) {
  const parts = [['night', 0], ['morning', 6], ['afternoon', 12], ['evening', 18]].map(([k, h]) => [k, hours.slice(h, h + 6).reduce((a, b) => a + b, 0)]);
  const say = { night: tr('Mostly in the night'), morning: tr('Mostly in the morning'), afternoon: tr('Mostly in the afternoon'), evening: tr('Mostly in the evening') };
  return say[parts.sort((a, b) => b[1] - a[1])[0][0]];
}
/** Which apps played the year, with their share. */
function yearApps(apps) {
  const sum = apps.reduce((a, x) => a + x.count, 0) || 1;
  return html`<div class="list">${apps.slice(0, 5).map((a) => { const pct = Math.round(a.count * 100 / sum); return html`<div class="row static yapp"><div class="meta">${appTag(a.name, 'both', false)}<div class="yapp-bar"><i style="width:${pct}%"></i></div></div><div class="r num">${pct}%</div></div>`; })}</div>`;
}

async function yearPage(y) {
  const d = await api('year' + (y ? '?y=' + y : ''));
  const [w, p] = d.total ? await Promise.all([api('wrapped?y=' + d.year).catch(() => null), d.years.includes(d.year - 1) ? api('year?y=' + (d.year - 1)).catch(() => null) : null]) : [];
  if (!d.total) return { title: tr('Year overview'), body: html`<h1 class="ttl">${tr('Year overview')}</h1>${d.years?.length ? seg(d.years.map((x) => [String(x), String(x)]), String(d.year), { attr: 'data-year', label: tr('Year') }) : ''}${empty('ear', tr('Nothing played in {y} yet', { y: d.year }), 'Choose another year, or come back later.')}`, after: () => yearNav(d) };
  const best = d.months.indexOf(Math.max(...d.months));
  const play = (p) => p ? html`<a class="row" href="/album/${p.albumId}">${sleeve(p.albumId, p.title, p.image, 128)}<div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r">${fmtDate(p.ts)}</div></a>` : '';
  return { title: `${tr('Year overview')} ${d.year}`, tint: d.albums[0]?.image, body: html`
    <div class="date">${tr('Year overview')}</div><h1 class="lead">${d.year}: <span class="num cnt" data-count="${d.total}">${fmtNum(d.total)}</span> ${tr(d.total === 1 ? 'listen' : 'listens')}.</h1>
    ${seg(d.years.map((x) => [String(x), String(x)]), String(d.year), { attr: 'data-year', label: tr('Year') })}
    <div class="stats"><span class="num"><b>${hours(d.seconds)}</b> ${tr('listened')}</span><span class="num"><b>${fmtNum(d.activeDays)}</b> ${tr(d.activeDays === 1 ? 'active day' : 'active days')}</span><span class="num">${tr('busiest month')} <b>${MONTHS[best]}</b> (${fmtNum(d.months[best])}×)</span></div>
    ${w ? yearCards(d, w, p?.total) : ''}
    <h2>${tr('Per month')}</h2>${bars(d.months, (i) => MONTHS[i], { wide: true, lastLabel: MONTHS[11], hi: best })}
    ${w?.hours?.some(Boolean) ? html`<h2>${tr('Time of day')}</h2><p class="sub muted small">${dayPart(w.hours)}</p>${bars(w.hours, hourLabel, { hi: w.hours.indexOf(Math.max(...w.hours)) })}` : ''}
    <div class="cols"><div><h2>${tr('Top artists')}</h2>${topList(d.artists, 'artist')}</div><div><h2>${tr('Top tracks')}</h2>${topList(d.tracks, 'track')}</div></div>
    <h2>${tr('Top albums')}</h2><div class="scroll">${d.albums.map((a) => tile(a, 'album'))}</div>
    ${w?.apps?.length ? html`<h2>${tr('Where you listened')}</h2>${yearApps(w.apps)}` : ''}
    ${d.summer[0] ? html`<h2>${tr('Summer hit')}</h2>${topList(d.summer, 'track')}` : ''}
    ${d.discoveries.length ? html`<h2>${tr('Discovered in {y}', { y: d.year })}</h2><p class="sub muted small">${plural(d.discoveryCount, 'new artist', 'new artists')}</p>${topList(d.discoveries, 'artist')}` : ''}
    <h2>${tr('First and last listen')}</h2><div class="list">${play(d.firstPlay?.[0])}${d.lastPlay?.[0] && d.lastPlay[0].ts !== d.firstPlay?.[0]?.ts ? play(d.lastPlay[0]) : ''}</div>`,
  after: () => yearNav(d) };
}

function yearNav(d) {
  view.querySelector('[data-year]')?.parentElement.addEventListener('click', (e) => {
    const b = e.target.closest('[data-year]'); if (!b || Number(b.dataset.year) === d.year) return;
    e.stopPropagation();
    segPrev = segs(view).map(measure);
    const path = '/year/' + b.dataset.year;
    scrollAt.set(location.pathname, scrollY); history.pushState({ i: ++hIdx }, '', path);
    anim.charts = false; // the page slides sideways; growing bars would fight that
    render(path, scrollY, false, Number(b.dataset.year) < d.year ? -1 : 1, { quiet: true }).finally(() => { anim.charts = true; }); // older year: slides from left to right
  });
}

/* ---------- router ---------- */
const ROUTES = [
  [/^\/$/, home], [/^\/artists$/, () => libraryPage('artist', tr('Artists'))], [/^\/albums$/, () => libraryPage('album', tr('Albums'))],
  [/^\/tracks$/, () => libraryPage('track', tr('Tracks'))], [/^\/history(?:\/(\d{4}-\d{2}-\d{2}))?$/, (m) => historyPage(m[1])], [/^\/charts$/, chartsPage],
  [/^\/settings$/, async () => (await import('./settings.js')).settingsPage()], [/^\/year(?:\/(\d{4}))?$/, (m) => yearPage(m[1])],
  [/^\/artist\/(\d+)$/, (m) => artistPage(m[1])], [/^\/album\/(\d+)$/, (m) => albumPage(m[1])],
];

function reveal(root) {
  root.querySelectorAll('img').forEach((i) => { if (i.complete && i.naturalWidth) i.classList.add('on', 'i'); });
}
document.addEventListener('load', (e) => { if (e.target.tagName === 'IMG') e.target.classList.add('on'); }, true);
document.addEventListener('error', (e) => { if (e.target.tagName === 'IMG') { e.target.closest('.sl,.av')?.classList.remove('has-img'); e.target.remove(); } }, true); // keep the generated artwork

function chrome(path, title) {
  const cur = path.startsWith('/artist/') ? '/artists' : path.startsWith('/album/') ? '/albums' : path.startsWith('/history') ? '/history' : path.startsWith('/year') ? '/charts' : path;
  const nav = $('#nav'), from = measure(nav); // the thumb glides from the old page to the new one, like Day/Week/Month
  nav.innerHTML = '<i class="thumb" aria-hidden="true"></i>' + NAV.map(([, l, h]) => `<a href="${h}" class="${h === cur ? 'on' : ''}"${h === cur ? ' aria-current="page"' : ''}>${l}</a>`).join('');
  place(nav, 'nav', from?.width ? from : null);
  const tab = cur === '/albums' || cur === '/tracks' ? '/artists' : cur; // Library = artists, albums and tracks
  $('#tabbar').innerHTML = TABS.map(([i, l, h]) => h === '#search'
    ? `<button type="button" data-pal>${ic(i).__raw}${l}</button>`
    : `<a href="${h}" class="${h === tab ? 'on' : ''}"${h === tab ? ' aria-current="page"' : ''}>${ic(i).__raw}${l}</a>`).join('');
  const authed = Boolean(state.me?.authed);
  $('#cog').hidden = !authed;
  if ($('#loginbtn')) $('#loginbtn').hidden = authed;
  $('#cog').classList.toggle('on', path === '/settings');
  if (path === '/settings') $('#cog').setAttribute('aria-current', 'page');
  else $('#cog').removeAttribute('aria-current');
  document.title = path === '/' ? 'Playtrail' : `${title} · Playtrail`;
}

let navToken = 0;
let shown = location.pathname; // the page on screen: going back flies its cover into the tile that led to it
let segPrev = null;
/** opts.quiet: stay on the current page while loading (no skeleton); opts.morph: the cover element that grows into the detail page. */
let tinted; // the picture the page colour comes from
async function render(path, scroll = 0, enter = true, dir = 0, opts = {}) {
  const token = ++navToken;
  const prevThumbs = segPrev; segPrev = null; // belongs to this render only; a render that gets overtaken must not leave it behind
  const hit = ROUTES.map(([re, fn]) => [path.match(re), fn]).find(([m]) => m);
  let page;
  const wait = opts.quiet || opts.morph ? 0 : setTimeout(() => { if (token === navToken) view.innerHTML = skeleton(path).__raw; }, 180); // only for slow pages
  try {
    page = hit ? await hit[1](hit[0]) : { title: tr('Not found'), body: html`<h1 class="ttl">${tr('Not found')}</h1><p class="muted">${tr('This page does not exist.')} <a href="/" style="text-decoration:underline">${tr('Back to home')}</a></p>` };
  } catch (e) {
    clearTimeout(wait);
    if (e instanceof AuthError) return; // the login screen is already open (see onAuth)
    page = { title: tr('Error'), body: html`<h1 class="ttl">${tr('Something went wrong')}</h1><p class="muted">${e.message}</p><button class="btn" type="button" id="retryBtn" style="margin-top:14px">${tr('Try again')}</button>`, after: () => $('#retryBtn').addEventListener('click', () => render(path)) };
  }
  clearTimeout(wait);
  if (token !== navToken) return;
  menuClear(); clearObs(); // listeners & observers of the previous page
  const hero = () => view.querySelector(opts.name ? '.hero h1' : '.hero .sl, .hero .av'); // opts.name: an artist name grows into the title
  const commit = () => {
    shown = path; titles.set(path, page.title);
    const prev = cameFrom.get(path), back = page.back && prev && prev !== path ? [prev, titles.get(prev) || page.back[1]] : page.back;
    document.querySelectorAll('#app > .top, #app > .tabbar').forEach((el) => { el.inert = false; }); // the edit window may have been left open
    view.innerHTML = (back ? html`<a class="back" href="${back[0]}" data-back>${ic('back')}${back[1]}</a>`.__raw : '') + page.body.__raw;
    chrome(path, page.title);
    reveal(view);
    segs(view).forEach((g, k) => place(g, k, prevThumbs?.[k]));
    rails();
    view.classList.remove('enter', 'slide', 'm', 'nm');
    if (opts.name && !opts.back) view.classList.add('nm'); // the photo scales in while the name flies to the title
    if (dir) { view.style.setProperty('--dx', dir * 56 + 'px'); void view.offsetWidth; view.classList.add('slide'); }
    else if (enter) { void view.offsetWidth; view.classList.add('enter'); if (opts.morph) view.classList.add('m'); } // 'm': the hero must not fade in while the cover flies to it
    page.after?.();
    if (enter || dir) { countUp(view); stagger(view); }
    window.scrollTo(0, scroll);
    if (enter) {
      const h1 = view.querySelector('h1');
      if (h1 && !$('#scrim').classList.contains('open')) { h1.tabIndex = -1; h1.focus({ preventScroll: true }); }
      announce(path === '/' ? tr('Home page') : page.title);
    }
    if (page.tint !== tinted) { tinted = page.tint; document.body.classList.remove('tinted'); document.body.style.removeProperty('--tint-target'); } // never the colour of the page before
    tintOf(page.tint).then((c) => { if (c && token === navToken) { document.body.style.setProperty('--tint-target', c); document.body.classList.add('tinted'); } });
  };
  // forward: the tile's cover grows into the hero. back (opts.back = the page we leave): the hero shrinks into that tile.
  const from = opts.morph || (opts.back && hero());
  const landing = () => (opts.back ? (opts.name ? nameIn : coverIn)(opts.back, path) : hero());
  if (from && document.startViewTransition && !reduced()) { // the data is in already, so the old page stays until the swap
    const big = !opts.back && page.tint && new Image();
    if (big) { big.src = `/img/${encodeURIComponent(page.tint)}/640`; await Promise.race([big.decode().catch(() => {}), new Promise((r) => setTimeout(r, 250))]); if (token !== navToken) return; } // the sharp cover is ready when it lands
    document.querySelectorAll('[style*="view-transition-name"]').forEach((x) => x.style.removeProperty('view-transition-name')); // a quick second click left one behind
    from.style.viewTransitionName = 'hero';
    const vt = document.startViewTransition(() => { from.style.viewTransitionName = ''; commit(); const h = landing(); if (h) h.style.viewTransitionName = 'hero'; });
    await vt.finished.catch(() => {});
    if (token === navToken) landing()?.style.removeProperty('view-transition-name');
  } else commit();
}

/** Drag a row with the mouse: it coasts to a stop and stretches at the edges. Touch already scrolls well by itself. */
let railCtl = null; // cleans up the window listeners of the previous page
function dragRail(sc, signal) {
  let down = null, ov = 0, ctl = null, moved = false;
  const setOv = (x) => { ov = x; sc.style.setProperty('--ov', x + 'px'); };
  sc.addEventListener('dragstart', (e) => e.preventDefault());
  sc.addEventListener('pointerdown', (e) => {
    if (e.pointerType !== 'mouse' || e.button !== 0) return;
    ctl?.stop();
    down = { x: e.clientX, left: sc.scrollLeft, hist: [[performance.now(), e.clientX]], id: e.pointerId }; moved = false;
  });
  sc.addEventListener('pointermove', (e) => {
    if (!down) return;
    if (!(e.buttons & 1)) { end(); return; } // button released outside the window or without a pointerup
    const dx = e.clientX - down.x;
    if (!moved && Math.abs(dx) < 5) return;
    if (!moved) { moved = true; sc.classList.add('drag'); sc.setPointerCapture(down.id); } // a plain click leaves the fade alone
    down.hist.push([performance.now(), e.clientX]); if (down.hist.length > 6) down.hist.shift();
    const max = sc.scrollWidth - sc.clientWidth, want = down.left - dx;
    sc.scrollLeft = Math.max(0, Math.min(max, want));
    setOv(want < 0 ? rubberband(-want, sc.clientWidth) : want > max ? -rubberband(want - max, sc.clientWidth) : 0);
  });
  const end = () => {
    if (!down) return;
    const h = down.hist, a = h[0], b = h[h.length - 1], dt = (b[0] - a[0]) / 1000 || 1;
    const vel = moved && performance.now() - b[0] < 80 ? (b[1] - a[1]) / dt : 0; // px/s of the mouse; held still before release = no throw
    down = null;
    const max = sc.scrollWidth - sc.clientWidth;
    if (ov !== 0) ctl = spring({ from: ov, to: 0, velocity: 0, response: 0.4, damping: 0.9, onUpdate: setOv, onDone: () => sc.classList.remove('drag') });
    else if (moved) {
      const t = sc.querySelectorAll('.tile'), pitch = t[1] ? t[1].offsetLeft - t[0].offsetLeft : 0;
      const raw = sc.scrollLeft - project(vel), to = Math.max(0, Math.min(max, pitch ? Math.round(raw / pitch) * pitch : raw)); // lands on a cover, so snap has nothing left to do
      ctl = spring({ from: sc.scrollLeft, to, velocity: -vel, response: 0.55, damping: 1, onUpdate: (x) => { sc.scrollLeft = x; }, onDone: () => sc.classList.remove('drag') });
    } else sc.classList.remove('drag');
  };
  sc.addEventListener('pointerup', end); sc.addEventListener('pointercancel', end); sc.addEventListener('lostpointercapture', end);
  addEventListener('pointerup', end, { signal }); addEventListener('blur', end, { signal });
  sc.addEventListener('click', (e) => { if (moved) { e.preventDefault(); e.stopPropagation(); moved = false; } }, true);
}

/** Horizontal rows (albums): arrows left and right for people without a trackpad. */
function rails() {
  railCtl?.abort(); railCtl = new AbortController();
  view.querySelectorAll('.scroll').forEach((sc) => {
    const inner = document.createElement('div'); inner.className = 'scroll-in'; inner.append(...sc.childNodes); sc.append(inner); // one layer moves instead of every tile separately
    const wrap = document.createElement('div'); wrap.className = 'rail';
    sc.replaceWith(wrap); wrap.append(sc);
    const mk = (dir) => { const b = document.createElement('button'); b.type = 'button'; b.className = 'rail-b ' + (dir < 0 ? 'l' : 'r'); b.setAttribute('aria-label', tr(dir < 0 ? 'Previous' : 'Next')); b.innerHTML = ic(dir < 0 ? 'back' : 'next').__raw; b.addEventListener('click', () => sc.scrollBy({ left: dir * sc.clientWidth * 0.8, behavior: reduced() ? 'auto' : 'smooth' })); return b; };
    wrap.append(mk(-1), mk(1));
    const upd = () => { wrap.classList.toggle('at-start', sc.scrollLeft < 4); wrap.classList.toggle('at-end', sc.scrollLeft + sc.clientWidth >= sc.scrollWidth - 4); };
    let still;
    sc.addEventListener('scroll', () => { upd(); sc.classList.add('moving'); clearTimeout(still); still = setTimeout(() => sc.classList.remove('moving'), 350); }, { passive: true }); addEventListener('resize', upd, { signal: railCtl.signal }); upd(); dragRail(sc, railCtl.signal);
  });
}

const isDetail = (p) => /^\/(album|artist)\/\d+$/.test(p);
const cameFrom = new Map(); // detail page -> page that opened it, for the back link
const titles = new Map(); // path -> page title, for the back link's label
const picked = new Map(); // "from|to" -> which of the covers linking to "to" was clicked on "from"
/** The cover on the current page that leads to href: the one clicked last time, else the first. */
function coverIn(href, from) {
  const links = [...view.querySelectorAll(`a[href="${href}"]`)].filter((a) => a.querySelector('.sl,.av'));
  return (links[picked.get(from + '|' + href)] || links[0])?.querySelector('.sl,.av') || null;
}
const viaName = new Set(); // "from|to": the artist page was opened from a name, so back and forward fly to that name
/** The artist name on the current page that leads to href: the one clicked last time, else the first. */
function nameIn(href, from) {
  const spans = view.querySelectorAll(`.by[data-artist="${href.split('/').pop()}"]`);
  return spans[picked.get(from + '|' + href + '|n')] || spans[0] || null;
}
let hIdx = history.state?.i ?? 0; // position in the browser history: tells back from forward on popstate
if (history.state?.i == null) history.replaceState({ i: 0 }, '');
history.scrollRestoration = 'manual'; // render() puts the scroll back itself; the browser doing it too moves the old page before the back animation
const trail = []; // pages we came from inside the app: "back" may only use history.back() when the previous page really is that one
function navigate(path, push = true, opts = {}) {
  if (push) {
    const here = location.pathname;
    // from day to day in the history: back still leads to where you opened the first day
    cameFrom.set(path, here.startsWith('/history/') && path.startsWith('/history/') ? cameFrom.get(here) || '/history' : here);
    trail.push(here); if (trail.length > 50) trail.shift(); scrollAt.set(here, scrollY); history.pushState({ i: ++hIdx }, '', path);
  }
  return render(path, 0, true, 0, opts);
}

/** Day/Week/Month and Artists/Tracks/Albums: same page, the scroll position stays, no intro animation. */
function switchView(change) {
  segPrev = segs(view).map(measure);
  const f = document.activeElement?.closest?.('.seg [data-per],.seg [data-tab]'), refocus = f && `[${f.hasAttribute('data-per') ? 'data-per' : 'data-tab'}="${f.dataset.per || f.dataset.tab}"]`;
  change();
  anim.charts = false;
  return render(location.pathname, scrollY, false, 0, { quiet: true }).finally(() => { anim.charts = true; if (refocus) view.querySelector(refocus)?.focus({ preventScroll: true }); }); // keyboard focus stays on the chosen tab
}

document.addEventListener('click', (e) => {
  const dayCell = e.target.closest('[data-day]');
  if (dayCell) {
    if (lastPtr === 'touch' && armed !== dayCell) { armed = dayCell; const r = dayCell.getBoundingClientRect(); showTip(dayCell.dataset.tip + ' · ' + tr('tap again'), r.left + r.width / 2, r.top); clearTimeout(tipTimer); tipTimer = setTimeout(hideTip, 3500); return; } // a 10 px square: look first, open on the second tap
    armed = null; $('#tip').style.opacity = 0; navigate('/history/' + dayCell.dataset.day); return;
  }
  const per = e.target.closest('[data-per]');
  if (per?.classList.contains('on') || e.target.closest('[data-tab]')?.classList.contains('on')) return; // already showing that
  if (per) { switchView(() => { state.period = per.dataset.per; ls.set('playtrail-period', state.period); }); return; }
  const tab = e.target.closest('[data-tab]');
  if (tab) { switchView(() => { state.tab = tab.dataset.tab; }); return; }
  const wr = e.target.closest('[data-wrap]');
  if (wr) { import('./wrapped.js').then((m) => m.openWrap(wr.dataset.wrap)).catch(() => toast(tr('Could not load your year'))); return; }
  if (e.target.closest('[data-pal]')) { e.preventDefault(); openPalette(); return; }
  const art = e.target.closest('[data-artist]');
  if (art && !e.metaKey && !e.ctrlKey && !e.shiftKey) {
    e.preventDefault();
    const href = '/artist/' + art.dataset.artist, key = location.pathname + '|' + href;
    if (href === location.pathname) { scrollTo({ top: 0, behavior: reduced() ? 'auto' : 'smooth' }); return; } // already on this artist: no fly-in of the page onto itself
    if (trail.at(-1) === href) { history.back(); return; } // album → its artist you just came from: the cover flies back into its tile
    picked.set(key + '|n', [...view.querySelectorAll(`.by[data-artist="${art.dataset.artist}"]`)].indexOf(art));
    viaName.add(key);
    navigate(href, true, { morph: art, name: true });
    return;
  }
  const a = e.target.closest('a[href^="/"]');
  if (!a || e.metaKey || e.ctrlKey || e.shiftKey || a.target) return;
  e.preventDefault();
  const href = a.getAttribute('href');
  if (href === location.pathname && isDetail(href)) { scrollTo({ top: 0, behavior: reduced() ? 'auto' : 'smooth' }); return; }
  if (isDetail(href) && !a.querySelector('.sl,.av') && trail.at(-1) === href) { history.back(); return; } // album → the artist you came from: the same way back, the cover flies into its tile
  if (a.closest('.libseg')) segPrev = segs(view).map(measure); // the thumb glides to the new tab
  if (a.hasAttribute('data-back')) {
    if (trail.at(-1) === href) { history.back(); return; } // popstate takes it off the trail
    navigate(href); cameFrom.delete(href); return; // going back is not a new origin: the page keeps its normal back link
  }
  if (href === '/settings' && (a.dataset.to || layout() === 'window')) { import('./settings.js').then((m) => m.openSettings(a.dataset.to, () => navigate(href))); return; } // one part, or the settings window
  const cover = isDetail(href) && a.querySelector('.sl,.av');
  if (cover) viaName.delete(location.pathname + '|' + href);
  if (cover) picked.set(location.pathname + '|' + href, [...view.querySelectorAll(`a[href="${href}"]`)].filter((x) => x.querySelector('.sl,.av')).indexOf(a));
  navigate(href, true, cover ? { morph: cover } : {}).then(() => { if (a.dataset.to) document.getElementById(a.dataset.to)?.scrollIntoView(); });
});
addEventListener('popstate', () => { // back/forward: the same intro animations as a click, at the old scroll position
  const i = history.state?.i ?? 0, fwd = i > hIdx; hIdx = i;
  if (fwd) trail.push(shown); else if (trail.at(-1) === location.pathname) trail.pop(); else trail.length = 0;
  // forward to an album: the cover grows out of the tile again; back: it shrinks into the tile you clicked
  const name = viaName.has(fwd ? shown + '|' + location.pathname : location.pathname + '|' + shown);
  const morph = fwd && isDetail(location.pathname) && !reduced() ? (name ? nameIn : coverIn)(location.pathname, shown) : null;
  const back = !fwd && isDetail(shown) ? shown : '';
  scrollAt.set(shown, scrollY);
  render(location.pathname, scrollAt.get(location.pathname) ?? 0, true, 0, morph ? { quiet: true, morph, name } : { quiet: true, back, name });
});

let lastPtr = '', armed = null;
addEventListener('pointerdown', (e) => { lastPtr = e.pointerType; if (!e.target.closest?.('[data-day]')) armed = null; }, true);
/** Heatmap: arrow keys walk the days (up/down a day, left/right a week), Tab leaves it in one step. */
document.addEventListener('keydown', (e) => {
  const b = e.target.closest?.('.heat button'); if (!b) return;
  const step = { ArrowUp: -1, ArrowDown: 1, ArrowLeft: -7, ArrowRight: 7 }[e.key]; if (!step) return;
  const all = [...b.parentElement.querySelectorAll('button')], to = all[all.indexOf(b) + step];
  e.preventDefault(); if (!to) return;
  b.tabIndex = -1; to.tabIndex = 0; to.focus();
});
/* chart tooltips */
const tip = $('#tip');
let tipTimer;
const hideTip = () => { clearTimeout(tipTimer); tip.style.opacity = 0; };
function showTip(text, x, y) { // stays inside the window: left/right edge, and below the pointer when there is no room above
  tip.textContent = text; tip.style.opacity = 1;
  const w = tip.offsetWidth, h = tip.offsetHeight;
  tip.style.left = Math.max(8, Math.min(x + 12, innerWidth - w - 8)) + 'px';
  tip.style.top = (y - h - 12 < 8 ? y + 18 : y - h - 12) + 'px';
}
document.addEventListener('pointermove', (e) => {
  if (e.pointerType === 'touch') return;
  const t = e.target.closest?.('[data-tip]');
  if (t) showTip(t.dataset.tip, e.clientX, e.clientY); else hideTip();
});
document.addEventListener('pointerdown', (e) => { // touch has no hover: a tap shows the tip for a moment
  if (e.pointerType !== 'touch') return;
  const t = e.target.closest?.('[data-tip]');
  if (!t) { hideTip(); return; }
  showTip(t.dataset.tip, e.clientX, e.clientY);
  clearTimeout(tipTimer); tipTimer = setTimeout(hideTip, 2200);
});
document.addEventListener('focusin', (e) => {
  const t = e.target.closest?.('[data-tip]');
  if (!t || !t.matches(':focus-visible')) return;
  const r = t.getBoundingClientRect();
  showTip(t.dataset.tip, r.left + r.width / 2, r.top);
});
document.addEventListener('focusout', (e) => { if (e.target.closest?.('[data-tip]')) hideTip(); });
addEventListener('scroll', hideTip, { passive: true });
// phone: the top bar slides away while scrolling down and comes back on the way up, like an app
{
  const phone = matchMedia('(max-width:860px)'), bar = document.querySelector('.top');
  let lastY = scrollY;
  addEventListener('scroll', () => {
    const y = scrollY, d = y - lastY;
    if ((Math.abs(d) < 8 && y > 60) || y + innerHeight >= document.documentElement.scrollHeight - 2) return; // jitter and the bounce at the bottom do nothing
    bar.classList.toggle('away', phone.matches && y > 60 && d > 0);
    lastY = y;
  }, { passive: true });
}
document.documentElement.addEventListener('mouseleave', hideTip);
/** Gives every row a running index; the CSS turns it into a 30 ms stagger (the "Now" slot does not count).
 *  Rows past the tenth share the last delay, so a long list does not keep trickling in but none pops in early. */
function stagger(root) {
  root.querySelectorAll('.list').forEach((list) => list.querySelectorAll(':scope > .row').forEach((r, i) => r.style.setProperty('--i', Math.min(i, 10))));
  // .st blocks (history, charts) count on through day headings and lists, so they come in as one wave like Tracks
  root.querySelectorAll('.st').forEach((box) => box.querySelectorAll('.dayh, .list > .row, .list > .run').forEach((r, i) => r.style.setProperty('--i', Math.min(i, 10))));
}

/** Whole numbers in the facts and stats count up from 0 when a page opens (not with reduced motion). */
function countUp(root) {
  if (matchMedia('(prefers-reduced-motion:reduce)').matches) return;
  root.querySelectorAll('.facts b, .stats b, .lead [data-count]').forEach((b) => {
    const t = b.textContent.trim();
    if (!/^\d{1,3}([.,]\d{3})+$|^\d+$/.test(t)) return;
    const to = Number(t.replace(/[.,]/g, ''));
    if (to < 2) return;
    const t0 = performance.now(), D = Math.min(600, 300 + String(to).length * 60);
    b.style.minWidth = b.offsetWidth + 'px'; // the words next to it must not shift while counting
    b.textContent = '0';
    const step = (now) => {
      const p = Math.min(1, (now - t0) / D);
      b.textContent = fmtNum(Math.round(to * (1 - (1 - p) ** 3)));
      if (p < 1) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  });
}

/** A listen that arrives while Home is open slides in under "Now", instead of the list jumping. */
async function addFresh(slot, force = false, mark = true) {
  let h;
  try { h = await api('history?limit=' + (state.recentLimit || 40)); } catch { return false; }
  if (!(force || h.items.some((p) => p.ts > state.recentTs)) || slot !== $('#nowslot') || !h.items.length) return false;
  const all = runs(notNow(h.items, state.now)), n = state.recentN || 8, gs = all.slice(0, n);
  const was = mark ? state.recentTs : Infinity;
  state.recentTs = h.items[0].ts;
  dropHeatCache();
  const list = slot.parentElement, tmp = document.createElement('div');
  list.querySelectorAll(':scope > .row').forEach((r) => r.remove()); // rebuilt: a repeat can add to the top group
  tmp.innerHTML = gs.map((g) => trackRow(g[0], false, g.length).__raw).join('');
  [...tmp.children].forEach((r, i) => {
    if (gs[i][0].ts > was) { r.classList.add('fresh'); r.addEventListener('animationend', () => r.classList.remove('fresh'), { once: true }); }
  });
  slot.after(...tmp.children);
  reveal(list);
  return all.length <= n && h.items.length < state.recentLimit; // true: nothing older left to show
}

let pollTimer = null, pollBusy = false, pollVer = null;
async function pollNow() {
  if (document.hidden || $('#app').hidden || !$('#nowslot') || pollBusy) return;
  pollBusy = true;
  try {
    const r = await api('now'), verChanged = r.ver !== pollVer;
    state.now = r.now; pollVer = r.ver;
    const slot = $('#nowslot'), key = state.now ? `${state.now.albumId}|${state.now.title}` : '', changed = slot && slot.dataset.key !== key;
    if ((changed || verChanged) && $('#welcome')) { document.dispatchEvent(new Event('playtrail:refresh')); return; } // the first listen may be in
    if (changed) {
      slot.dataset.key = key; slot.innerHTML = nowCard(state.now).__raw; reveal(slot);
      const c = slot.firstElementChild; // the "Now" card slides in like a new listen, instead of popping up
      if (c) { c.classList.add('fresh'); c.addEventListener('animationend', () => c.classList.remove('fresh'), { once: true }); }
    }
    if (slot && (changed || verChanged)) await addFresh(slot, changed); // only when something changed: a track that stops playing comes back into the list
  } catch { /* transient poll errors are retried next interval */ }
  finally { pollBusy = false; }
}
function syncPoll() {
  clearInterval(pollTimer); pollTimer = null;
  if (!document.hidden && !$('#app').hidden) pollTimer = setInterval(pollNow, 3000);
}
document.addEventListener('visibilitychange', () => { syncPoll(); if (!document.hidden) pollNow(); });

/* theme */
let shownDark = null;
const themeIcons = () => {
  const dark = isDark();
  $('#theme').innerHTML = ic(dark ? 'sun' : 'moon').__raw;
  if (shownDark !== null && shownDark !== dark) $('#theme').firstElementChild.classList.add('swap'); // not at page load
  shownDark = dark;
  $('#theme').setAttribute('aria-label', tr(dark ? 'Switch to light theme' : 'Switch to dark theme'));
};
const flipTheme = () => setScheme(isDark() ? 'light' : 'dark');

/* login */
function showLogin(msg = '') {
  $('#app').hidden = true;
  dropPictures(); // the session ended (logged out, expired or revoked): no covers may stay behind
  syncPoll();
  const box = $('#login');
  if (!box.hidden && !msg) return; // several requests failed at once: one login screen is enough
  box.hidden = false;
  const canCancel = Boolean(state.me && !state.me.gate);
  const multi = Boolean(state.me?.multi);
  box.innerHTML = html`<form><img class="lg-mark" src="/icons/mark.svg" alt="" width="88" height="56"><h1>Playtrail</h1><p class="lg-sub">${msg || tr('Log in to see your music.')}</p>
    ${multi ? html`<input class="field" name="username" placeholder="${tr('Username')}" autocomplete="username" autocapitalize="off" spellcheck="false" autofocus required aria-label="${tr('Username')}">` : ''}
    <div class="lg-pw"><input class="field" type="password" name="password" placeholder="${tr('Password')}" autocomplete="current-password"${multi ? '' : raw(' autofocus')} required aria-label="${tr('Password')}"><button class="lg-eye" type="button" aria-label="${tr('Show password')}" aria-pressed="false"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/><path class="lg-shut" d="M4 4l16 16"/></svg></button></div>
    <div class="err" role="alert"></div><button class="btn" type="submit">${tr('Log in')}</button>${canCancel ? html`<button class="btn ghost" type="button" id="loginCancel">${tr('Back')}</button>` : ''}</form>`.__raw;
  $('#loginCancel')?.addEventListener('click', () => { box.hidden = true; $('#app').hidden = false; syncPoll(); render(location.pathname, 0, false); });
  const form = box.querySelector('form'), eye = box.querySelector('.lg-eye');
  form.password.addEventListener('input', () => { box.querySelector('.err').textContent = ''; });
  eye.addEventListener('click', () => {
    const show = eye.getAttribute('aria-pressed') !== 'true';
    eye.setAttribute('aria-pressed', show); form.password.type = show ? 'text' : 'password'; form.password.focus();
  });
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const btn = form.querySelector('button[type=submit]'); btn.disabled = true; btn.textContent = tr('One moment…');
    try { await api('login', { method: 'POST', body: { username: form.username?.value || '', password: form.password.value } }); if (multi) { await dropPictures(); return location.reload(); } /* maybe someone else: nothing of the last person may linger */ box.hidden = true; dropHeatCache(); start(); }
    catch (err) {
      box.querySelector('.err').textContent = err.message; btn.disabled = false; btn.textContent = tr('Log in');
      form.classList.remove('bad'); void form.offsetWidth; form.classList.add('bad'); form.password.select(); // shake again on every wrong try
    }
  });
}

// Footer: the version links to its release notes; a build without a version tag says nothing about it.
function footer(v) {
  const repo = 'https://github.com/limcrfudeag51/playtrail';
  const ver = /^v\d/.test(v || '') ? html`<a href="${repo}/releases/tag/${v}" target="_blank" rel="noopener">Playtrail ${v}</a>` : html`<span>Playtrail</span>`;
  $('#foot').innerHTML = html`${ver}<span aria-hidden="true">·</span><a href="${repo}" target="_blank" rel="noopener">${tr('Source code')}</a>`.__raw;
  if (state.me.authed && updatesOn()) checkUpdate().then((u) => { if (u?.newer) $('#foot').insertAdjacentHTML('beforeend', html`<span aria-hidden="true">·</span><a class="upd" href="${u.url}" target="_blank" rel="noopener">${tr('{v} is available', { v: u.latest })}</a>`.__raw); });
}

async function start() {
  try {
    state.me = await api('me');
    if (state.me.gate && !state.me.authed) return showLogin();
    $('#login').hidden = true; $('#app').hidden = false;
    footer(state.me.version);
    syncPoll();
    render(location.pathname);
    pollNow();
  } catch (err) {
    $('#login').hidden = true; $('#app').hidden = false;
    view.innerHTML = html`<h1 class="ttl">${tr('Not reachable')}</h1><p class="muted">${err.message || tr('Cannot connect to the server.')}</p><button class="btn" type="button" id="retryBtn" style="margin-top:14px">${tr('Try again')}</button>`.__raw;
    $('#retryBtn')?.addEventListener('click', start);
  }
}

onAuth(() => { if ($('#login').hidden) showLogin(tr('Log in to continue.')); });
document.addEventListener('playtrail:refresh', () => render(location.pathname, scrollY, false, 0, { quiet: true }));
let rz; // a resized window moves the segment items, so the thumbs must follow
addEventListener('resize', () => { clearTimeout(rz); rz = setTimeout(() => { segs(view).forEach((g, k) => place(g, k)); place($('#nav'), 'nav'); }, 120); });
document.fonts?.ready.then(() => place($('#nav'), 'nav')); // the display font changes the widths once it has loaded
$('#brand').innerHTML = '<img class="lg-l" src="/icons/logo-light.svg" alt="" width="126" height="26"><img class="lg-d" src="/icons/logo-dark.svg" alt="" width="126" height="26"><img class="lg-m" src="/icons/mark.svg" alt="" width="35" height="22">'; // the logo files; which one shows follows the theme
$('#skip').addEventListener('click', (e) => { e.preventDefault(); view.tabIndex = -1; view.focus(); }); // not a real jump: that would count as a page change
$('#icSearch').innerHTML = ic('search').__raw;
$('#cog').href = '/settings'; $('#cog').innerHTML = ic('gear').__raw;
if ($('#loginbtn')) $('#loginbtn').onclick = () => showLogin();
$('#theme').onclick = flipTheme; document.addEventListener('playtrail:scheme', themeIcons); themeIcons(); syncMeta();
$('#openPal').onclick = () => openPalette();
initPalette({ ic, navigate, NAV });
initContextMenu({ remove: async (key, title) => { // right-click on Home: the newest listen of that row goes
  if (!(await confirmModal(tr('Remove "{title}" from your history? This can\'t be undone.', { title }), { okLabel: tr('Delete'), danger: true }))) return;
  try { await api('listens/' + key, { method: 'DELETE' }); dropHeatCache(); toast(tr('Listen deleted')); await render(location.pathname, scrollY, false, 0, { quiet: true }); }
  catch (err) { if (!(err instanceof AuthError)) toast(err.message); }
} });

let gk = 0;
addEventListener('keydown', (e) => {
  if (e.target.matches?.('input,textarea,select,[contenteditable]') || $('#scrim').classList.contains('open') || $('#editbox:not([hidden])') || $('#login:not([hidden])') || document.documentElement.classList.contains('wr-on') || e.metaKey || e.ctrlKey) return;
  if (e.key === '/') { e.preventDefault(); openPalette(true); return; }
  if (e.key === 'g') { gk = Date.now(); return; }
  if (Date.now() - gk < 900) { const m = { h: '/', a: '/artists', b: '/albums', t: '/tracks', l: '/history', c: '/charts', s: '/settings' }[e.key]; if (m) { navigate(m); gk = 0; } }
});
translateStatic(document.body);
if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});
start();
export { state, navigate, start, showLogin };
