// Small helpers: escaped templates, API calls, formatting and generated artwork.
import { still } from './spring.js';
import { tr, single, LOC, TIME, CLOCK, NUMLOC, NUMOPT } from './i18n.js';

const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ESC[c]);
export const raw = (s) => ({ __raw: s });
const val = (v) => (v == null || v === false ? '' : Array.isArray(v) ? v.map(val).join('') : v.__raw !== undefined ? v.__raw : esc(v));
/** html`...` escapes every interpolated value unless it came from another html`` or raw(). */
export const html = (strings, ...vals) => raw(strings.reduce((out, s, i) => out + val(vals[i - 1]) + s));

/** Pictures are kept in the browser: drop them when someone logs in or out. Over plain http there is no such cache. */
export const dropPictures = () => globalThis.caches?.delete('playtrail-img-v1').catch(() => {});

export class AuthError extends Error {}
let authHook = null;
/** Called when the server says "not logged in" (session expired, or a write without a login). */
export const onAuth = (fn) => { authHook = fn; };

/** fetch, with a message people understand when the server cannot be reached. Stays a TypeError, like the browser's own. */
const reach = (url, opts) => fetch(url, opts).catch((e) => { throw e instanceof TypeError ? new TypeError(tr('No connection to Playtrail. Check your network and try again.')) : e; });

/** Pages that are gone because they were merged: path -> the page it went into. Back in the browser leads there (app.js). */
export const movedPages = new Map();

export async function api(path, opts = {}) {
  if (!opts.method || opts.method === 'GET') return ask(path, opts);
  forget(); // something changes on the server: what a page showed may be old now
  try { return await ask(path, opts); } finally { forget(); }
}
async function ask(path, opts) {
  const headers = { ...(opts.headers || {}) };
  if (opts.method && opts.method !== 'GET') headers['X-Playtrail'] = '1';
  let body = opts.body;
  if (body && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(body);
  }
  const res = await reach('/api/v1/' + path, { ...opts, headers, body, credentials: 'same-origin' });
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && path !== 'login') { authHook?.(); throw new AuthError('login'); } // a wrong password is a normal error with its own message
  if (!res.ok) {
    let msg = tr(data.error || 'Something went wrong');
    const off = data.now && (res.status === 401 || res.status === 403) ? Math.abs(Date.now() / 1000 - data.now) : 0; // login codes depend on the time
    if (off > 25) msg += '. ' + tr('The clock of your server is about {n} min off from this device. Set it right, or use a recovery code', { n: Math.max(1, Math.round(off / 60)) });
    throw Object.assign(new Error(msg), { need: data.need, file: data.file, added: data.added }); // need: what the server still wants, such as a login code; file, added: of an import that stopped
  }
  return data;
}

/* What the server said about the pages you saw, only in the memory of this tab. A page you saw before is there at once;
   app.js asks again behind it (recheck). Pages use get(); everything that must be up to date uses api(). */
const seen = new Map(), SEEN_MAX = 80; // path -> { at, data: promise }
export let era = 0; // goes up when that may be old: something changed
let asked = new Set(), turn = 0;
export const forget = () => { era++; seen.clear(); };
export const inMemory = (path) => seen.has(path);
/** From here on get() notes what the next page asks for; returns that list. */
export const track = () => (asked = new Set());
export async function get(path, fresh = false) {
  asked.add(path);
  const had = seen.get(path);
  if (had && !fresh) return structuredClone(await had.data); // a copy: a page may change what it gets
  const now = { at: Date.now(), n: ++turn, data: ask(path, {}) }, mine = era;
  if (!had) seen.set(path, now); // the same question meanwhile waits for this answer
  try {
    const data = await now.data;
    if (mine === era && !(seen.get(path)?.n > now.n)) { seen.delete(path); seen.set(path, now); if (seen.size > SEEN_MAX) seen.delete(seen.keys().next().value); } // a slow answer never replaces the one to a later question
    return structuredClone(data);
  } catch (e) { if (seen.get(path) === now) seen.delete(path); throw e; }
}
/** Puts an answer in memory that the next page probably needs. Not noted as something this page asked for. */
export const warm = (path) => { if (seen.has(path)) return; const mine = asked; asked = new Set(); get(path).catch(() => {}); asked = mine; };
/** Asks again for everything older than ten seconds; true when an answer changed. Offline: what you see stays. */
export async function recheck(paths) {
  const old = [...paths].filter((p) => Date.now() - (seen.get(p)?.at ?? Infinity) > 10000), mine = era;
  const changed = await Promise.all(old.map(async (p) => {
    const was = await seen.get(p).data;
    return get(p, true).then((now) => JSON.stringify(now) !== JSON.stringify(was), () => false);
  }));
  return mine === era && changed.includes(true);
}

