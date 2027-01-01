import { html, raw, api, get, warm, inMemory, track, recheck, forget, dropPictures, AuthError, onAuth, fmtNum, hours, announce, toast, confirmModal, keepUpdatesOff, checkUpdate, movedPages } from './lib.js';
import { initPalette, openPalette } from './palette.js';
import { initContextMenu, openMenu } from './ctxmenu.js';
import { spring, project, rubberband } from './spring.js';
import { crate } from './crate.js';
import { tintOf } from './color.js';
import { setAmbient } from './ambient.js';
import { seg, segs, measure, place, placeAll } from './seg.js';
import { syncMeta, homeMoves } from './theme.js';
import { tr, LOC, TIME, translateStatic, softIn } from './i18n.js';
import { albumRail, $, PERIODS, WHEN, periodQuery, anim, ls, state, reduced, ic, userAvatar, profileName, empty, runs, recentRow, bindRuns, topList, tile, nowCard, notNow, heatmap, clearObs, menuClear, reveal, riseIn, rewindYear } from './ui.js';
import { chartsPage, chartsFromUrl, setRanking, comparisonLabel } from './rankings.js';
import { libraryPage, lovedPage } from './library.js';
import { historyPage, bindDelete } from './history.js';
import { artistPage, albumPage, earlyPage, loadEdit } from './detail.js';
import { askGrids, askTracks, showTracks, moreButton, homeGrid, inOrder, bindGrids } from './homegrids.js';
import { orderBody, bindOrder } from './homemove.js';
import { yearPage, wrapCta, holdStrip, holdBanner } from './year.js';
import { editionOf } from './wrapedition.js';
import { followPointer, growFrom } from './wrappill.js';
import { toggleLove, syncHearts, hasHearts } from './loved.js';

const view = $('#view');
const scrollAt = new Map();
const NAV = [['home', tr('Home'), '/'], ['mic', tr('Artists'), '/artists'], ['disc', tr('Albums'), '/albums'], ['music', tr('Tracks'), '/tracks'], ['clock', tr('History'), '/history'], ['annual', tr('Year overview'), '/year']];
const TABS = [['home', tr('Home'), '/'], ['disc', tr('Library'), '/artists'], ['clock', tr('History'), '/history'], ['annual', tr('Year overview'), '/year'], ['search', tr('Search'), '#search']];

const skeleton = (path) => /^\/(artists|albums)$/.test(path)
  ? html`<div class="sk" style="width:220px;height:44px;margin:10px 0 24px"></div><div class="sk-tiles${path === '/artists' ? ' c' : ''}">${Array.from({ length: 12 }, () => html`<span class="sk"></span>`)}</div>`
  : html`<div class="sk" style="width:260px;height:44px;margin:10px 0 24px"></div>${Array.from({ length: 8 }, (_, i) => html`<div class="sk-row"><span class="sk"></span><span class="sk" style="height:16px;width:${60 - (i % 3) * 12}%"></span></div>`)}`;

/* ---------- home & charts ---------- */
/** Home before the first listen: the two ways to get music in, and grey rows where the lists will be. */
const startStep = (n, to, title, sub) => html`<a class="step" href="/settings" data-to="${to}"><span class="n">${n}</span><span class="tx"><b>${tr(title)}</b><small>${tr(sub)}</small></span>${ic('next')}</a>`;
// In the Android app, step 1 is one tap: it lets the app itself follow Spotify and other players on the phone.
const phoneStep = () => html`<a class="step" role="button" tabindex="0" data-android-connect><span class="n">1</span><span class="tx"><b>${tr('Connect Spotify')}</b><small>${tr('One tap: Spotify and other music apps on this phone')}</small></span>${ic('next')}</a>`;
const steps = () => html`<div id="welcome">${window.PlaytrailAndroid ? phoneStep() : startStep(1, 'keys', 'Connect your music', 'Navidrome, Spotify, Tidal and more')}${startStep(2, 'import', 'Import your history', 'From Last.fm, Spotify and others')}</div>`;
const ghosts = (kind) => html`<div class="ghosts ${kind}" aria-hidden="true">${[60, 44, 52, 32, 40].map((w, i) => html`<div style="opacity:${1 - i * 0.17}"><span>${i + 1}</span><i></i><i style="width:${w}%"></i></div>`)}</div>`;

/** "11:28 · Friday 11 December" above Home; ticks along every minute. */
const clock = () => { const d = new Date(); return `${d.toLocaleTimeString(LOC, TIME)} · ${d.toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' })}`; };
setInterval(() => document.querySelectorAll('[data-clock]').forEach((el) => { el.textContent = clock(); }), 10000);

let nowAsked = null; // the question what plays now, while it is under way
const askNow = () => (nowAsked ||= api('now').then((r) => { state.now = r.now; return r; }).finally(() => { nowAsked = null; }));
/** From memory Home is there at once, with what played last. Coming from Settings there is time to ask while that page leaves: else the card opens up in the middle of the entrance and pushes the list down. */
const freshNow = () => { const known = { now: state.now }; return shown === '/settings' ? Promise.race([askNow().catch(() => known), new Promise((r) => setTimeout(r, 100, known))]) : known; };
async function home(moving = false) {
  const wy = rewindYear(), wanted = wy && ls.get('playtrail-rewind-hidden') !== String(wy);
  const url = 'home?' + periodQuery(state.period);
  const [nowRes, d, heat, [bigArtists, bigAlbums], tracks, wrap] = await Promise.all([inMemory(url) && !nowAsked ? freshNow() : askNow(), get(url), get('heatmap'), askGrids(), askTracks(),
    wanted ? get('year?any=1&y=' + wy).catch((e) => { if (e instanceof AuthError) throw e; return null; }) : null]);
  const moves = homeMoves() === 'on', rewind = wrap?.year === wy && (wrap.any ?? wrap.total > 0);
  const comparison = moves && d.period!=='all' && d.total ? html`<p class="rankhint">${comparisonLabel(d.period)}</p>` : '';
  const chartsLink = html`<a class="cplink" href="/charts">${ic('chart')}${tr("All charts")} ${ic('next')}</a>`;
  const sentence = d.total === 0 ? html`${tr(WHEN[d.period][1])}`
    : html`${tr(WHEN[d.period][0])} <span class="num cnt" data-count="${d.total}">${fmtNum(d.total)}</span> ${tr(d.total === 1 ? 'time' : 'times')}${d.topArtists[0] ? tr(', mostly to {name}', { name: d.topArtists[0].title }) : ''}.`;
  const now = nowRes.now;
  state.now = now;
  const n = state.recentN = state.kept['/'] || 8, limit = state.recentLimit = Math.min(200, 40 + (n - 8) * 6); // "Load more" raises both; the server gives 200 at most
  const recent = n > 8 ? (await get('history?limit=' + limit)).items : d.recent;
  const shownRuns = runs(notNow(recent, now)).slice(0, n), moreRuns = runs(notNow(recent, now)).length > n || (n > 8 && limit < 200 && recent.length === limit);
  state.recentTs = recent[0]?.ts || 0;
  const first = !now && !d.recent.length && state.me?.authed;
  const linkUp = !moves && !rewind; // nothing else in the period row: All charts takes the Rewind spot
  const inStats = !moves && rewind && !first; // Rewind has that spot: All charts goes under the heatmap, on the line of the stats
  const entry = (link, note) => { const says = note && comparison, way = link && !linkUp && !inStats; return says || way ? html`<div class="cpentry${moves ? '' : ' solo'}">${way ? chartsLink : ''}${says}</div>` : ''; };
  const lists = { // first: nothing played yet, so grey rows and no grids
    artist: bigArtists && !first ? '' : html`<div><h2><a class="hl" href="/artists">${tr('Artists')} ${ic('next')}</a></h2>${first ? ghosts('artist') : topList(d.topArtists, 'artist')}</div>`,
    track: !first && !showTracks() ? '' : html`<div><h2><a class="hl" href="/tracks">${tr('Tracks')} ${ic('next')}</a></h2>${first ? ghosts('track') : topList(tracks || d.topTracks, 'track')}</div>`,
  };
  const blocks = {
    artist: first ? '' : homeGrid('artist', bigArtists),
    album: bigAlbums && !first ? homeGrid('album', bigAlbums) : d.topAlbums.length ? html`<h2><a class="hl" href="/albums">${tr('Albums')} ${ic('next')}</a></h2>${albumRail(d.topAlbums)}` : '',
    recent: html`<h2><a class="hl" href="/history">${tr('Recently played')} ${ic('next')}</a></h2>
    <div class="list recents">${moving ? nowCard(now) : html`<div id="nowslot" data-key="${nowKey(now)}">${nowCard(now)}</div>`}${shownRuns.map(recentRow)}</div>
    ${moreRuns && !moving ? moreButton() : ''}
    ${!now && !d.recent.length ? empty('clock', 'Nothing played yet', 'Your listens show up here as soon as they come in.') : ''}`,
  };
  if (moving) return { title: tr('Order of Home'), tint: d.topArtists[0]?.image || d.topAlbums[0]?.image, body: orderBody(lists, blocks),
    after: () => bindOrder(view, () => {
      if (trail.at(-1) === '/settings') { history.back(); return; } // where you came from, at the same spot
      import('./settings.js').then((m) => m.openSettings('homepage', () => { history.replaceState(history.state, '', '/settings'); navigate('/settings', false); }));
    }) };
  return { title: tr('Home'), tint: d.topArtists[0]?.image || d.topAlbums[0]?.image, body: html`
    <div class="top2"><div class="col-l">
      <div class="date" data-clock>${clock()}</div>
      <h1 class="lead">${first ? tr('Nothing played yet.') : sentence}</h1>
      <div class="perrow">${seg(PERIODS, state.period, { attr: 'data-per', label: tr('Period') })}${rewind ? wrapCta(wy, { href: '/year/' + wy }) : ''}${linkUp ? chartsLink : inStats ? html`<span class="pcharts">${chartsLink}</span>` : ''}</div>
      ${first ? steps() : html`<div class="stats"><span class="num r-annual">${ic('clock')}<b>${hours(d.seconds)}</b> ${tr('listened')}</span>${d.streak ? html`<span class="num r-flame">${ic('flame')}<b>${d.streak}</b> ${tr(d.streak === 1 ? 'day in a row' : 'days in a row')}</span>` : ''}${d.bestStreak > d.streak ? html`<span class="num r-trophy">${ic('trophy')}${tr('record')} <b>${d.bestStreak}</b> ${tr(d.bestStreak === 1 ? 'day' : 'days')}</span>` : ''}</div>${inStats ? html`<div class="lcharts">${chartsLink}</div>` : ''}`}
    </div><div class="col-r">
      <h2 class="h2s">${tr('Per day')}</h2><p class="sub muted small">${tr('Last 26 weeks')}</p>
      ${heatmap(heat)}
      ${inStats ? html`<div class="hcharts">${chartsLink}</div>` : ''}
    </div></div>
    ${inOrder(lists, blocks, entry)}`,
  after() {
    chartsSpot(view.querySelector('.top2'));
    bindGrids(view);
    if (rewind) setTimeout(() => { if (shown === '/' && !document.hidden) for (const path of ['year?y=' + wy, 'year']) warm(path); }, 1500); // the button and Year overview in the menu open at once, and Home did not have to wait for it
    const recent = $('#nowslot').parentElement;
    [...recent.children].slice(1).forEach((r, i) => stamp(r, shownRuns[i]));
    bindRuns(recent); bindDelete(recent, () => {});
    const more = $('#moreRecent');
    more?.addEventListener('click', async () => {
      if (more.disabled) return;
      more.disabled = true;
      const had = $('#nowslot').parentElement.querySelectorAll(':scope > .row, :scope > .run').length;
      state.kept['/'] = state.recentN += 10; state.recentLimit = Math.min(200, state.recentLimit + 60);
      try {
        const end = await addFresh($('#nowslot'), true, false);
        if (!recent.isConnected) return; // on another page meanwhile
        const rows = recent.querySelectorAll(':scope > .row, :scope > .run');
        riseIn([...rows].slice(had), 0);
        if (end) more.hidden = true;
      } finally { more.disabled = false; }
    });
  } };
}

