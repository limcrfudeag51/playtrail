import { html, raw, api, get, inMemory, AuthError, plural, dayLabel, toast, confirmModal } from './lib.js';
import { tr, LOC } from './i18n.js';
import { $, state, MONTHS, W0, WD, ymd, ic, empty, runs, histRow, refreshRun, bindRuns, popIsOpen, popShut, popOpen, menuSignal, floatPop, reveal, riseIn, goneRow, reduced, trouble } from './ui.js';

export const step = (day, n) => ymd(new Date(new Date(day + 'T12:00:00').getTime() + n * 864e5));
/** The first day of the week around a day. */
export const weekOf = (day) => step(day, -((new Date(day + 'T12:00:00').getDay() + W0) % 7));
/** The ISO week number: the week belongs to the year its Thursday is in. */
export const weekNo = (start) => { const t = new Date(step(start, new Date(start + 'T12:00:00').getDay() ? 3 : 4) + 'T12:00:00'); return Math.ceil((Math.round((t - new Date(t.getFullYear(), 0, 1, 12)) / 864e5) + 1) / 7); };
const formats = new Map(); // making one takes much longer than using it, and five years are 260 weeks
const format = (year) => { if (!formats.has(year)) formats.set(year, new Intl.DateTimeFormat(LOC, { day: 'numeric', month: 'short', year })); return formats.get(year); };
/** "21 – 27 Sep", with the year only when it is not this one. */
export const weekDates = (start) => { const a = new Date(start + 'T12:00:00'), z = new Date(step(start, 6) + 'T12:00:00'); return format(z.getFullYear() === new Date().getFullYear() ? undefined : 'numeric').formatRange(a, z); };
/** The year only when it is not this one, with a short month so it fits on a phone. */
const dayText = (day) => { const past = day.slice(0, 4) !== String(new Date().getFullYear()); return new Date(day + 'T12:00:00').toLocaleDateString(LOC, { weekday: 'short', day: 'numeric', month: past ? 'short' : 'long', year: past ? 'numeric' : undefined }); };
const jumpBar = (day, q) => html`<div class="inline jump" style="margin:14px 0 6px">
  ${day ? '' : html`<label class="e-find">${ic('search')}<input class="field" id="histq" type="search" value="${q}" placeholder="${tr('Song or artist')}" aria-label="${tr('Search your history')}" autocomplete="off" spellcheck="false"></label>`}
  ${day ? html`<a class="btn ghost sq" href="/history/${step(day, -1)}" aria-label="${tr('Previous day')}">${ic('back')}</a>` : ''}
  <div class="menu" id="calmenu"><button class="btn ghost" id="calbtn" type="button" aria-haspopup="dialog" aria-expanded="false"><span>${day ? dayText(day) : tr('Go to a day')}</span>${ic('down')}</button>
    <div class="pop cal" role="dialog" aria-label="${tr('Choose a day')}" hidden></div></div>
  ${day && day < ymd(new Date()) ? html`<a class="btn ghost sq" href="/history/${step(day, 1)}" aria-label="${tr('Next day')}">${ic('next')}</a>` : ''}
  ${day ? html`<a class="btn ghost" href="/history">${tr('All')}</a>` : ''}</div>`;