/** Downloads a file returned by a POST API endpoint (carries CSRF header + session auth). */
export async function apiDownload(path, fallbackName = 'download', body = {}) {
  const res = await reach('/api/v1/' + path, {
    method: 'POST',
    headers: { 'X-Playtrail': '1', 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    credentials: 'same-origin',
  });
  if (res.status === 401) { authHook?.(); throw new AuthError('login'); }
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(tr(data.error || 'Something went wrong'));
  }
  const blob = await res.blob();
  const cd = res.headers.get('Content-Disposition') || '';
  const m = /filename="?([^";]+)"?/i.exec(cd);
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = m?.[1] || fallbackName;
  document.body.append(a);
  a.click();
  setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
}

const numbers = new Intl.NumberFormat(NUMLOC, NUMOPT);
export const fmtNum = (n) => numbers.format(Number(n || 0));
export const hm = (ts) => new Date(ts * 1000).toLocaleTimeString(LOC, TIME);
/** An hour of the day (0-23) in the chosen clock: 13:00 or 1 PM. */
export const hourLabel = (h) => (CLOCK === '12' ? new Date(2000, 0, 1, h).toLocaleTimeString(LOC, { hour: 'numeric', hour12: true }) : `${h}:00`);
export const fmtDate = (ts) => new Date(ts * 1000).toLocaleDateString(LOC, { day: 'numeric', month: 'long', year: 'numeric' });