function changeChartLimit(value) {
  switchView(() => setRanking(state.tab, value)).then(() => $('#sortbtn')?.focus({ preventScroll: true }));
}

/** Another month, week or day to compare: later comes in from the right. */
function changeSpan(which, change, dir) {
  switchView(change).then(() => { $(`[data-cal=${which}] .btn`)?.focus({ preventScroll: true }); slideIn(dir); });
}

/** The ranking changed while a next part came in: the same list again, where you are. */
const redrawList = () => render(location.pathname, scrollY, false, 0, { quiet: true, still: true });

/* ---------- router ---------- */
const editHooks = { refresh: () => { forget(); return render(location.pathname, scrollY, false, 0, { quiet: true }); }, go: (p, gone) => (gone && gone === location.pathname ? makeWay(gone, p) : navigate(p)) };
/** The page you are on was merged into another one, which takes its place: back must not lead to a page that is gone. */
function makeWay(gone, to) {
  if (cameFrom.has(gone) && cameFrom.get(gone) !== to) cameFrom.set(to, cameFrom.get(gone));
  cameFrom.forEach((from, page) => { if (from === gone) cameFrom.set(page, to); });
  history.replaceState({ i: hIdx }, '', to);
  return render(to, 0, true);
}
/** Another month: it slides in like another year, but the header, totals and month bar stay where they are. */
function slideMonth(dir, scroll, pop) {
  const refocus = document.activeElement?.closest('.ystrip,.ymogrid') && document.activeElement.matches(':focus-visible');
  holdStrip(); anim.charts = false;
  return render(location.pathname, scroll, false, dir, { quiet: true, hold: true, pop }).finally(() => { anim.charts = true; if (refocus) view.querySelector('.ystrip [aria-pressed=true]')?.focus({ preventScroll: true }); });
}
let stay = false; // "Whole year" in the month bar goes back in the history, but the bar must not move away from under the pointer
/** A month picked (-1: the whole year). From the whole year it is a step in the history, so back closes the month; from month to month is not. */
function switchMonth(to, scroll = scrollY) {
  const st = history.state, from = st?.yearMonth ?? -1;
  if (to < 0 && st?.overYear) { stay = true; history.back(); return; }
  if (from < 0) {
    history.replaceState({ ...st, scroll: scrollY, posters: view.querySelector('.ymogrid')?.scrollLeft }, '');
    trail.push(location.pathname);
    history.pushState({ i: ++hIdx, yearMonth: to, overYear: true, scroll }, '');
  } else history.replaceState({ ...st, yearMonth: to, railPositions: [] }, '');
  slideMonth(to > from ? 1 : -1, scroll);
}
function switchYear(to, from) {
  holdBanner(to);
  segPrev = segs(view).map(measure);
  const path = '/year/' + to;
  scrollAt.set(location.pathname, scrollY); history.pushState({ i: ++hIdx }, '', path);
  anim.charts = false; // the page slides sideways; growing bars would fight that
  render(path, scrollY, false, to < from ? -1 : 1, { quiet: true }).finally(() => { anim.charts = true; }); // older year: slides from left to right
}

const ROUTES = [
  [/^\/$/, () => home()], [/^\/order$/, () => home(Boolean(state.me?.authed && state.me.grids))], [/^\/artists$/, () => libraryPage('artist', tr('Artists'))], [/^\/albums$/, () => libraryPage('album', tr('Albums'))],
  [/^\/tracks$/, () => libraryPage('track', tr('Tracks'))], [/^\/loved$/, lovedPage], [/^\/history(?:\/(\d{4}-\d{2}-\d{2}))?$/, (m) => historyPage(m[1], navigate)], [/^\/charts$/, () => chartsPage(changeChartLimit, changeSpan, redrawList)],
  [/^\/settings$/, async () => (await import('./settings.js')).settingsPage()], [/^\/year(?:\/(\d{4}))?$/, (m) => yearPage(m[1], switchYear, switchMonth)],
  [/^\/artist\/(\d+)$/, (m) => artistPage(m[1], editHooks)], [/^\/album\/(\d+)$/, (m) => albumPage(m[1], editHooks)],
];

document.addEventListener('load', (e) => { if (e.target.tagName === 'IMG') { e.target.classList.add('on'); e.target.closest('.uav')?.classList.add('loaded'); } }, true);
document.addEventListener('error', (e) => { if (e.target.tagName === 'IMG') { e.target.closest('.sl,.av')?.classList.remove('has-img'); e.target.remove(); } }, true); // keep the generated artwork

const menuItem = (path) => (path.startsWith('/artist/') ? '/artists' : path.startsWith('/album/') ? '/albums' : path.startsWith('/history') ? '/history' : path.startsWith('/year') ? '/year' : path === '/order' ? '/' : path === '/loved' ? '/tracks' : path === '/charts' ? `/${state.tab}s` : path); // Charts sits in the library: light up the category it shows
const tabItem = (path) => { const cur = menuItem(path); return ['/charts', '/albums', '/tracks'].includes(cur) ? '/artists' : cur; }; // Library = artists, albums and tracks
/** The tab lights up on the tap itself, also when the page still has to come from the server. */
function lightTab(path) {
  $('#tabbar').querySelectorAll('a').forEach((a) => { const on = a.getAttribute('href') === tabItem(path); a.classList.toggle('on', on); if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current'); });
}

function chrome(path, title) {
  const cur = menuItem(path);
  const nav = $('#nav'), from = measure(nav), cog = $('#cog'), wasCog = cog.classList.contains('on'); // the thumb glides from the old page to the new one, like Day/Week/Month
  const fromBox = nav.querySelector('.thumb')?.getBoundingClientRect();
  nav.innerHTML = '<i class="thumb" aria-hidden="true"></i>' + NAV.map(([, l, h]) => `<a href="${h}" class="${h === cur ? 'on' : ''}"${h === cur ? ' aria-current="page"' : ''}>${l}</a>`).join('');
  const moves = nav.offsetParent && !reduced(), toCog = path === '/settings', target = nav.querySelector('.on');
  if (moves && document.documentElement.dataset.style === 'shelf' && (toCog || wasCog)) { // here the choice is a thin line: it fades out and in, a flying line would become a disc over the cog
    place(nav, 'nav', null);
    if (toCog && from?.width && !cog.hidden) lineOut(fromBox);
    else if (wasCog && target) nav.querySelector('.thumb')?.animate({ opacity: 0, offset: 0 }, { duration: 200, easing: 'ease-out' });
  } else if (moves && toCog && from?.width && !cog.hidden) { // the red pill flies from the menu into the cog
    cog.classList.add('wait');
    fly(fromBox, cog.getBoundingClientRect(), () => cog.classList.remove('wait', 'lit'), () => cog.classList.add('lit')); // the icon turns white as the red arrives, not when it has stopped bouncing
  } else if (moves && wasCog && target) { // and back out of it
    place(nav, 'nav', null);
    const t = nav.querySelector('.thumb');
    t.style.opacity = '0';
    cog.style.transition = 'none'; // the red leaves the cog at once
    fly(cog.getBoundingClientRect(), t.getBoundingClientRect(), () => { t.style.opacity = ''; cog.style.transition = ''; });
  } else place(nav, 'nav', from?.width ? from : null);
  const tab = tabItem(path);
  $('#tabbar').innerHTML = TABS.map(([i, l, h]) => h === '#search'
    ? `<button type="button" data-pal>${ic(i).__raw}${l}</button>`
    : `<a href="${h}" class="${h === tab ? 'on' : ''}"${h === tab ? ' aria-current="page"' : ''}>${ic(i).__raw}${l}</a>`).join('');
  const authed = Boolean(state.me?.authed);
  $('#cog').hidden = !authed;
  if ($('#loginbtn')) $('#loginbtn').hidden = authed;
  syncAvatar();
  $('#cog').classList.toggle('on', path === '/settings');
  if (path === '/settings') $('#cog').setAttribute('aria-current', 'page');
  else $('#cog').removeAttribute('aria-current');
  document.title = path === '/' || !title ? 'Playtrail' : `${title} · Playtrail`;
}

/** The line under the menu (Record shelf) fades out where it stood. */
function lineOut(box) {
  const bar = $('.top'), h = bar.getBoundingClientRect(), g = document.createElement('i');
  g.className = 'navfly';
  Object.assign(g.style, { left: box.left - h.left + 'px', top: box.top - h.top + 'px', width: box.width + 'px', height: box.height + 'px', boxShadow: 'none' });
  bar.prepend(g);
  g.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 160, easing: 'ease-out' }).finished.catch(() => {}).then(() => g.remove());
}

let flying = null;
/** A red pill in the top bar that moves from box `a` to box `b` on the same springs as the menu's own pill, then `done`.
 * It is a pill (8px corners) in the menu and a circle in the cog. `arrive` runs once it is nearly there. A new flight ends the old one first. */