/** Calendar in the menu: month back and forward, the future is disabled. */
// What has listens: the first year, and per year the listens of each month and day. Kept a minute, so an import shows up the next time the menu opens.
let known = { ts: 0 };
const fresh = () => { if (Date.now() - known.ts > 60000) known = { ts: Date.now(), months: {} }; return known; };
// shortcut: years before 1970 take the cheap path of the year endpoint, which only returns the list of years; a small endpoint of its own if that ever changes
const firstYear = () => { const k = fresh(); return k.first || (k.first = api('year?y=0').then((d) => Math.min(...d.years, new Date().getFullYear())).catch(() => { k.first = null; return 0; })); };
const yearOf = (y) => { const k = fresh(); return k.months[y] || (k.months[y] = api('year?y=' + y).then((d) => (d.months ? d : null)).catch(() => { delete k.months[y]; return null; })); };
/** Scrolling or swiping over the calendar turns its pages, and the page behind it stays where it is. turn gets -1 or 1 and the direction of the movement. */
function scrollPages(pop, turn) {
  let sum = 0, last = 0, turned = 0, held = null;
  const own = (e) => e.target.closest('.calweeks'); // that list scrolls by itself
  pop.addEventListener('wheel', (e) => {
    if (e.ctrlKey || own(e)) return; // zooming in on the page
    e.preventDefault();
    const axis = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? 'Y' : 'X', d = e['delta' + axis] * (e.deltaMode ? 40 : 1), now = performance.now();
    if (now - last > 200 || d * sum < 0) { sum = 0; if (now - last > 200) turned = 0; } // a new movement
    last = now;
    if (now - turned < 260) return; // one push on a trackpad goes on by itself for a while: that is still the same page
    sum += d;
    const click = e['wheelDelta' + axis] && e['wheelDelta' + axis] % 120 === 0; // a notch of a mouse wheel
    if (!click && Math.abs(sum) < (turned ? 160 : 30)) return;
    turn(Math.sign(sum), axis); turned = now; sum = 0;
  }, { passive: false });
  pop.addEventListener('pointerdown', (e) => { held = e.pointerType === 'mouse' || own(e) ? null : { x: e.clientX, y: e.clientY }; });
  pop.addEventListener('pointermove', (e) => {
    if (!held) return;
    const dx = held.x - e.clientX, dy = held.y - e.clientY, axis = Math.abs(dy) >= Math.abs(dx) ? 'Y' : 'X', d = axis === 'Y' ? dy : dx;
    if (Math.abs(d) < 44) return;
    held = null; turn(Math.sign(d), axis); // one swipe, one page
  });
}
/** unit: what one click picks, a 'day', the 'week' around it, a 'month' or a 'year'; pick gets a day in it. any: every past day can be picked, also without listens (to fetch them from elsewhere). float: the calendar opens on the page itself, for a menu inside a glass card (blur in blur shows no blur). */
export function calHook(menu, day, pick, unit = 'day', { any = false, float = false } = {}) {
  const pop = menu.querySelector('.pop'), btn = menu.querySelector('.btn');
  const today = ymd(new Date());
  let [y, m] = (day || today).split('-').map(Number); m -= 1;
  const top = unit === 'month' || unit === 'year' ? unit : 'day', same = (d) => day && (unit === 'week' ? weekOf(d) === weekOf(day) : d === day);
  let level = top; // 'day', 'month' or 'year': what the grid shows
  let first = 0; // years before this one have no listens and cannot be picked
  if (any) first = 2002; // the year Last.fm started; older listens are unlikely anywhere
  else firstYear().then((v) => { first = v; redraw(); });
  const counts = {}, daily = {}; // year → listens per month and per day, once known; unknown counts as having data
  const need = (...ys) => !any && ys.forEach((v) => { if (!(v in counts)) { counts[v] = null; yearOf(v).then((d) => { counts[v] = d?.months; daily[v] = d?.days; redraw(); }); } });
  // new counts while the menu is open: draw again, focus staying on the same button (or the first that can still be picked)
  const redraw = () => {
    if (!popIsOpen(pop)) return;
    if (weeks()?.dataset.first === oldest()) { fade(); return; } // the list stays as it is while you scroll
    const a = pop.contains(document.activeElement) ? document.activeElement : null;
    const sel = a && ['data-d', 'data-mo', 'data-yr', 'data-m', 'data-pick'].filter((n) => a.hasAttribute(n)).map((n) => `[${n}="${a.getAttribute(n)}"]`).join('');
    draw();
    if (a) (pop.querySelector(`${sel}:not(:disabled)`) || pop.querySelector('.calbody button:not(:disabled)'))?.focus({ preventScroll: true });
  };
  const none = (v, i) => (i == null ? counts[v]?.every((n) => !n) : counts[v]?.[i] === 0) === true;
  const played = (d) => daily[d.slice(0, 4)]?.[Math.round((new Date(d + 'T12:00:00') - new Date(Number(d.slice(0, 4)), 0, 1, 12)) / 864e5)];
  /** The day in the colour of the heatmap, against the other days of the month in view (`all`: their different counts, low to high): half by how much
   *  you played, half by its place among them. By the count alone most days look the same. Above 42% the number is hard to read in some themes. */
  const shade = (d, all) => { const n = played(d), place = all.length > 1 ? all.indexOf(n) / (all.length - 1) : 1; return n ? ` style="--h:${Math.round(3 + 39 * (n / all.at(-1) + place) / 2)}%" title="${plural(n, 'listen', 'listens')}"` : ''; };
  const quiet = (d) => d !== today && played(d) === 0; // a day without listens; today can still get one
  const hd = (label, prevOff, nextOff, pickable) => `<div class="calh"><button type="button" data-m="-1" aria-label="${tr('Previous')}"${prevOff ? ' disabled' : ''}>${ic('back').__raw}</button>${pickable ? `<button type="button" class="calt cap" data-pick>${label}</button>` : `<b class="calt">${label}</b>`}<button type="button" data-m="1" aria-label="${tr('Next')}"${nextOff ? ' disabled' : ''}>${ic('next').__raw}</button></div>`;
  /** All weeks in one list, this week at the top. The month above it follows what you scroll to, and opens the months to jump further. */
  const weeks = () => pop.querySelector('.calweeks'), oldest = () => { // the first day with listens, as far as that is known
    if (!first) return `${Math.min(y, new Date().getFullYear() - 1)}-01-01`;
    need(first); const i = daily[first]?.findIndex((n) => n) ?? 0;
    return step(first + '-01-01', Math.max(0, i));
  };
  const monthOf = (w) => step(w, 3).slice(0, 7);
  const fade = () => weeks().querySelectorAll('button').forEach((b) => { if (b !== document.activeElement) b.disabled = [0, 1, 2, 3, 4, 5, 6].every((i) => quiet(step(b.dataset.d, i))); });
  let high = 0, on = null; // the height of a week, and the week at the top
  const atWeek = () => {
    const list = weeks(), rows = list.children; high ||= rows[0].offsetHeight;
    const b = rows[Math.min(rows.length - 1, Math.max(0, Math.round(list.scrollTop / high)))], ym = monthOf(b.dataset.d);
    if (b === on) return; // still the same week
    on = b;
    [y, m] = ym.split('-').map(Number); m -= 1;
    pop.querySelector('.calt').textContent = new Date(y, m, 1).toLocaleDateString(LOC, { month: 'long', year: 'numeric' });
    need(...[Number(b.dataset.d.slice(0, 4)), Number(step(b.dataset.d, -70).slice(0, 4))].filter((v) => v >= first)); // the year you are about to reach as well
  };
  const drawWeeks = () => {
    const was = weeks()?.scrollTop, now = weekOf(today), from = oldest(), end = weekOf(from), rows = [];
    for (let w = now; w >= end; w = step(w, -7)) rows.push(`<button type="button" tabindex="-1" data-d="${w}"${same(w) ? ' class="sel" aria-current="true"' : w === now ? ' class="td"' : ''}>${tr('Week {n}', { n: weekNo(w) })} <small>${weekDates(w)}</small></button>`);
    const at = `${y}-${String(m + 1).padStart(2, '0')}`;
    pop.innerHTML = `<div class="calh"><button type="button" class="calt cap" data-pick></button></div><div class="calw calbody calweeks" data-first="${from}">${rows.join('')}</div>`;
    high = 0;
    const list = weeks(), sel = list.querySelector('.sel'), go = sel && monthOf(sel.dataset.d) === at ? sel : [...list.children].find((b) => monthOf(b.dataset.d) <= at) || list.lastElementChild;
    (sel || list.firstElementChild).tabIndex = 0; // Tab goes to one week, the arrow keys to the others
    list.scrollTop = was ?? go.offsetTop - (go === sel ? go.offsetHeight : 0);
    atWeek(); fade();
    list.addEventListener('scroll', atWeek, { passive: true });
  };
  /** dir: -1/1 slides the new page in from that side; zoom: -1 out to a bigger unit (day → month → year), 1 back in. */
  const draw = (dir = 0, zoom = 0, axis = 'X') => {
    const now = new Date(), thisYear = now.getFullYear();
    if (level === 'day' && unit === 'week') drawWeeks();
    else if (level === 'year') {
      const top = thisYear - Math.floor((thisYear - Math.min(y, thisYear)) / 12) * 12, from = top - 11; // pages of twelve years, the newest ends at this year
      if (first) need(...Array.from({ length: 12 }, (_, i) => from + i).filter((v) => v >= first && v <= thisYear));
      const years = Array.from({ length: 12 }, (_, i) => from + i).map((v) => `<button type="button" data-yr="${v}"${v > thisYear || v < first || none(v) ? ' disabled' : ''}${v === Number((day || '').slice(0, 4)) ? ' class="sel" aria-current="true"' : v === thisYear ? ' class="td"' : ''}>${v}</button>`).join('');
      pop.innerHTML = hd(`${from} – ${top}`, from <= first, top >= thisYear, false) + `<div class="calm calbody">${years}</div>`;
      pop.dataset.top = top;
    } else if (level === 'month') {
      const cur = ymd(now).slice(0, 7);
      need(y);
      const months = MONTHS.map((n, i) => { const k = `${y}-${String(i + 1).padStart(2, '0')}`; return `<button type="button" data-mo="${i}"${k > cur || none(y, i) ? ' disabled' : ''}${k === (day || '').slice(0, 7) ? ' class="sel" aria-current="true"' : k === cur ? ' class="td"' : ''}>${n}</button>`; }).join('');
      pop.innerHTML = hd(String(y), y <= first, y >= thisYear, true) + `<div class="calm calbody">${months}</div>`;
    } else {
      const start = new Date(y, m, 1), lead = (start.getDay() + W0) % 7, n = new Date(y, m + 1, 0).getDate(); // not 'first': that is the oldest year with listens
      need(y);
      const title = start.toLocaleDateString(LOC, { month: 'long', year: 'numeric' });
      const all = [...new Set(Array.from({ length: n }, (_, i) => played(ymd(new Date(y, m, i + 1)))).filter(Boolean))].sort((a, b) => a - b);
      const cells = Array.from({ length: lead }, () => '<i></i>').concat(Array.from({ length: n }, (_, i) => {
        const d = ymd(new Date(y, m, i + 1));
        return `<button type="button" data-d="${d}"${d > today || none(y, m) || quiet(d) ? ' disabled' : ''}${same(d) ? ' class="sel" aria-current="true"' : d === today ? ' class="td"' : ''}${shade(d, all)}>${i + 1}</button>`;
      }));
      pop.innerHTML = hd(title, y < first || (y === first && m === 0), ymd(new Date(y, m + 1, 1)) > today, true) + `<div class="calg">${WD.map((x) => `<span>${x}</span>`).join('')}</div><div class="calg calbody">${cells.join('')}</div>`;
    }
    if (reduced() || (!dir && !zoom)) return;
    const body = pop.querySelector('.calbody'), title = pop.querySelector('.calt'), ease = 'cubic-bezier(.2,.8,.2,1)';
    if (dir) {
      body.animate([{ opacity: 0, transform: `translate${axis}(${dir * 22}px)` }, { opacity: 1, transform: 'none' }], { duration: 260, easing: ease });
      title.animate([{ opacity: 0, transform: `translate${axis}(${dir * 10}px)` }, { opacity: 1, transform: 'none' }], { duration: 220, easing: ease });
    } else {
      body.animate([{ opacity: 0, transform: `scale(${zoom < 0 ? 1.08 : 0.92})` }, { opacity: 1, transform: 'none' }], { duration: 280, easing: ease });
      title.animate([{ opacity: 0, transform: `translateY(${zoom < 0 ? 6 : -6}px)` }, { opacity: 1, transform: 'none' }], { duration: 220, easing: ease });
      if (!weeks()) [...body.children].forEach((c, i) => c.animate([{ opacity: 0, offset: 0 }], { duration: 200, delay: Math.min(i * 12, 160), easing: 'ease-out', fill: 'backwards' })); // the new grid comes in as a quick ripple; no end value, so days you cannot pick stop at their own faded look
    }
  };
  /** One page earlier (-1) or later (1), when there is one. */
  const page = (k, axis) => {
    if (pop.querySelector(`[data-m="${k}"]`)?.disabled !== false) return;
    if (level === 'year') y = Number(pop.dataset.top) + k * 12; // twelve years
    else if (level === 'month') y += k;
    else { const t = new Date(y, m + k, 1); y = t.getFullYear(); m = t.getMonth(); }
    draw(k, 0, axis);
    if (axis) { pop.tabIndex = -1; pop.focus({ preventScroll: true }); return; } // scrolled: no button lights up, and Tab still starts in here
    (pop.querySelector(`[data-m="${k}"]:not(:disabled)`) || pop.querySelector('[data-m]:not(:disabled)'))?.focus({ preventScroll: true }); // the same arrow, to go on
  };
  scrollPages(pop, page);
  /** Focus goes to what is chosen, else to now, else to the first one you can choose. One by one: in the week list this week stands above the chosen one. */
  const land = () => ['.calbody .sel', '.calbody .td', '.calbody button:not(:disabled)', 'button:not(:disabled)'].map((s) => pop.querySelector(s)).find((b) => b && !b.disabled)?.focus({ preventScroll: true });
  const shut = () => { if (!popIsOpen(pop)) return; const inside = pop.contains(document.activeElement); popShut(pop); btn.setAttribute('aria-expanded', 'false'); if (inside) btn.focus({ preventScroll: true }); };
  const place = float ? floatPop(menu, btn, pop, shut) : () => {};
  btn.addEventListener('click', (e) => { e.stopPropagation(); if (popIsOpen(pop)) { shut(); return; } level = top; if (unit === 'week') { pop.innerHTML = ''; [y, m] = monthOf(weekOf(day || today)).split('-').map(Number); m -= 1; } popOpen(pop); draw(); place(); btn.setAttribute('aria-expanded', 'true'); land(); }); // focus goes into the calendar
  if (!float) document.addEventListener('click', (e) => { if (!menu.contains(e.target)) shut(); }, { capture: true, signal: menuSignal() }); // capture: another menu's button keeps its click to itself
  pop.addEventListener('keydown', (e) => {
    const b = e.target.closest('.calweeks button'), all = b && [...weeks().children], to = b && { ArrowDown: all.indexOf(b) + 1, ArrowUp: all.indexOf(b) - 1, Home: 0, End: all.length - 1 }[e.key];
    if (to === undefined || to === null) return;
    e.preventDefault();
    const dir = e.key === 'ArrowUp' || e.key === 'End' ? -1 : 1; let i = to;
    while (all[i]?.disabled) i += dir;
    if (!all[i]) return;
    b.tabIndex = -1; all[i].tabIndex = 0; all[i].focus({ preventScroll: true }); all[i].scrollIntoView({ block: 'nearest' });
  });
  pop.addEventListener('click', (e) => {
    e.stopPropagation();
    const mv = e.target.closest('[data-m]'), d = e.target.closest('[data-d]'), yr = e.target.closest('[data-yr]'), mo = e.target.closest('[data-mo]');
    if (e.target.closest('[data-pick]')) { level = level === 'day' ? 'month' : 'year'; draw(0, -1); land(); return; }
    if (yr && !yr.disabled) { y = Number(yr.dataset.yr); if (unit === 'year') { shut(); pick(y + '-01-01'); return; } level = 'month'; draw(0, 1); land(); return; }
    if (mo && !mo.disabled) { m = Number(mo.dataset.mo); if (unit === 'month') { shut(); pick(ymd(new Date(y, m, 1))); return; } level = 'day'; draw(0, 1); land(); return; }
    if (mv) page(Number(mv.dataset.m));
    if (d && !d.disabled) { shut(); pick(d.dataset.d); }
  });
}