// Shared by both Rewind stories and the Year overview, so they always agree.
export const monthName = (m) => new Date(2000, m, 1).toLocaleDateString(LOC, { month: 'long' });
export const dayName = (s) => new Date(s + 'T12:00').toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' });
export const pct = (n, of) => (of ? Math.round((n / of) * 100) : 0);
export const storySvg = (p) => raw(`<svg class="i" aria-hidden="true" viewBox="0 0 24 24">${p}</svg>`);
export const STORY_ICONS = { close: '<path d="m6 6 12 12M18 6 6 18"/>', prev: '<path d="m15 5-7 7 7 7"/>', next: '<path d="m9 5 7 7-7 7"/>', pause: '<path d="M8 5v14M16 5v14"/>', play: '<path d="m7 4.5 13 7.5-13 7.5z"/>' };
/** Morning person, night owl...: the part of the day with the most listens (night ends at 5). */
export function persona(h) {
  const sum = (a, b) => h.slice(a, b).reduce((x, y) => x + y, 0);
  const parts = [['Night owl', sum(0, 5)], ['Early bird', sum(5, 12)], ['Afternoon listener', sum(12, 18)], ['Evening listener', sum(18, 24)]];
  return parts.reduce((a, b) => (b[1] > a[1] ? b : a))[0];
}
export const dur = (s) => (s ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}` : '');

export function ago(ts) {
  const m = Math.max(0, Math.round((Date.now() / 1000 - ts) / 60));
  if (m < 1) return tr('just now');
  if (m < 60) return tr('{n} min ago', { n: m });
  if (m < 1440) { const h = Math.round(m / 60); return tr('{n} ago', { n: plural(h, 'hour', 'hours') }); }
  const d = Math.round(m / 1440);
  return d === 1 ? tr('yesterday') : tr('{n} days ago', { n: d });
}

export function dayLabel(ts) {
  const d = new Date(ts * 1000), t = new Date();
  const a = new Date(d.getFullYear(), d.getMonth(), d.getDate()), b = new Date(t.getFullYear(), t.getMonth(), t.getDate());
  const diff = Math.round((b - a) / 864e5);
  return diff === 0 ? tr('Today') : diff === 1 ? tr('Yesterday') : d.toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long', year: d.getFullYear() === t.getFullYear() ? undefined : 'numeric' });
}

/* ---- generated artwork: flat sleeves, used until/unless a real image exists ---- */
const PAL = [['#1f2f45', '#efe3c2', '#e0533d'], ['#ece5d3', '#1b1b1b', '#2c6150'], ['#c8523b', '#f4e8d4', '#1b1b1b'], ['#2a3a2c', '#dfe6c4', '#cfa94a'], ['#121212', '#f2f2f2', '#d4352b'], ['#b9c8da', '#14233f', '#f6f6f1'], ['#e9b24b', '#2a2017', '#2a2017'], ['#4b2d3f', '#f2d3d2', '#f2a37c'], ['#dcdcd3', '#232323', '#cf3f33'], ['#2c4b7c', '#f3ecd6', '#e5582f'], ['#7a8f6c', '#f1efe0', '#23301f'], ['#e8d2cf', '#3b1f2b', '#b23a48']];
const mix = (id) => Math.imul(id + 7, 2654435761) >>> 0;

export function sleeveSvg(id, title = '?') {
  const hh = mix(id), [bg, fg, ac] = PAL[hh % PAL.length], t = (hh >>> 9) % 6, L = esc([...title][0]?.toUpperCase() || '?');
  let g;
  if (t === 0) g = `<circle cx="${40 + (id % 4) * 6}" cy="46" r="${26 + (id % 3) * 3}" fill="${fg}"/><circle cx="70" cy="${70 - (id % 3) * 4}" r="9" fill="${ac}"/>`;
  else if (t === 1) g = [0, 1, 2, 3, 4, 5].map((i) => `<rect y="${12 + i * 14}" width="100" height="${i % 2 ? 5 : 9}" fill="${i % 3 === 0 ? ac : fg}"/>`).join('');
  else if (t === 2) g = `<circle cx="50" cy="100" r="58" fill="${fg}"/><circle cx="50" cy="100" r="40" fill="${bg}"/><circle cx="50" cy="100" r="22" fill="${ac}"/>`;
  else if (t === 3) g = Array.from({ length: 25 }, (_, i) => `<circle cx="${14 + (i % 5) * 18}" cy="${16 + Math.floor(i / 5) * 17}" r="${3 + ((i * 7 + id) % 5)}" fill="${(i + id) % 7 === 0 ? ac : fg}"/>`).join('');
  else if (t === 4) g = `<rect width="50" height="100" fill="${fg}"/><circle cx="50" cy="50" r="${18 + (id % 3) * 3}" fill="${ac}"/>`;
  else g = `<text x="8" y="86" style="font-family:var(--head-font),system-ui,sans-serif" font-weight="800" font-size="104" fill="${fg}" letter-spacing="-6">${L}</text><rect x="62" y="12" width="26" height="9" fill="${ac}"/>`;
  return `<svg viewBox="0 0 100 100" aria-hidden="true"><rect width="100" height="100" fill="${bg}"/>${g}</svg>`;
}

export function avatarSvg(id, name = '') {
  const [bg, fg, ac] = PAL[mix(id + 3) % PAL.length], g = 'g' + id;
  const ini = name.replace(/&/g, ' ').split(/\s+/).filter((w) => /^\p{Lu}/u.test(w)).slice(0, 2).map((w) => [...w][0]).join('') || [...name][0] || '?';
  return `<svg viewBox="0 0 100 100" aria-hidden="true"><defs><linearGradient id="${g}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${bg}"/><stop offset="1" stop-color="${ac}" stop-opacity=".75"/></linearGradient></defs><rect width="100" height="100" fill="${bg}"/><rect width="100" height="100" fill="url(#${g})"/><text x="50" y="63" text-anchor="middle" style="font-family:var(--head-font),system-ui,sans-serif" font-weight="700" font-size="38" fill="${fg}">${esc(ini)}</text></svg>`;
}

const auto = CSS.supports?.('contain-intrinsic-size', 'auto 1px') ? 'auto, ' : ''; // lazy pictures pick by the size they are drawn at, where the browser can
/** In the Record shelf style (shelf.css) covers in lists are drawn large too, so they get a sharper file. */
const large = (image) => `src="/img/${encodeURIComponent(image)}/300" srcset="/img/${encodeURIComponent(image)}/300 300w, /img/${encodeURIComponent(image)}/640 640w" sizes="${auto}200px"`;
export const imgTag = (image, size) => (image && size === 128 && document.documentElement.dataset.style === 'shelf' ? `<img loading="lazy" decoding="async" ${large(image)} alt="">` : image ? `<img loading="${size >= 600 ? 'eager' : 'lazy'}" decoding="async" src="/img/${encodeURIComponent(image)}/${size}" alt="">` : '');
/** Album/track cover and artist avatar. */
export const sleeve = (id, title, image, size = 128) => html`<span class="sl${image ? ' has-img' : ''}">${raw(sleeveSvg(id, title))}${raw(imgTag(image, size))}</span>`;
export const avatar = (id, name, image, size = 128) => html`<span class="av${image ? ' has-img' : ''}">${raw(avatarSvg(id, name))}${raw(imgTag(image, size))}</span>`;

/** 4500 s -> "1 h 15 min", 1800 s -> "30 min". */
export const hours = (sec) => { const m = Math.round((sec || 0) / 60); return m >= 60 ? `${fmtNum(Math.floor(m / 60))} ${tr('h')}${m % 60 ? ` ${m % 60} ${tr('min')}` : ''}` : `${m} ${tr('min')}`; };

/** Singular/plural count, e.g. plural(1, 'track', 'tracks') -> "1 track". */
export const plural = (n, one, many) => `${fmtNum(n)} ${tr(single(n) ? one : many)}`;

/** Announces status or route changes to screen readers via #sr-status. */
export function announce(msg) {
  const el = document.getElementById('sr-status');
  if (!el || !msg) return;
  el.textContent = '';
  requestAnimationFrame(() => { el.textContent = msg; });
}

const TOAST_MAX = 3; // at once; a fourth pushes the oldest out
/** Lays the toasts out as a stack: newest in front, older ones peeking out above it. */
function restack(box) {
  let y = 0;
  live(box).reverse().forEach((t, i) => {
    t.style.setProperty('--i', i); t.style.setProperty('--y', `${y}px`);
    y += t.offsetHeight + 8;
  });
}
/** Short status message at the bottom of the screen; several stack, and hovering spreads them out. */
const CHECK = '<svg class="i" aria-hidden="true" viewBox="0 0 24 24"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>';
/** A button that spins while `fn` runs, then says `done` with a check for a moment and grows or shrinks smoothly to fit it,
 * so the click is confirmed where it happened (no toast needed). `done` may be a function of what `fn` returns.
 * A file input inside the button (a label) stays in place, with its listeners and focus. Returns what `fn` returns. */
export async function morph(btn, fn, done) {
  if (!btn) return fn();
  unnudge(btn);
  let was = label(btn);
  btn.style.minWidth = btn.offsetWidth + 'px'; // the spinner keeps the button's width
  btn.classList.add('busy'); btn.setAttribute('aria-busy', 'true');
  try {
    const r = await fn(), text = typeof done === 'function' ? done(r) : done;
    was = label(btn); // fn may have given the button a new text ("Change photo"): that one comes back
    btn.classList.remove('busy'); btn.removeAttribute('aria-busy'); btn.style.minWidth = '';
    relabel(btn, CHECK + '<span>' + esc(text) + '</span>'); btn.classList.add('done');
    say(text);
    await new Promise((ok) => setTimeout(ok, 1400));
    return r;
  } finally {
    btn.classList.remove('busy', 'done'); btn.removeAttribute('aria-busy'); btn.style.minWidth = '';
    if (label(btn) !== was) relabel(btn, was);
  }
}
const nudged = new Map(); // button -> what it said before, and the timer that brings that back
function unnudge(btn) {
  const n = nudged.get(btn); if (!n) return;
  clearTimeout(n.timer); nudged.delete(btn); btn.classList.remove('done', 'tight'); btn.style.flex = btn.style.height = '';
  if (btn.isConnected) relabel(btn, n.was);
}
/** What is still missing ("Choose a file first"), said for a moment by the button you pressed. */
export function nudge(btn, text, ms = 2200) {
  const on = nudged.get(btn), was = on ? on.was : label(btn);
  clearTimeout(on?.timer);
  if (on?.text !== text) {
    const { offsetTop: top, offsetWidth: w, offsetHeight: h } = btn;
    btn.classList.add('done');
    relabel(btn, '<span>' + esc(text) + '</span>', () => {
      if (btn.offsetTop === top && btn.offsetHeight <= h) return; // else too wide for its line (phone): it keeps its size, with the text on two lines, so the page stays still
      btn.classList.add('tight'); btn.style.flex = `0 0 ${w}px`; btn.style.height = h + 'px';
    });
  }
  say(text);
  nudged.set(btn, { was, text, timer: setTimeout(unnudge, ms, btn) });
}
/** A search button: spins while `fn` looks. `fn` says itself what it found, or with nudge() that there is nothing. */
export async function seek(btn, fn) {
  unnudge(btn);
  btn.style.minWidth = btn.offsetWidth + 'px'; btn.disabled = true;
  btn.classList.add('busy'); btn.setAttribute('aria-busy', 'true');
  say(tr('Searching…'));
  const stop = () => { btn.classList.remove('busy'); btn.removeAttribute('aria-busy'); btn.style.minWidth = ''; btn.disabled = false; };
  try { return await fn(stop); } finally { stop(); }
}
/** New label, with the width eased from the old one to the new one. */
const label = (btn) => [...btn.childNodes].filter((n) => n.nodeName !== 'INPUT').map((n) => n.outerHTML ?? esc(n.textContent)).join('');
function relabel(btn, html, fit) { // `fit` may still adjust the button before its new width is measured
  const from = btn.getBoundingClientRect().width;
  [...btn.childNodes].forEach((n) => { if (n.nodeName !== 'INPUT') n.remove(); }); // the input is never moved: it keeps focus and listeners
  btn.insertAdjacentHTML('beforeend', html); fit?.();
  const to = btn.getBoundingClientRect().width;
  if (Math.abs(from - to) < 1 || still()) return;
  btn.style.whiteSpace = 'nowrap'; btn.style.overflow = 'hidden'; // the label never wraps while the width moves
  btn.animate([{ width: from + 'px' }, { width: to + 'px' }], { duration: 340, easing: 'cubic-bezier(.2,.8,.2,1)' })
    .finished.catch(() => {}).finally(() => { btn.style.whiteSpace = btn.style.overflow = ''; });
}
/** Screen readers hear this. One box that stays: many of them miss a message that comes with its own box. */
export function say(text) {
  let box = document.getElementById('say');
  if (!box) { box = Object.assign(document.createElement('div'), { id: 'say', className: 'vh' }); box.setAttribute('role', 'status'); document.body.append(box); }
  box.textContent = ''; requestAnimationFrame(() => { box.textContent = text; });
}

/** A short message at the bottom. `action` ([label, fn]) adds a button; `onDrop` runs once when the toast goes away. */
export function toast(msg, { action, onDrop } = {}) {
  let box = document.querySelector('body > .toasts');
  if (!box) {
    box = document.createElement('div'); box.className = 'toasts'; document.body.append(box);
    // reading the opened stack pauses every timer, like the toasts in Next.js apps
    box.addEventListener('mouseenter', () => live(box).forEach((t) => { clearTimeout(t.timer); t.left -= Date.now() - t.since; }));
    box.addEventListener('mouseleave', () => live(box).forEach((t) => arm(t, box, t.left)));
  }
  const el = document.createElement('div');
  el.className = 'toast';
  el.textContent = msg;
  el.onDrop = onDrop;
  if (action) {
    const b = Object.assign(document.createElement('button'), { type: 'button', className: 'tact', textContent: action[0] });
    b.addEventListener('click', (e) => { e.stopPropagation(); el.onDrop = null; action[1](); drop(el, box); }); // the toast's own click would only close it
    el.append(b);
  }
  el.addEventListener('click', () => drop(el, box)); // no need to wait for it
  box.append(el);
  live(box).slice(0, -TOAST_MAX).forEach((t) => drop(t, box)); // no hidden pile under the stack
  restack(box);
  say(action ? `${msg}. ${action[0]}` : msg);
  arm(el, box, action ? 8000 : 4000); // time to read it and still reach the button
}
const live = (box) => [...box.children].filter((t) => !t.classList.contains('out'));
function arm(t, box, ms) { clearTimeout(t.timer); t.left = ms; t.since = Date.now(); if (!box.matches(':hover')) t.timer = setTimeout(() => drop(t, box), ms); }
function drop(t, box) {
  clearTimeout(t.timer); t.classList.add('out'); restack(box);
  const done = t.onDrop; t.onDrop = null; done?.();
  setTimeout(() => { t.remove(); if (!box.children.length) box.remove(); }, 250);
}

/** Accessible confirmation dialog replacing window.confirm(). With `check` (a text) it also has a box to tick; the answer is then false or { checked }. */
export function confirmModal(msg, opts = {}) {
  const { okLabel = tr('Confirm'), cancelLabel = tr('Cancel'), danger = false, check = '', body = '', wire, read, wide = false } = typeof opts === 'string' ? { okLabel: opts } : opts;
  const opener = document.activeElement;
  return new Promise((resolve) => {
    const dlg = document.createElement('dialog');
    dlg.className = 'confirm-dlg' + (wide ? ' wide' : '');
    dlg.setAttribute('aria-labelledby', 'confirmMsg');
    dlg.innerHTML = html`<p id="confirmMsg" class="confirm-msg">${msg}</p>${body}${check ? html`<label class="confirm-check"><input type="checkbox"><span>${check}</span></label>` : ''}<div class="confirm-actions"><button type="button" class="btn ghost" value="cancel">${cancelLabel}</button><button type="button" class="${danger ? 'btn danger' : 'btn pri'}" value="ok">${okLabel}</button></div>`.__raw;
    let settled = false;
    const done = (ok) => {
      if (settled) return;
      settled = true;
      const value = ok && read ? read(dlg) : ok;
      dlg.classList.add('out');
      setTimeout(() => { dlg.close(); dlg.remove(); opener?.focus?.(); resolve(ok && check ? { checked: dlg.querySelector('input').checked } : value); }, matchMedia('(prefers-reduced-motion:reduce)').matches ? 0 : 140);
    };
    dlg.querySelector('[value="cancel"]').addEventListener('click', () => done(false));
    dlg.querySelector('[value="ok"]').addEventListener('click', () => done(true));
    dlg.addEventListener('cancel', (e) => { e.preventDefault(); done(false); });
    const since = performance.now(); // the second click of a double click lands beside the window that just opened
    dlg.addEventListener('click', (e) => { if (e.target === dlg && performance.now() - since > 400) done(false); });
    wire?.(dlg);
    document.body.append(dlg);
    dlg.showModal();
    dlg.querySelector(danger ? '[value="cancel"]' : '[value="ok"]')?.focus();
  });
}

/** Before 0.6 every browser remembered for itself whether to look for updates. Whoever had that off keeps it off, now on the server. */
export async function keepUpdatesOff() {
  let off = false;
  try { off = localStorage.getItem('playtrail-updates') === 'off'; } catch { /* storage blocked: nothing was remembered */ }
  if (off) await api('privacy', { method: 'POST', body: { service: 'github', on: false } });
  try { localStorage.removeItem('playtrail-updates'); } catch { /* as above */ }
  return off;
}
let upd = null;
export const checkUpdate = (now = false) => (now || !upd ? (upd = api(now ? 'update?now' : 'update').catch(() => { upd = null; return null; })) : upd); // now: the Check now button