function fly(a, b, done, arrive) {
  flying?.();
  const bar = $('.top'), h = bar.getBoundingClientRect(), g = document.createElement('i');
  g.className = 'navfly';
  bar.prepend(g); // inside the top bar, under its buttons: it slides behind search and the theme switch
  const now = { left: a.left, top: a.top, width: a.width, height: a.height }, cfg = { response: 0.38, damping: 0.82 }; // a long way, so hardly any overshoot
  const round = (box) => box.width - box.height < 2; // the cog: a circle
  const set = () => {
    const p = Math.min(1, Math.max(0, (now.left - a.left) / ((b.left - a.left) || 1))), ra = round(a) ? a.height / 2 : 8, rb = round(b) ? b.height / 2 : 8;
    if (p > 0.85 && arrive) { arrive(); arrive = null; }
    Object.assign(g.style, { left: now.left - h.left + 'px', top: now.top - h.top + 'px', width: now.width + 'px', height: now.height + 'px', borderRadius: ra + (rb - ra) * p + 'px' });
  };
  set();
  let left = 4, over = false;
  const end = () => { if (over) return; over = true; springs.forEach((x) => x.stop()); g.remove(); if (flying === end) flying = null; done(); };
  const springs = Object.keys(now).map((k) => spring({ ...cfg, from: a[k], to: b[k], onUpdate: (x) => { now[k] = x; set(); }, onDone: () => { if (--left === 0) end(); } }));
  flying = end;
}

// A wide monthly portrait and a round avatar crop the same image differently.
// Animate a single photo in its natural aspect ratio, moving the crop with it.
function portraitFrame(el, img) {
  const box = el.getBoundingClientRect();
  const poster = el.closest('.yposter');
  const scale = Math.max(box.width / img.naturalWidth, box.height / img.naturalHeight);
  const x = (img.naturalWidth - box.width / scale) / 2;
  const y = (img.naturalHeight - box.height / scale) * (poster ? 0.32 : 0.5);
  const radius = (poster ? parseFloat(getComputedStyle(poster).borderRadius) : box.width / 2) / scale;
  return {
    transform: `translate(${box.left - x * scale}px,${box.top - y * scale}px) scale(${scale})`,
    crop: `inset(${y}px ${x}px ${Math.max(0,img.naturalHeight - box.height / scale - y)}px ${x}px round ${radius}px)`,
    area: `${x}px ${y}px / ${box.width / scale}px ${box.height / scale}px`, // where the poster's dark gradient lies on the photo
    below: `${x}px ${y + box.height / scale}px / ${box.width / scale}px ${img.naturalHeight}px`, // its darkest tone goes on under it: no hard edge as the crop grows
    poster: Boolean(poster),
    // the thin rim of the poster or the round photo: a layer flies along with the crop, so it is there when the photo lands
    rim: { left: x + 'px', top: y + 'px', width: box.width / scale + 'px', height: box.height / scale + 'px', radius: radius + 'px',
      shadow: `inset 0 0 0 ${1 / scale}px ${rimColor(poster ? getComputedStyle(poster, '::before') : getComputedStyle(el, '::after'))}` },
  };
}
/** The colour of an inset 1px rim, from its computed box-shadow ("<colour> 0px 0px 0px 1px inset"). */
function rimColor(cs) {
  const s = cs.content === 'none' ? '' : cs.boxShadow;
  if (!s || s === 'none') return 'transparent';
  return s.includes('(') ? s.slice(0, s.indexOf(')') + 1) : s.split(' ')[0];
}

function preparePortrait(img, start, end) {
  const root = document.documentElement;
  const styles = {
    image: 'url(' + JSON.stringify(img.currentSrc || img.src) + ')',
    width: img.naturalWidth + 'px', height: img.naturalHeight + 'px',
    from: start.transform, to: end.transform, before: start.crop, after: end.crop,
    area: (start.poster ? start : end).area, below: (start.poster ? start : end).below,
  };
  for (const [k, v] of Object.entries(start.rim)) styles['rim-' + k + '-a'] = v;
  for (const [k, v] of Object.entries(end.rim)) styles['rim-' + k + '-b'] = v;
  for (const [k,v] of Object.entries(styles)) root.style.setProperty('--portrait-' + k, v);
  root.classList.add('portrait-flight');
  root.classList.toggle('portrait-back', end.poster); // back to the poster: the gradient comes up as it lands
  return () => {
    root.classList.remove('portrait-flight', 'portrait-back');
    for (const k of Object.keys(styles)) root.style.removeProperty('--portrait-' + k);
  };
}
/** The record next to the sleeve (Record shelf): its middle and size on screen, or null when there is none. */
function recordAt(hero) {
  const cs = getComputedStyle(hero, '::before'), size = parseFloat(cs.width);
  if (document.documentElement.dataset.style !== 'shelf' || cs.content === 'none' || !size) return null;
  const h = hero.getBoundingClientRect();
  return { x: h.x + parseFloat(cs.left) + size / 2, y: h.y + parseFloat(cs.top) + size / 2, size };
}
/** While a cover flies the browser gives every click to <html>. Such a click ends the flight and goes to what is under it.
 *  The second click of a double click does not: that one was still meant for the page before. */