export function bindDelete(box, onGone) {
  if (!state.me?.authed) return;
  box.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-del]'); if (!b || b.disabled) return;
    e.preventDefault(); e.stopPropagation();
    const row = b.closest('.row'), run = row.closest('.run');
    if (!(await confirmModal(tr('Remove "{title}" at {time} from your history? This can\'t be undone.', { title: (run || row).querySelector('.t').textContent, time: row.querySelector('.time').textContent }), { okLabel: tr('Delete'), danger: true }))) return;
    b.disabled = true; // two quick clicks must not delete twice
    try { await api('listens/' + b.dataset.del, { method: 'DELETE' }); goneRow(run && run.querySelectorAll('.sub:not(.leaving)').length === 1 ? run : row, () => { if (run?.isConnected) refreshRun(run); onGone(); }); }
    catch (err) { b.disabled = false; if (!(err instanceof AuthError)) toast(err.message); } // an expired login already opened the login screen
  });
}

async function historyDay(day, navigate) {
  const [y, m, d] = day.split('-').map(Number);
  const start = new Date(y, m - 1, d).getTime() / 1000, end = new Date(y, m - 1, d + 1).getTime() / 1000;
  const items = []; let ts = end, track = 0;
  for (let i = 0; i < 100; i++) { // a day rarely has more than a few hundred listens; this only stops a loop
    const r = await get(`history?limit=200&ts=${ts}&track=${track}`);
    const part = r.items.filter((p) => p.ts >= start); items.push(...part);
    if (part.length < r.items.length || r.items.length < 200) break;
    ({ ts, trackId: track } = r.items[r.items.length - 1]);
  }
  const label = new Date(y, m - 1, d).toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  return { title: label, back: ['/history', tr('History')], body: html`<h1 class="ttl cap">${label}</h1>
    <p class="muted" id="cnt" style="margin:6px 0 0">${items.length ? plural(items.length, 'listen', 'listens') : tr('Nothing played')}</p>${jumpBar(day)}
    <div id="hist" class="${items.length ? 'st' : ''}">${items.length ? html`<div class="list card">${runs(items).map(histRow)}</div>` : empty('clock', 'Nothing played on this day', 'Choose another day.')}</div>`,
  after() {
    calHook($('#calmenu'), day, (d) => navigate('/history/' + d)); reveal($('#hist')); bindRuns($('#hist'));
    bindDelete($('#hist'), () => { // the counter follows, and the last line leaves the empty-day message, not an empty card
      const left = $('#hist').querySelectorAll('[data-del]').length;
      $('#cnt').textContent = left ? plural(left, 'listen', 'listens') : tr('Nothing played');
      if (!left) $('#hist').innerHTML = empty('clock', 'Nothing played on this day', 'Choose another day.').__raw;
    });
  } };
}