let flight = null;
/** Enough of it in view to fly from or to: a cover that is scrolled away would drop in from above, right across the page. */
function inSight(el) {
  const r = el.getBoundingClientRect(), top = $('.top')?.getBoundingClientRect().bottom || 0, bar = $('#tabbar')?.getBoundingClientRect(), low = bar?.height ? bar.top : innerHeight;
  return Math.min(r.bottom, low) - Math.max(r.top, top) > r.height / 3;
}
addEventListener('click', async (e) => {
  if (!flight || !e.isTrusted || e.target !== document.documentElement || e.detail > 1 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const { clientX, clientY } = e, vt = flight;
  vt.skipTransition();
  await vt.finished.catch(() => {});
  const el = document.elementFromPoint(clientX, clientY);
  el?.closest('input,select,textarea')?.focus();
  el?.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, composed: true, view: window, clientX, clientY, detail: 1 }));
}, true);
let clearPortrait;
/** A named group paints above the flying photo; the root snapshot would sit below it. */
const titleAbove = () => flyAs(view.querySelector('.hero h1'), 'hero-title');
/** Names a part of the flight from page to page; without a name it is over. The class is for shelf.css: a :has() that looks inside style would have the browser go over the whole page again at every style that changes, also of what merely moves. */
function flyAs(el, name = '') { if (!el) return; el.style.viewTransitionName = name; el.classList.toggle('vt', Boolean(name)); }
/** The rest of an early page. The banner, the cover (it may still be flying) and the title element stay as they are. */
function fillEarly(page) {
  const t = document.createElement('template'); t.innerHTML = page.body.__raw;
  const old = view.querySelector('.hero'), now = t.content.querySelector('.hero');
  const h1 = old.querySelector('h1'), top = h1.offsetTop;
  if (h1.textContent !== page.title) h1.textContent = page.title;
  while (h1.nextSibling) h1.nextSibling.remove();
  const rest = [...now.querySelector('h1').parentElement.children].slice(1);
  h1.after(...rest); h1.parentElement.removeAttribute('aria-busy');
  while (old.nextSibling) old.nextSibling.remove();
  while (now.nextSibling) view.append(now.nextSibling);
  if (reduced()) return;
  for (const el of rest) el.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: 'ease-out' });
  if (h1.offsetTop !== top) h1.animate([{ translate: `0 ${top - h1.offsetTop}px` }, { translate: '0 0' }], { duration: 300, easing: 'cubic-bezier(.16,1,.3,1)' }); // more lines than expected next to the cover
}
/** The hero starts with the small picture that is on screen already; the sharp one takes its place as soon as it is there. */
function sharpen(pic, small) {
  const img = pic.querySelector('img'), sharp = img.cloneNode();
  img.src = small; img.classList.add('on', 'i'); sharp.classList.add('on', 'i');
  sharp.decode().then(() => { img.after(sharp); requestAnimationFrame(() => img.remove()); }, () => {});
}
/** Settings lies to the right, where the red pill flies to: the old page moves off to the other side while the new one loads. Part by part around glass (see glassSafe); the photo banner has its own farewell. */
function leaveView(dir) {
  const glass = new Set(glassIn(view));
  (function walk(n) { for (const c of n.children) {
    if (c.matches('.banner')) continue;
    if (!glass.has(c) && [...glass].some((g) => c.contains(g))) walk(c); else c.animate([{ translate: '0 0' }, { /* from its own opacity: the arrows of a row are mostly hidden */ opacity: 0, translate: `${dir * -36}px 0` }], { duration: 110, easing: 'ease-in', fill: 'forwards' }); // picks up speed, the new page slows down
  } })(view);
  return new Promise((done) => setTimeout(done, 120)); // all the way: while the new page is built nothing can move, and a half-faded page would stand still
}
/** Settings comes in from the right in layers: the title first, the menu after it, the window from furthest away. */
function enterSettings() {
  const page = view.querySelector('.sset'), card = page && [...page.querySelectorAll('.sec.card')].find((c) => c.offsetParent);
  if (!page) return;
  page.style.animation = 'none'; // not also the general entrance
  const nav = page.querySelector('.snav');
  [[page.querySelector('.ttl'), 48], [nav, 80], [page.querySelector('.sback'), 80], [card, 140]].forEach(([el, x], k) => {
    const t = { delay: k * 20, fill: 'backwards' };
    el?.animate([{ transform: `translateX(${x}px)` }, { transform: 'none' }], { ...t, duration: 480, easing: 'cubic-bezier(.16,1,.3,1)' });
    for (const n of el === nav ? nav.children : el ? [el] : []) n.animate([{ opacity: 0 }, { opacity: 1 }], { ...t, duration: 180, easing: 'ease-out' }); // the menu part by part: its highlight is glass
  });
}
/** The date in the day button moves along with the page: the old one leaves on one side, the new one comes in from the other. */
function slideDay(before, dir) {
  const btn = view.querySelector('#calbtn'), now = btn?.querySelector('span');
  if (!now || reduced()) return;
  const t = { duration: 320, easing: 'cubic-bezier(.16,1,.3,1)' }, old = before.span, x = now.offsetLeft, width = btn.offsetWidth;
  old.setAttribute('aria-hidden', 'true');
  Object.assign(old.style, { position: 'absolute', left: x + 'px', top: now.offsetTop + 'px', whiteSpace: 'nowrap', pointerEvents: 'none' });
  btn.append(old);
  old.animate([{ opacity: 1, transform: 'none' }, { opacity: 0, transform: `translateX(${dir * -12}px)` }], { duration: 90, easing: 'ease-in', fill: 'forwards' }).finished.then(() => old.remove(), () => {});
  now.animate([{ opacity: 0, transform: `translateX(${dir * 14}px)` }, { opacity: 1, transform: 'none' }], { ...t, delay: 70, fill: 'backwards' }); // after the old one: two dates through each other cannot be read
  if (width !== before.width) btn.animate([{ width: before.width + 'px' }, { width: width + 'px' }], t); // a longer date: the next button glides along instead of jumping
}
let navToken = 0;
let shown = location.pathname; // the page on screen: going back flies its cover into the tile that led to it
let segPrev = null;
/** opts.quiet: stay on the current page while loading (no skeleton); opts.morph: the cover element that grows into the detail page. */
let tinted; // the picture the page colour comes from
let leaving = null; // the window Settings → Pictures, on the way to another page
async function render(path, scroll = 0, enter = true, dir = 0, opts = {}) {
  const token = ++navToken, asks = track();
  if (path !== shown) leaving = pictures(); // goes when the new page is there, also when you are back before that
  lightTab(path);
  clearPortrait?.(); clearPortrait = null;
  const prevThumbs = segPrev; segPrev = null; // belongs to this render only; a render that gets overtaken must not leave it behind
  const hit = ROUTES.map(([re, fn]) => [path.match(re), fn]).find(([m]) => m);
  let page;
  const failed = (e) => ({ title: tr('Error'), body: html`<h1 class="ttl">${tr('Something went wrong')}</h1><p class="muted">${e.message}</p><button class="btn" type="button" id="retryBtn" style="margin-top:14px">${tr('Try again')}</button>`, after: () => $('#retryBtn').addEventListener('click', () => render(path)) });
  const flies = document.startViewTransition && !reduced(), early = opts.morph && !opts.name && !opts.pop && isDetail(path) ? earlyPage(path, opts.morph, titles.get(path)) : null;
  const toCog = path !== shown && (path === '/settings' || shown === '/settings') && !reduced() && !opts.still && !opts.morph, left = toCog && leaveView(path === '/settings' ? 1 : -1);
  const wait = (opts.quiet || opts.morph) && !toCog ? 0 : setTimeout(() => { if (token === navToken) view.innerHTML = skeleton(path).__raw; }, 180); // only for slow pages
  try {
    const load = hit?.[1](hit[0]);
    if (early) { // no answer in a blink: open the page with what is known, the rest follows below
      early.rest = load.catch((e) => (e instanceof AuthError ? null : failed(e)));
      page = await Promise.race([load, new Promise((r) => setTimeout(r, 60, early))]);
    } else page = hit ? await load : { title: tr('Not found'), body: html`<h1 class="ttl">${tr('Not found')}</h1><p class="muted">${tr('This page does not exist.')} <a href="/" style="text-decoration:underline">${tr('Back to home')}</a></p>` };
  } catch (e) {
    clearTimeout(wait);
    if (e instanceof AuthError) { leaving?.remove(); leaving = null; return; } // the login screen is already open (see onAuth)
    page = failed(e);
  }
  clearTimeout(wait);
  if (left) await left;
  if (token !== navToken) return;
  menuClear(); clearObs(); // listeners & observers of the previous page
  const hero = () => view.querySelector(opts.name ? '.hero h1' : '.hero .sl, .hero .av'); // opts.name: an artist name grows into the title
  const pic = !opts.back && opts.morph?.querySelector('img');
  /** The picture on screen that can fly while the sharp one loads. A name has none, and a song can have another picture than its album. */
  const small = () => (page.tint && pic?.naturalWidth && pic.currentSrc.includes(`/img/${encodeURIComponent(page.tint)}/`) ? pic.currentSrc : '');
  let ready = false; // the sharp cover is in
  const commit = () => {
    const chosen = dir && dayDir(shown, path) ? view.querySelector('#calbtn') : null, before = chosen && { span: chosen.querySelector('span'), width: chosen.offsetWidth };
    const was = shown; shown = path; if (page.title) titles.set(path, page.title);
    if (path !== was && !opts.swiped) farewell(view.querySelector(':scope>.banner'));
    const prev = cameFrom.get(path), back = page.back && prev && prev !== path ? [prev, titles.get(prev) || page.back[1]] : page.back;
    leaving?.remove(); leaving = null;
    document.querySelectorAll('#app > :not(#view)').forEach((el) => { el.inert = false; }); // the edit window may have been left open
    view.innerHTML = (back ? html`<a class="back" href="${back[0]}" data-back>${ic('back')}${back[1]}</a>`.__raw : '') + page.body.__raw;
    if (!ready && small()) sharpen(hero(), small());
    chrome(path, page.title);
    reveal(view);
    placeAll(segs(view), (g, k) => k, (k) => prevThumbs?.[k]);
    rails(opts.pop);
    view.classList.remove('enter', 'slide', 'm', 'nm', 'hold');
    view.classList.toggle('fromleft', Boolean(toCog && path !== '/settings'));
    if (opts.hold) view.classList.add('hold');
    view.classList.toggle('still', Boolean(opts.still)); // going back: the page is simply there again, only the cover flies home
    if (opts.name && !opts.back) view.classList.add('nm'); // the photo scales in while the name flies to the title
    if (dir) { view.style.setProperty('--dx', dir * 56 + 'px'); void view.offsetWidth; view.classList.add('slide'); }
    else if (enter && !opts.still) { void view.offsetWidth; view.classList.add('enter'); if (opts.morph) view.classList.add('m'); } // 'm': the hero must not fade in while the cover flies to it
    if (before) slideDay(before, dir);
    anim.still = Boolean(opts.still); page.after?.(); anim.still = false;
    keepList(path);
    if (toCog && path === '/settings') enterSettings();
    if ((enter || dir) && !opts.still && !opts.hold) { countUp(view); stagger(view); } // hold: the totals did not change, so they do not count up again
    glassSafe(view);
    window.scrollTo(0, scroll);
    if (enter) {
      const h1 = view.querySelector('h1');
      if (h1 && !$('#scrim').classList.contains('open')) { h1.tabIndex = -1; h1.focus({ preventScroll: true }); }
      if (page.title) announce(path === '/' ? tr('Home page') : page.title);
    }
    if (page.tint !== tinted) { tinted = page.tint; document.body.classList.remove('tinted'); document.body.style.removeProperty('--tint-target'); } // never the colour of the page before
    if (opts.swiped) { // the phone already showed this page: its colours are simply there too
      document.documentElement.classList.add('swiped');
      requestAnimationFrame(() => requestAnimationFrame(() => document.documentElement.classList.remove('swiped')));
    }
    setAmbient(); // the ambient background (ambient.js), the same on every page
    tintOf(page.tint).then((c) => { if (c && token === navToken) { document.body.style.setProperty('--tint-target', c); document.body.classList.add('tinted'); } });
  };
  /** After an early page: the real one, once its data is in. */
  const fill = async () => {
    if (!page.early) return;
    const { tint } = page, full = await page.rest;
    if (!full || token !== navToken) return;
    page = full;
    if (page.tint !== tint) { enter = false; commit(); return; } // the song had another picture than its album, or there is no page
    titles.set(path, page.title); document.title = `${page.title} · Playtrail`;
    const named = view.querySelector('h1').textContent === page.title;
    fillEarly(page); reveal(view); rails(false, opts.pop); page.after?.(); countUp(view); stagger(view); glassSafe(view);
    if (!named) announce(page.title);
  };
  // forward: the tile's cover grows into the hero. back (opts.back = the page we leave): the hero shrinks into that tile.
  const from = opts.morph || (opts.back && hero());
  let medal = null; // the podium number flies back with its cover: [element, first and last place]
  const landing = () => (opts.back ? (opts.name ? nameIn : coverIn)(opts.back, path) : hero());
  if (from && flies) {
    const big = !opts.back && page.tint && new Image();
    if (big) { big.src = `/img/${encodeURIComponent(page.tint)}/640`; ready = await Promise.race([big.decode().then(() => true, () => false), new Promise((r) => setTimeout(r, small() ? 30 : 250, false))]); if (token !== navToken) return; } // the small one can fly (sharpen); without it the sharp one must be ready when it lands
    document.querySelectorAll('.vt').forEach((x) => flyAs(x)); // a quick second click left one behind
    const image = from.querySelector('img'), near = inSight(from); // out of view: only the other end is named, and that one comes up in its own place (app.css)
    const start = near && image?.naturalWidth && (from.closest('.yposter') || (opts.back && path.startsWith('/year'))) ?
      portraitFrame(from, image) : null;
    if (start && from.closest('.yposter')) flyAs(from.nextElementSibling, 'month-caption');
    if (start && opts.back) titleAbove(); // the shrinking photo passes under the artist name, not over it
    const a = from.getBoundingClientRect();
    const disc = near && opts.back ? recordAt(from.parentElement) : null; let slide = null; // the record slides into its sleeve on the way back
    if (near) flyAs(from, 'hero');
    const bars = [[$('.top'), 'topbar'], [$('#tabbar'), 'tabbar']];
    if (!from.closest('#picbox')) bars.forEach(([bar, name]) => { flyAs(bar, name); }); // the cover flies under the bars at the top and the bottom
    const vt = document.startViewTransition(() => {
      flyAs(from);
      if (token !== navToken) return;
      commit();
      const h = landing();
      if (!h || !inSight(h)) return;
      flyAs(h, 'hero');
      if (h.closest('#picbox')) bars.forEach(([bar]) => flyAs(bar)); // they lie behind that window
      if (disc) {
        const c = h.getBoundingClientRect(), at = (x, y, k) => `translate(${x - disc.size / 2}px,${y - disc.size / 2}px) scale(${k})`;
        slide = [at(disc.x, disc.y, 1), at(c.x + c.width / 2, c.y + c.height / 2, c.width / a.width)];
      }
      const no = near && opts.back && h.parentElement.matches('.cpimage') && h.parentElement.querySelector(':scope>b');
      if (no) {
        const c = h.getBoundingClientRect(), m = no.getBoundingClientRect(), k = a.width / c.width; // as far below the big cover as below the small one
        flyAs(no, 'medal');
        medal = [no, `translate(${a.x + a.width / 2 + (m.x + m.width / 2 - c.x - c.width / 2) * k - m.width / 2}px,${a.y + a.height / 2 + (m.y + m.height / 2 - c.y - c.height / 2) * k - m.height / 2}px) scale(${k})`, `translate(${m.x}px,${m.y}px)`];
      }
      if (start && (!opts.back || h.closest('.yposter')) && h.querySelector('img')?.src === image.src) {
        if (opts.back) flyAs(h.nextElementSibling, 'month-caption'); else titleAbove();
        clearPortrait = preparePortrait(image, start, portraitFrame(h, image));
      }
    });
    flight = vt; vt.finished.catch(() => {}).then(() => { if (flight === vt) { flight = null; bars.forEach(([bar]) => flyAs(bar)); } });
    const rest = vt.updateCallbackDone.then(fill, () => {});
    vt.ready.then(() => medal && document.documentElement.animate({ transform: medal.slice(1) }, { pseudoElement: '::view-transition-group(medal)', duration: 400, easing: 'cubic-bezier(.16,1,.3,1)', fill: 'both' })).catch(() => {}); // the same flight as group(hero) in app.css
    vt.ready.then(() => slide && document.documentElement.animate({ transform: slide }, { pseudoElement: '::view-transition-group(record)', duration: 400, easing: 'cubic-bezier(.16,1,.3,1)', fill: 'both' })).catch(() => {});
    await vt.finished.catch(() => {});
    flyAs(medal?.[0]);
    if (token === navToken) {
      const target = landing();
      flyAs(target);
      if (target?.closest('.yposter')) flyAs(target.nextElementSibling);
      flyAs(view.querySelector('.hero h1'));
      clearPortrait?.(); clearPortrait = null;
    }
    await rest;
  } else { commit(); await fill(); }
  if (token === navToken) freshen(path, [...asks], token);
}

let touchedAt = 0;
['pointerdown', 'keydown', 'scroll'].forEach((k) => addEventListener(k, () => { touchedAt = performance.now(); }, { capture: true, passive: true }));
/** Nobody is busy on the page: drawing it again now does not take anything away. */
const calm = () => !document.hidden && performance.now() - touchedAt > 800 && scrollY < 100
  && !document.querySelector('[aria-expanded=true],dialog[open],.sheet:not([hidden]),#scrim.open,html.wr-on')
  && !view.querySelector('input:focus,:focus-visible:not(h1)');
/** A page from memory is there at once. The server is asked again behind it, and only a changed answer draws the page once more. */
async function freshen(path, used, token) {
  if (path === '/') pollNow();
  if (!(await recheck(used))) return;
  while (token === navToken && !calm()) await new Promise((r) => setTimeout(r, 400));
  if (token !== navToken) return;
  const read = document.activeElement === view.querySelector('h1'); // a screen reader stays at the title
  anim.charts = false;
  render(path, scrollY, false, 0, { quiet: true, still: true }).finally(() => { anim.charts = true; if (read) { const h = view.querySelector('h1'); if (h) { h.tabIndex = -1; h.focus({ preventScroll: true }); } } });
}

/** The photo behind an artist or album stays behind the next page for a moment and dissolves into its background, instead of being gone in one frame. */
function farewell(photo) {
  document.querySelector('body>.banner')?.remove();
  const r = photo?.getBoundingClientRect();
  if (!r?.height || r.bottom < 0 || reduced()) return; // switched off, or scrolled out of sight
  photo.style.cssText = `position:fixed;top:${r.top}px;height:${r.height}px;animation:none`;
  const mist = document.getElementById('mist');
  if (mist) mist.after(photo); else document.body.prepend(photo); // over the ambient background, under the page
  photo.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 550, easing: 'cubic-bezier(.25,.6,.3,1)', fill: 'forwards' }).finished.catch(() => {}).then(() => photo.remove());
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
function rails(restore, back = restore) { // restore: back or forward, where the rows stood; a fresh render (another period) starts at the left
  railCtl?.abort(); railCtl = new AbortController();
  view.querySelectorAll('.scroll').forEach((sc, index) => {
    const inner = document.createElement('div'); inner.className = 'scroll-in'; inner.append(...sc.childNodes); sc.append(inner); // one layer moves instead of every tile separately
    const wrap = document.createElement('div'); wrap.className = 'rail';
    sc.replaceWith(wrap); wrap.append(sc);
    const mk = (dir) => { const b = document.createElement('button'); b.type = 'button'; b.className = 'rail-b ' + (dir < 0 ? 'l' : 'r'); b.setAttribute('aria-label', tr(dir < 0 ? 'Previous' : 'Next')); b.innerHTML = ic(dir < 0 ? 'back' : 'next').__raw; b.addEventListener('click', () => sc.scrollBy({ left: dir * sc.clientWidth * 0.8, behavior: reduced() ? 'auto' : 'smooth' })); return b; };
    wrap.append(mk(-1), mk(1));
    const upd = () => { wrap.classList.toggle('at-start', sc.scrollLeft < 4); wrap.classList.toggle('at-end', sc.scrollLeft + sc.clientWidth >= sc.scrollWidth - 4); };
    crate(sc, inner, back ? history.state?.crates?.[index] : undefined, railCtl.signal); // first: it gives the row its width
    if (restore && history.state?.railPositions?.[index]) sc.scrollLeft = history.state.railPositions[index];
    let still;
    sc.addEventListener('scroll', () => { upd(); sc.classList.add('moving'); clearTimeout(still); still = setTimeout(() => sc.classList.remove('moving'), 350); }, { passive: true }); addEventListener('resize', upd, { signal: railCtl.signal }); upd(); dragRail(sc, railCtl.signal);
  });
}

const isDetail = (p) => /^\/(album|artist)\/\d+$/.test(p);
const cameFrom = new Map(); // detail page -> page that opened it, for the back link
const titles = new Map(); // path -> page title, for the back link's label
const picked = new Map(); // "from|to" -> which of the covers linking to "to" was clicked on "from"
/** The window Settings → Pictures, when it is open: its covers and names fly to their page and back, like those on a page. */
const pictures = () => document.getElementById('picbox');
/** The cover on the current page that leads to href: the one clicked last time, else the first. */
function coverIn(href, from) {
  const links = [...(pictures() || view).querySelectorAll(`a[href="${href}"]`)].filter((a) => a.querySelector('.sl,.av'));
  return (links[picked.get(from + '|' + href)] || links[0])?.querySelector('.sl,.av') || null;
}
const viaName = new Set(); // "from|to": the artist page was opened from a name, so back and forward fly to that name
/** The artist name on the current page that leads to href: the one clicked last time, else the first. */
function nameIn(href, from) {
  const spans = (pictures() || view).querySelectorAll(`.by[data-artist="${href.split('/').pop()}"]`);
  return spans[picked.get(from + '|' + href + '|n')] || spans[0] || null;
}
let hIdx = history.state?.i ?? 0; // position in the browser history: tells back from forward on popstate
if (history.state?.i == null) history.replaceState({ i: 0 }, '');
history.scrollRestoration = 'manual'; // render() puts the scroll back itself; the browser doing it too moves the old page before the back animation
const trail = []; // pages we came from inside the app: "back" may only use history.back() when the previous page really is that one
/** From day to day in the history: a later day comes in from the right, an earlier one from the left. 0: not from day to day. */
const dayDir = (from, to) => { const day = /^\/history\/\d/; return !day.test(from) || !day.test(to) || from === to ? 0 : to < from ? -1 : 1; };
function navigate(path, push = true, opts = {}) {
  movedPages.delete(path);
  const dir = dayDir(location.pathname, path);
  if (push) {
    const here = location.pathname;
    // from day to day in the history: back still leads to where you opened the first day
    cameFrom.set(path, here.startsWith('/history/') && path.startsWith('/history/') ? cameFrom.get(here) || '/history' : here);
    trail.push(here); if (trail.length > 50) trail.shift(); scrollAt.set(here, scrollY); delete state.kept[path]; // a new visit starts small; back and forward keep it
    history.pushState({ ...opts.state, i: ++hIdx }, '', path);
  }
  return render(path, 0, true, dir, dir ? { ...opts, quiet: true } : opts);
}

/** Home and the charts share the chosen period. Each step in the history remembers its own, so back shows the one you left there. */
const listed = (path) => path === '/' || path === '/charts';
const keepList = (path) => { if (listed(path) && path === location.pathname) history.replaceState({ ...history.state, list: { period: state.period, tab: state.tab } }, ''); };
function ownList() {
  const l = listed(location.pathname) && history.state?.list;
  if (l && PERIODS.some(([k]) => k === l.period)) { state.period = l.period; state.tab = l.tab; }
}

/** What builds this page; it also puts its answers in memory. Never for the settings: those must be up to date. */
const pageFor = (path) => { const [m, fn] = ROUTES.map(([re, f]) => [path.match(re), f]).find(([x]) => x) || []; return m && path !== '/settings' ? async () => fn(m) : null; };
/** A finger on a link: its page is fetched while the tap still goes on. On a cover it waits a moment, because a scroll starts there too. */
let aheadTimer;
function ahead(e) {
  clearTimeout(aheadTimer);
  const a = e.button ? null : e.target.closest?.('a[href^="/"],[data-artist]'); if (!a) return;
  const path = a.dataset.artist ? '/artist/' + a.dataset.artist : a.getAttribute('href');
  aheadTimer = setTimeout(() => {
    if (path === location.pathname) return;
    if (path === '/settings') { import('./settings.js').then((m) => m.askEarly()).catch(() => {}); return; } // never from memory
    pageFor(path)?.().catch(() => {}); // the tap itself shows what went wrong
    const src = isDetail(path) && a.querySelector('.sl img,.av img')?.getAttribute('src');
    if (src) new Image().src = src.replace(/^(\/img\/[^/]+)\/\d+$/, '$1/640'); // the sharp cover it opens with
  }, a.closest('.tabbar,.nav,.libseg,.back') ? 0 : 60);
}
addEventListener('pointerdown', ahead, { passive: true });
addEventListener('pointercancel', () => clearTimeout(aheadTimer), { passive: true });

/** Day/Week/Month and Artists/Tracks/Albums: same page, the scroll position stays, no intro animation. */
function switchView(change) {
  segPrev = segs(view).map(measure);
  const f = document.activeElement?.closest?.('.seg :is([data-per],[data-tab]),[data-rise]'), at = f && ['per', 'tab', 'rise'].find((k) => k in f.dataset), refocus = f && (at === 'rise' ? '[data-rise]' : `[data-${at}="${f.dataset[at]}"]`); // Compare turns into its ✕, and back
  change?.();
  delete state.kept['/charts']; // another list starts at the top again
  anim.charts = false;
  return render(location.pathname, scrollY, false, 0, { quiet: true }).finally(() => { anim.charts = true; if (refocus) view.querySelector(refocus)?.focus({ preventScroll: true }); }); // keyboard focus stays on the chosen tab
}

/** What changes with another period or category comes in from the side you moved to; the rest of the page stays put. */
function slideIn(dir) {
  if (reduced()) return;
  const nth = new Map(); // each list counts for itself, so the albums do not wait for the lists above them
  view.querySelectorAll('.lead, .stats, .cpentry, .cols .row, .cols .empty, .scroll .tile, .tabs + div .row, .tabs + div > .empty, .cphero, .cpline, .cpwrap > .void').forEach((el) => {
    const r = el.getBoundingClientRect();
    if (r.top > innerHeight || r.bottom < 0) return; // off screen: nothing to see
    const n = nth.get(el.parentElement) || 0;
    nth.set(el.parentElement, n + 1);
    // a cover's box must not move: the scroll row would snap along with it and stay crooked
    for (const part of el.classList.contains('tile') ? el.children : [el]) part.animate([{ opacity: 0, translate: dir * 16 + 'px 0' }, { opacity: 1, translate: '0 0' }], { duration: 380, delay: Math.min(n, 7) * 24, easing: 'cubic-bezier(.16,1,.3,1)', fill: 'backwards' });
  });
  countUp(view);
  glassSafe(view);
}
/** All charts under the heatmap only when the stats line is free there; else it goes under the stats. */
let spotRO;
function chartsSpot(top) {
  spotRO?.disconnect();
  if (!top?.querySelector('.hcharts')) return;
  const place = () => { const lg = top.querySelector('.col-r .legend'), st = top.querySelector('.stats'); if (lg && st) top.classList.toggle('lowcharts', st.getBoundingClientRect().top < lg.getBoundingClientRect().bottom + 6); };
  spotRO = new ResizeObserver(place); spotRO.observe(top); place();
}
const side = (order, from, to) => (order.indexOf(to) < order.indexOf(from) ? -1 : 1);