const asks = (q) => (q ? '&q=' + encodeURIComponent(q) : '');
const older = (p, q, limit = 60) => `history?limit=${limit}&ts=${p.ts}&track=${p.trackId}${asks(q)}`;
const nothing = (q) => (q ? empty('search', 'Nothing found', 'Try another song, artist or album.') : empty('clock', 'Nothing played yet', 'Your listens show up here as soon as they come in.')).__raw;
export async function historyPage(day, navigate) {
  if (day) return historyDay(day, navigate);
  if (!state.kept['/history']) state.historyQ = ''; // a new visit starts with everything; back and forward keep the search
  let q = state.historyQ || '';
  const first = await get('history?limit=60' + asks(q));
  const items = [...first.items], want = state.kept['/history'] || 60; // back from an album or artist: as far as you had loaded
  let full = items.length === 60;
  while (full && items.length < want) {
    const last = items[items.length - 1], limit = inMemory(older(last, q)) ? 60 : Math.min(200, want - items.length); // in memory in the parts "Load more" got
    const part = (await get(older(last, q, limit))).items;
    items.push(...part); full = part.length === limit;
  }
  return { title: tr('History'), body: html`<h1 class="ttl">${tr('History')}</h1><p class="muted" id="cnt" aria-live="polite" style="margin:6px 0 0">${plural(first.total, 'listen', 'listens')}</p>${jumpBar('', q)}<div id="hist" class="${first.items.length ? 'st' : ''}">${first.items.length ? '' : raw(nothing(q))}</div>
    <button ${full ? '' : 'hidden'} class="btn ghost more" type="button" id="more">${tr('Load more')}</button>`,
  after() {
    calHook($('#calmenu'), '', (d) => navigate('/history/' + d));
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
    add(items);
    riseIn(box.querySelectorAll('.dayh, .list > *'), 0, 14);
    let total = first.total, loading = false;
    bindRuns(box);
    bindDelete(box, () => {
      $('#cnt').textContent = plural(--total, 'listen', 'listens');
      if (!box.querySelector('.row') && $('#more').hidden) box.innerHTML = nothing(q);
    });
    const more = $('#more');
    let t, seq = 0, failed = false;
    const find = async (to) => {
      const mine = ++seq;
      if ((to === q && !failed) || !box.isConnected) return;
      let d, err;
      try { d = await get('history?limit=60' + asks(to), true); } catch (e) { err = e; }
      if (mine !== seq || !box.isConnected || err instanceof AuthError) return; // a slower answer to an older term
      q = state.historyQ = to; state.kept['/history'] = 60;
      last = ''; tail = cursor = list = null; failed = Boolean(err);
      if (err) { $('#cnt').textContent = '\u00a0'; box.classList.remove('st'); more.hidden = true; trouble(box, err, () => find(to)); return; }
      total = d.total; $('#cnt').textContent = plural(total, 'listen', 'listens');
      box.innerHTML = d.items.length ? '' : nothing(q); box.classList.toggle('st', d.items.length > 0);
      add(d.items); more.hidden = d.items.length < 60;
    };
    $('#histq').addEventListener('input', (e) => { clearTimeout(t); t = setTimeout(() => find(e.target.value.trim()), 150); });
    more.addEventListener('click', async () => {
      if (loading) return; // a double click would fetch the same page twice
      loading = true; more.disabled = true;
      const mine = seq;
      try {
        const d = await get(older(cursor, q), true);
        if (mine !== seq) return; // searched for something else meanwhile
        add(d.items); state.kept['/history'] = (state.kept['/history'] || 60) + d.items.length; if (d.items.length < 60) more.hidden = true;
      } catch { /* the button stays; try again */ } finally { loading = false; more.disabled = false; }
    });
  } };
}