followPointer();
document.addEventListener('click', (e) => {
  if (e.target.closest('[data-android-connect]')) { e.preventDefault(); window.PlaytrailAndroid.connectMusic(); return; }
  const love = e.target.closest('[data-love]');
  if (love) { toggleLove(love); return; }
  const dayCell = e.target.closest('[data-day],[data-ym]'); // a day in the heatmap or a month in an artist's chart
  if (dayCell) {
    if (lastPtr === 'touch' && armed !== dayCell) { armed = dayCell; const r = dayCell.getBoundingClientRect(); showTip(dayCell.dataset.tip + ' · ' + tr('tap again'), r.left + r.width / 2, r.top); clearTimeout(tipTimer); tipTimer = setTimeout(hideTip, 3500); return; } // a 10 px square: look first, open on the second tap
    armed = null; $('#tip').style.opacity = 0;
    if (dayCell.dataset.ym) { const [y, m] = dayCell.dataset.ym.split('-'); navigate('/year/' + y, true, { state: { yearMonth: m - 1 } }); return; }
    navigate('/history/' + dayCell.dataset.day); return;
  }
  const per = e.target.closest('[data-per]');
  if (per?.classList.contains('on') || e.target.closest('[data-tab]')?.classList.contains('on')) return; // already showing that
  if (per) { // the library keeps its own period: a week chosen on Home must not shrink your whole library
    const lib = Boolean(view.querySelector('#tiles')), key = lib ? 'libPeriod' : 'period';
    const dir = side(PERIODS.map(([k]) => k), state[key], per.dataset.per);
    switchView(() => { state[key] = per.dataset.per; if (lib) delete state.kept[location.pathname]; ls.set(lib ? 'playtrail-library-period' : 'playtrail-period', state[key]); }).then(() => slideIn(dir)); return; }
  const tab = e.target.closest('[data-tab]');
  if (tab) { const dir = side(['artist', 'album', 'track'], state.tab, tab.dataset.tab); switchView(() => { setRanking(tab.dataset.tab); }).then(() => slideIn(dir)); return; }
  const rise = e.target.closest('[data-rise]');
  if (rise) { const on = rise.dataset.rise === 'on'; if (on !== state.rise) switchView(() => { state.rise = on; }).then(() => slideIn(on ? 1 : -1)); return; }
  const wr = e.target.closest('[data-wrap]');
  if (wr) {
    const from = wr.getBoundingClientRect(); // the story opens up out of the pill
    document.documentElement.classList.add('wgrow'); // hidden until it starts growing, so it never flashes in at full size
    import(editionOf(wr.dataset.wrap) === 'classic' ? './wrapclassic.js' : './wrapped.js').then((m) => m.openWrap(wr.dataset.wrap)).then(() => growFrom(from)).catch(() => toast(tr('Could not load your Rewind'))).finally(() => document.documentElement.classList.remove('wgrow'));
    return;
  }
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
  if (a.classList.contains('ycta')) state.rewindHint = true; // the Year overview then points at its Rewind button
  if (href === location.pathname) { scrollTo({ top: 0, behavior: reduced() ? 'auto' : 'smooth' }); return; } // the page you are on (its tab, the logo on Home): back to the top, nothing reloads
  if (isDetail(href) && !a.querySelector('.sl,.av') && trail.at(-1) === href) { history.back(); return; } // album → the artist you came from: the same way back, the cover flies into its tile
  if (href === '/charts') state.at = ''; // from elsewhere the charts open at now; back and forward keep the chosen period
  if (href === '/charts' && ['/artists', '/albums', '/tracks'].includes(location.pathname)) setRanking(location.pathname.slice(1, -1));
  if (a.closest('.libseg')) segPrev = segs(view).map(measure); // the thumb glides to the new tab
  if (a.hasAttribute('data-back')) {
    if (trail.at(-1) === href) { history.back(); return; } // popstate takes it off the trail
    navigate(href); cameFrom.delete(href); return; // going back is not a new origin: the page keeps its normal back link
  }
  if (href === '/settings' && a.dataset.to) { import('./settings.js').then((m) => m.openSettings(a.dataset.to, () => navigate(href))); return; } // one part
  const cover = isDetail(href) && a.querySelector('.sl,.av');
  if (cover && a.closest('.scroll')) {
    const railPositions = [...view.querySelectorAll('.scroll')].map(sc => sc.scrollLeft);
    const crates = [...view.querySelectorAll('.scroll')].map((sc) => Number(sc.dataset.open ?? -1)); // which sleeve faced you (crate.js)
    history.replaceState({...history.state, railPositions, crates}, '');
  }
  if (cover) viaName.delete(location.pathname + '|' + href);
  if (cover) picked.set(location.pathname + '|' + href, [...view.querySelectorAll(`a[href="${href}"]`)].filter((x) => x.querySelector('.sl,.av')).indexOf(a));
  navigate(href, true, cover ? { morph: cover } : {}).then(() => { if (a.dataset.to) document.getElementById(a.dataset.to)?.scrollIntoView(); });
});
addEventListener('popstate', (e) => { // back/forward: the same intro animations as a click, at the old scroll position
  ownList();
  const now = movedPages.get(location.pathname);
  if (now) { trail.forEach((p, k) => { if (p === location.pathname) trail[k] = now; }); history.replaceState(history.state, '', now); }
  chartsFromUrl();
  const swiped = Boolean(e.hasUAVisualTransition); // swiped from the edge: the phone slid the page in itself, so no animation of ours on top
  const i = history.state?.i ?? 0, fwd = i > hIdx; hIdx = i;
  if (fwd) trail.push(shown); else if (trail.at(-1) === location.pathname) trail.pop(); else trail.length = 0;
  if (shown === location.pathname && shown.startsWith('/year')) { // the same year: a month opens or closes
    const scroll = stay ? scrollY : history.state?.scroll ?? scrollY; stay = false;
    if (swiped) { render(location.pathname, scroll, false, 0, { quiet: true, still: true, pop: true, swiped }); return; }
    slideMonth(fwd ? 1 : -1, scroll, true); return;
  }
  stay = false;
  // forward to an album: the cover grows out of the tile again; back: it shrinks into the tile you clicked
  const name = viaName.has(fwd ? shown + '|' + location.pathname : location.pathname + '|' + shown);
  const morph = fwd && isDetail(location.pathname) && !swiped && !reduced() ? (name ? nameIn : coverIn)(location.pathname, shown) : null;
  const back = !fwd && !swiped && isDetail(shown) ? shown : '', still = Boolean(back) || swiped; // only leaving an album or artist page keeps the page still (its cover flies home); every other way back comes in like after a click
  const dir = swiped ? 0 : dayDir(shown, location.pathname);
  scrollAt.set(shown, scrollY);
  anim.charts = fwd; // bars do not grow again either
  render(location.pathname, scrollAt.get(location.pathname) ?? 0, true, dir, morph ? { quiet: true, morph, name, pop: true } : { quiet: true, back, name, still, swiped, pop: true }).finally(() => { anim.charts = true; });
});

let lastPtr = '', armed = null;
addEventListener('pointerdown', (e) => { lastPtr = e.pointerType; if (!e.target.closest?.('[data-day],[data-ym]')) armed = null; }, true);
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
const hideTip = () => { clearTimeout(tipTimer); if (tip.style.opacity !== '0') tip.style.opacity = 0; }; // runs on every scroll and every move of the mouse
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
/** Gives every row a running index; the CSS turns it into a 30 ms stagger, on Home starting with what plays now.
 *  Rows past the tenth share the last delay, so a long list does not keep trickling in but none pops in early. */
function stagger(root) {
  root.querySelectorAll('.list').forEach((list) => list.querySelectorAll(':scope > .row, :scope > .run, :scope > #nowslot > .row').forEach((r, i) => r.style.setProperty('--i', Math.min(i, 10))));
  // Recently played on Home waits for its place on the page, or its rows are there before the heading and the parts above
  const recents = root.querySelector(':scope > .recents');
  if (recents) recents.style.setProperty('--at', Math.min([...root.children].indexOf(recents), 5) * 40 + 'ms');
  // .st blocks (history, charts) count on through day headings and lists, so they come in as one wave like Tracks
  root.querySelectorAll('.st').forEach((box) => box.querySelectorAll('.dayh, .list > .row, .list > .run').forEach((r, i) => r.style.setProperty('--i', Math.min(i, 10))));
}

/** Whole numbers in the facts and stats count up from 0 when a page opens (not with reduced motion). */
function countUp(root) {
  if (reduced()) return;
  const all = [...root.querySelectorAll('.facts b, .stats b, .lead [data-count]')].map((b) => {
    const t = b.textContent.trim();
    return [b, /^\d{1,3}([.,\s]\d{3})+$|^\d+$/.test(t) ? Number(t.replace(/[.,\s]/g, '')) : 0, b.offsetWidth];
  });
  all.forEach(([b, to, width]) => { // all measured first (see placeAll)
    if (to < 2) return;
    const t0 = performance.now(), D = Math.min(600, 300 + String(to).length * 60);
    b.style.minWidth = width + 'px'; // the words next to it must not shift while counting
    b.textContent = '0';
    const step = (now) => {
      const p = Math.min(1, (now - t0) / D);
      b.textContent = fmtNum(Math.round(to * (1 - (1 - p) ** 3)));
      if (p < 1) requestAnimationFrame(step);
      else b.style.minWidth = '';
    };
    requestAnimationFrame(step);
  });
}

/** Which listens a row on Home stands for: the oldest one names it, the count says whether it changed. */
const stamp = (el, g) => { el.dataset.g = g[g.length - 1].trackId + '/' + g[g.length - 1].ts; el.dataset.n = g.length; el.dataset.img = g[0].image || ''; };

/** A row opens up or folds away, so what is under it slides instead of jumping. */
function grow(el, open = true) {
  const full = { height: el.offsetHeight + 'px', opacity: 1 }, none = { height: '0px', minHeight: '0px', paddingTop: '0px', paddingBottom: '0px', opacity: 0 };
  if (!open) { el.dataset.gone = '1'; el.inert = true; }
  if (reduced()) { if (!open) el.remove(); return; }
  el.style.overflow = 'hidden';
  const a = el.animate(open ? [none, full] : [full, none], { duration: 450, easing: 'cubic-bezier(.3,.7,.2,1)', fill: open ? 'none' : 'forwards' });
  a.onfinish = () => { if (open) el.style.overflow = ''; else el.remove(); };
}
/** A fading block cuts the blur of the glass inside it (the browser blurs only what is inside the faded block), so the glass
 *  would snap in at the end. Such a block keeps its movement but drops the fade, and its parts fade one by one instead: each
 *  glass surface fades as a whole, which keeps its blur. */
const isGlass = (el) => getComputedStyle(el).backdropFilter !== 'none';
/** Every selector in the stylesheets that makes something glass, so glassSafe() only looks at those elements instead of at all of them. */
let glassSel;
function glassIn(root) {
  if (!glassSel) {
    const found = new Set(), read = (rules) => { for (const r of rules) { if (r.selectorText && /blur|var/.test(r.style.backdropFilter || r.style.webkitBackdropFilter || '') && !r.selectorText.includes('::')) found.add(r.selectorText); if (r.cssRules) read(r.cssRules); } };
    for (const s of document.styleSheets) { try { read(s.cssRules); } catch { /* added by a browser extension: not ours to read */ } }
    glassSel = [...found].join(',');
  }
  return [...root.querySelectorAll(glassSel)].filter(isGlass);
}
function glassSafe(root) {
  if (document.documentElement.dataset.blur === 'off') return; // nothing is glass
  const moving = root.getAnimations({ subtree: true }).filter((a) => a.effect?.target && !a.effect.pseudoElement);
  if (!moving.length) return; // the page is simply there: no need to look every part up
  const glass = new Set(glassIn(root)), around = new Set(); // around: every element with glass somewhere inside it
  for (const g of glass) for (let p = g.parentElement; p && p !== root && !around.has(p); p = p.parentElement) around.add(p);
  if (!glass.size) return;
  for (const a of moving) {
    const el = a.effect.target;
    if (!around.has(el) || glass.has(el)) continue;
    const kf = a.effect.getKeyframes();
    if (!kf.some((k) => 'opacity' in k)) continue;
    a.effect.setKeyframes(kf.map(({ opacity, computedOffset, ...k }) => k));
    const t = a.effect.getComputedTiming(), ease = kf[0].easing || 'linear';
    const fade = (n) => n.animate({ opacity: 0, offset: 0 }, { duration: t.duration, delay: t.delay, easing: ease, fill: 'backwards' });
    const keep = view.classList.contains('hold'); // another month: the glass stays put, only what is around it fades
    (function walk(n) { for (const c of n.children) glass.has(c) ? (keep || fade(c)) : !around.has(c) ? fade(c) : walk(c); })(el);
  }
}
const fadeIn = (el) => el?.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 320, easing: 'ease-out' });

/** The "Now" card and the list change in the same frame; returns true when nothing older is left to show.
 *  card: the track that plays changed. mark: false for "Load more", which animates itself. */
async function addFresh(slot, force = false, mark = true, card = false) {
  let h = null;
  try { h = await get('history?limit=' + (state.recentLimit || 40), true); } catch { /* the card still changes */ }
  if (slot !== $('#nowslot')) return false;
  const old = card ? slot.firstElementChild : null;
  if (card) {
    slot.innerHTML = nowCard(state.now).__raw; reveal(slot);
    if (old) fadeIn(slot.firstElementChild); else if (slot.firstElementChild) grow(slot.firstElementChild);
  }
  const gone = old && !state.now; // the card left: the finished track takes its place
  const fold = () => { if (!gone) return; slot.after(old); grow(old, false); };
  if (!h?.items.length || !(force || h.items.some((p) => p.ts > state.recentTs))) { fold(); return false; }
  const all = runs(notNow(h.items, state.now)), n = state.recentN || 8, gs = all.slice(0, n);
  const was = mark ? state.recentTs : Infinity;
  state.recentTs = h.items[0].ts;
 
  const list = slot.parentElement, tmp = document.createElement('div');
  const have = new Map([...list.querySelectorAll(':scope > [data-g]:not([data-gone])')].map((r) => [r.dataset.g, r]));
  let ref = slot, swapped = false;
  gs.forEach((g, i) => {
    tmp.innerHTML = recentRow(g).__raw;
    let el = tmp.firstElementChild;
    stamp(el, g);
    const prev = have.get(el.dataset.g); have.delete(el.dataset.g);
    let added = false;
    if (prev && +prev.dataset.n === g.length) { // the same row stays, only its "5 min ago" moves on: no flashing covers
      prev.querySelector('.r').innerHTML = el.querySelector('.r').innerHTML;
      prev.querySelector('.love').replaceWith(el.querySelector('.love'));
      if (prev.dataset.img !== el.dataset.img) { prev.querySelector('.sl').replaceWith(el.querySelector('.sl')); prev.dataset.img = el.dataset.img; } // its cover came in
      el = prev;
    } else if (prev) {
      if (prev.classList.contains('open')) { el.classList.add('open'); el.querySelector('.runbtn').setAttribute('aria-expanded', 'true'); el.querySelector('.subs').inert = false; }
      prev.replaceWith(el);
      el.querySelector('.runbtn')?.animate([{ transform: 'scale(1.3)' }, { transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.3,1.5,.45,1)' });
    } else added = g[0].ts > was;
    if (ref.nextElementSibling !== el) ref.after(el);
    ref = el;
    if (!added) return;
    if (gone && i === 0) { swapped = true; fadeIn(el); } else grow(el);
  });
  have.forEach((r) => { if (mark) grow(r, false); else r.remove(); }); // fell off the end
  if (!swapped) fold();
  reveal(list);
  return all.length <= n && (h.items.length < state.recentLimit || state.recentLimit >= 200); // true: nothing older left to show
}

/** The "Now" card is drawn again when this changes: another track, or its cover came in. */
const nowKey = (now) => (now ? `${now.albumId}|${now.title}|${now.image || ''}` : '');
let pollTimer = null, pollBusy = false, pollVer = null;
async function pollNow() {
  if (document.hidden || $('#app').hidden || pollBusy || !$('#nowslot') && !hasHearts()) return;
  pollBusy = true;
  try {
    const r = await api('now'), verChanged = r.ver !== pollVer;
    await syncHearts(r.hearts);
    if (!$('#nowslot')) return;
    state.now = r.now; pollVer = r.ver;
    const slot = $('#nowslot'), key = nowKey(state.now), changed = slot && slot.dataset.key !== key;
    if ((changed || verChanged) && $('#welcome')) { document.dispatchEvent(new Event('playtrail:refresh')); return; } // the first listen may be in
    if (changed) slot.dataset.key = key;
    if (slot && (changed || verChanged)) await addFresh(slot, changed, true, changed); // only when something changed: a track that stops playing comes back into the list
  } catch { /* transient poll errors are retried next interval */ }
  finally { pollBusy = false; }
}
function syncPoll() {
  clearInterval(pollTimer); pollTimer = null;
  if (!document.hidden && !$('#app').hidden) pollTimer = setInterval(pollNow, 3000);
}
document.addEventListener('visibilitychange', () => { syncPoll(); if (!document.hidden) pollNow(); });

/* navbar avatar */
function syncAvatar() {
  const btn = $('#avatarbtn'); if (!btn) return;
  const authed = Boolean(state.me?.authed);
  btn.hidden = !authed;
  if (!authed) { btn.innerHTML = ''; return; }
  btn.innerHTML = userAvatar(state.me, 128).__raw;
  reveal(btn);
  btn.setAttribute('aria-label', profileName(state.me) ? `${tr('Account')}: ${profileName(state.me)}` : tr('Account'));
  btn.title = profileName(state.me) || tr('Account');
}

/* login */
function showLogin(msg = '') {
  softIn(); forget(); ls.set('playtrail-in', '');
  $('#app').hidden = true;
  dropPictures(); // the session ended (logged out, expired or revoked): no covers may stay behind
  syncPoll();
  const box = $('#login');
  if (!box.hidden && !msg) return; // several requests failed at once: one login screen is enough
  box.hidden = false;
  document.body.classList.remove('tinted'); setAmbient(); // the background of every page, in the colour of the theme
  box.classList.remove('split'); // coverWall puts it back when there are covers
  const canCancel = Boolean(state.me && !state.me.gate);
  const multi = Boolean(state.me?.multi);
  box.innerHTML = html`<form><h1><img class="lg-l" src="/icons/logo-light.svg" alt="Playtrail" width="126" height="26"><img class="lg-d" src="/icons/logo-dark.svg" alt="Playtrail" width="126" height="26"></h1><p class="lg-sub">${msg || tr('Log in to see your music.')}</p>
    ${multi ? html`<input class="field" name="username" placeholder="${tr('Username')}" autocomplete="username" autocapitalize="off" spellcheck="false" autofocus required aria-label="${tr('Username')}">` : ''}
    <div class="lg-pw"><input class="field" type="password" name="password" placeholder="${tr('Password')}" autocomplete="current-password"${multi ? '' : raw(' autofocus')} required aria-label="${tr('Password')}"><button class="lg-eye" type="button" aria-label="${tr('Show password')}" aria-pressed="false"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/><path class="lg-shut" d="M4 4l16 16"/></svg></button></div>
    <div class="lg-code" hidden><input class="field" name="code" inputmode="numeric" maxlength="16" placeholder="${tr('6 digits')}" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" aria-label="${tr('Code from your authenticator app')}"><button class="tbtn" type="button" id="lgrec">${tr('Use a recovery code')}</button><p class="lg-help" hidden>${tr('No codes left? The main user can switch two-step login off for you. Are you the main user? Restart the server with {setting}, log in and remove it again.', { setting: 'PLAYTRAIL_RESET_2FA=true' })}</p></div>
    <div class="err" role="alert"></div><button class="btn" type="submit">${tr('Log in')}</button>${state.me?.sso && !window.PlaytrailAndroid ? html`<button class="btn ghost" type="button" id="lgsso">${tr('Log in with {name}', { name: state.me.sso })}</button>` : ''}${canCancel ? html`<button class="btn ghost" type="button" id="loginCancel">${tr('Back')}</button>` : ''}</form>`.__raw;
  $('#loginCancel')?.addEventListener('click', () => { box.hidden = true; $('#app').hidden = false; syncPoll(); render(location.pathname, 0, false); });
  coverWall(box);
  const form = box.querySelector('form'), eye = box.querySelector('.lg-eye');
  form.password.addEventListener('input', () => { box.querySelector('.err').textContent = ''; });
  eye.addEventListener('click', () => {
    const show = eye.getAttribute('aria-pressed') !== 'true';
    eye.setAttribute('aria-pressed', show); form.password.type = show ? 'text' : 'password'; form.password.focus();
  });
  // two-step login: the password was right, now the code
  const codeBox = box.querySelector('.lg-code'), rec = box.querySelector('#lgrec'), sso = box.querySelector('#lgsso');
  const askCode = () => {
    form.querySelectorAll('.lg-pw,[name=username],#lgsso').forEach((x) => { x.hidden = true; });
    codeBox.hidden = false; form.code.required = true; box.querySelector('.lg-sub').textContent = tr('Enter the code from your authenticator app.');
    form.code.focus();
  };
  rec.addEventListener('click', () => {
    form.code.inputMode = 'text'; form.code.placeholder = 'XXXXX-XXXXX'; form.code.value = ''; rec.hidden = true; box.querySelector('.lg-help').hidden = false; box.querySelector('.err').textContent = '';
    box.querySelector('.lg-sub').textContent = tr('Enter one of your recovery codes. It works one time.'); form.code.focus();
  });
  form.code.addEventListener('input', () => {
    box.querySelector('.err').textContent = '';
    if (!rec.hidden && /^\d{6}$/.test(form.code.value.replace(/\s/g, ''))) form.requestSubmit(); // all there: no need to press the button
  });
  sso?.addEventListener('click', async () => {
    const free = () => { sso.disabled = false; sso.textContent = tr('Log in with {name}', { name: state.me.sso }); };
    sso.disabled = true; sso.textContent = tr('One moment…');
    try { location.assign((await api('oidc/start', { method: 'POST', body: { back: location.pathname } })).url); addEventListener('pageshow', free, { once: true }); } // pageshow: came back with the back button
    catch (err) { free(); box.querySelector('.err').textContent = err.message; }
  });
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const btn = form.querySelector('button[type=submit]'); if (btn.disabled) return;
    btn.disabled = true; btn.textContent = tr('One moment…');
    try { await api('login', { method: 'POST', body: { username: form.username?.value || '', password: form.password.value, code: form.code.value } }); if (multi) { await dropPictures(); return location.reload(); } /* maybe someone else: nothing of the last person may linger */ box.hidden = true; start(); }
    catch (err) {
      btn.disabled = false; btn.textContent = tr('Log in');
      if (err.need === 'code' && codeBox.hidden) { askCode(); return; } // not a mistake: the next step
      box.querySelector('.err').textContent = err.message;
      form.classList.remove('bad'); void form.offsetWidth; form.classList.add('bad'); // shake again on every wrong try
      if (codeBox.hidden) form.password.select(); else form.code.select();
    }
  });
}

// The login screen's slowly drifting wall of covers from everyone on this server (only pictures: see wall.go). None: just the form.
async function coverWall(box) {
  const n = await fetch('/api/v1/wall').then((r) => (r.ok ? r.json() : { n: 0 }), () => ({ n: 0 })).then((d) => d.n | 0);
  if (!n || box.hidden || box.querySelector('.lg-wall')) return;
  const tiles = Array.from({ length: 224 }, (_, i) => `<img src="/api/v1/wall/${(i % 112) % n}" alt="" decoding="async">`).join('');
  box.insertAdjacentHTML('afterbegin', `<div class="lg-wall" aria-hidden="true"><div>${tiles}</div></div>`);
  box.querySelector('.lg-wall').addEventListener('load', (e) => e.target.classList.add('in'), true); // fade each cover in once it is there
  box.classList.add('split');
}

// Footer: the version links to its release notes; a build without a version tag says nothing about it.
function footer(v) {
  const repo = 'https://github.com/limcrfudeag51/playtrail';
  const ver = /^v\d/.test(v || '') ? html`<a href="${repo}/releases/tag/${v}" target="_blank" rel="noopener">Playtrail ${v}</a>` : html`<span>Playtrail</span>`;
  $('#foot').innerHTML = html`${ver}<span aria-hidden="true">·</span><a href="${repo}" target="_blank" rel="noopener">${tr('Source code')}</a>`.__raw;
  if (state.me.admin && state.me.updates !== false) keepUpdatesOff().then((off) => { if (off) state.me.checks = false; if (state.me.checks) return checkUpdate().then((u) => $('#cog')?.classList.toggle('has-upd', Boolean(u?.newer))); }).catch(() => {}); // unreachable: ask again next time
}

// How it went at the login service (single sign-on, server/oidc.go), from ?sso= in the address.
const ssoSays = (how, name) => new Map([
  ['linked', tr('Linked. From now on you can log in with {name}.', { name })],
  ['taken', tr('This {name} login already belongs to another account here.', { name })],
  ['unknown', tr('This {name} login is not linked to an account here yet. Log in with your password and link it under Settings → Account.', { name })],
  ['denied', tr('{name} did not let you in, or you cancelled.', { name })],
  ['late', tr('That took too long, or it was started somewhere else. Try again.')],
  ['failed', tr('Something went wrong with {name}. Use your password for now; the server log has the reason.', { name })],
]).get(how) || '';

let firstPage;
async function start() {
  try {
    const sso = new URLSearchParams(location.search).get('sso');
    if (sso) history.replaceState(history.state, '', location.pathname);
    if (sso && location.pathname === '/settings') (await import('./settings.js')).openSettings('sso', () => {}); // back in the part it was started from
    const token = location.pathname === '/settings' && new URLSearchParams(location.search).get('token'); // back from last.fm, see lovedPart in settings.js
    if (token) { history.replaceState(history.state, '', location.pathname); (await import('./settings.js')).openSettings('lastfm', () => {}); }
    const me = api('me');
    if (ls.get('playtrail-in')) pageFor(location.pathname)?.().catch(() => {}); // logged in last time: at the same time, not after it. render() finds the answers in memory
    state.me = await me;
    const said = ssoSays(sso, state.me.sso);
    if (state.me.gate && !state.me.authed) return showLogin(said);
    ls.set('playtrail-in', '1');
    const allowed = token && state.me.authed && await api('follow/lastfm/allowed', { method: 'POST', body: { token } }).then(() => tr('Songs you love here are loved on Last.fm too.'), (e) => tr(e.message));
    $('#login').hidden = true; $('#app').hidden = false;
    syncAvatar();
    footer(state.me.version);
    syncPoll();
    const soft = document.documentElement.classList.contains('soft'); // after a new language: the same place on the page
    const opened = soft ? render(location.pathname, Number(document.documentElement.dataset.scroll), false, 0, { quiet: true }).finally(softIn) : render(location.pathname);
    firstPage = opened.catch(() => {});
    opened.then(() => state.me.authed && loadEdit()).catch(() => {}); // after the first page, so it does not slow that one down
    pollNow();
    if (allowed) toast(allowed);
    if (said) { if (state.me.authed) toast(said); else showLogin(said); }
  } catch (err) {
    $('#login').hidden = true; $('#app').hidden = false; softIn();
    view.innerHTML = html`<h1 class="ttl">${tr('Not reachable')}</h1><p class="muted">${err.message || tr('Cannot connect to the server.')}</p><button class="btn" type="button" id="retryBtn" style="margin-top:14px">${tr('Try again')}</button>`.__raw;
    $('#retryBtn')?.addEventListener('click', start);
  }
}

onAuth(() => { if (state.me && $('#login').hidden) showLogin(tr('Log in to continue.')); });
document.addEventListener('playtrail:refresh', () => { forget(); render(location.pathname, scrollY, false, 0, { quiet: true }); });
let rz; // a resized window moves the segment items, so the thumbs must follow
addEventListener('resize', () => { clearTimeout(rz); rz = setTimeout(() => { placeAll(segs(view), (g, k) => k); place($('#nav'), 'nav'); }, 120); });
document.fonts?.ready.then(() => place($('#nav'), 'nav')); // the display font changes the widths once it has loaded
$('#brand').innerHTML = '<img class="lg-l" src="/icons/logo-light.svg" alt="" width="126" height="26"><img class="lg-d" src="/icons/logo-dark.svg" alt="" width="126" height="26"><img class="lg-m" src="/icons/mark.svg" alt="" width="35" height="22">'; // the logo files; which one shows follows the theme
$('#skip').addEventListener('click', (e) => { e.preventDefault(); view.tabIndex = -1; view.focus(); }); // not a real jump: that would count as a page change
$('#icSearch').innerHTML = ic('search').__raw;
$('#cog').href = '/settings'; $('#cog').innerHTML = ic('gear').__raw;
if ($('#loginbtn')) $('#loginbtn').onclick = () => showLogin();
syncMeta();
const logout = () => api('logout', { method: 'POST', body: {} }).then(dropPictures).then(() => location.assign('/')).catch((e) => toast(e.message));
$('#avatarbtn').onclick = (e) => openMenu(e.currentTarget, [
  [tr('Account'), () => import('./settings.js').then((m) => m.openSettings('account', () => navigate('/settings'))), false, 'user'],
  '-',
  [tr('Log out'), logout, true, 'logout'],
], e.detail === 0); // opened with the keyboard: focus goes into the menu
$('#openPal').onclick = () => openPalette();
initPalette({ ic, navigate, NAV });
initContextMenu({ remove: async (key, title) => { // right-click on Home: the newest listen of that row goes
  if (!(await confirmModal(tr('Remove "{title}" from your history? This can\'t be undone.', { title }), { okLabel: tr('Delete'), danger: true }))) return;
  try { await api('listens/' + key, { method: 'DELETE' }); toast(tr('Listen deleted')); await render(location.pathname, scrollY, false, 0, { quiet: true }); }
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
// A new version of Playtrail waits in the worker. Nobody touched the page yet: take it now and load again. Else the next time you open it,
// because the page you are using still needs its own files (Settings, Rewind and editing load later).
if (navigator.serviceWorker?.controller) navigator.serviceWorker.addEventListener('controllerchange', () => { if (!touchedAt) location.reload(); }, { once: true });
navigator.serviceWorker?.ready.then((reg) => {
  const take = () => { if (!touchedAt) reg.waiting?.postMessage('take over'); };
  const watch = () => reg.installing?.addEventListener('statechange', take);
  take(); watch(); reg.addEventListener('updatefound', watch);
}).catch(() => {});
const keepFiles = () => {
  if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});
};
start().then(() => Promise.race([firstPage, new Promise((r) => setTimeout(r, 8000))])).finally(() => setTimeout(keepFiles, 500)); // it fetches every file of Playtrail, so the first page goes first
if (navigator.standalone === false && matchMedia('(pointer:coarse)').matches) import('./startup.js').then((m) => m.startupImage()).catch(() => {}); // Safari on iPhone and iPad: ready for "Add to Home Screen"
export { ic, state, navigate, start, showLogin, syncAvatar };
