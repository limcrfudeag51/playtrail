// Small helpers: escaped templates, API calls, formatting and generated artwork.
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

export async function api(path, opts = {}) {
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
  if (!res.ok) throw new Error(tr(data.error || 'Something went wrong'));
  return data;
}

/** Downloads a file returned by a POST API endpoint (carries CSRF header + session auth). */
export async function apiDownload(path, fallbackName = 'download') {
  const res = await reach('/api/v1/' + path, {
    method: 'POST',
    headers: { 'X-Playtrail': '1' },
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

export const fmtNum = (n) => Number(n || 0).toLocaleString(NUMLOC, NUMOPT);
export const hm = (ts) => new Date(ts * 1000).toLocaleTimeString(LOC, TIME);
/** An hour of the day (0-23) in the chosen clock: 13:00 or 1 PM. */
export const hourLabel = (h) => (CLOCK === '12' ? new Date(2000, 0, 1, h).toLocaleTimeString(LOC, { hour: 'numeric', hour12: true }) : `${h}:00`);
export const fmtDate = (ts) => new Date(ts * 1000).toLocaleDateString(LOC, { day: 'numeric', month: 'long', year: 'numeric' });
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
  return diff === 0 ? tr('Today') : diff === 1 ? tr('Yesterday') : d.toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' });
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
  else g = `<text x="8" y="86" font-family="Bricolage Grotesque,sans-serif" font-weight="800" font-size="104" fill="${fg}" letter-spacing="-6">${L}</text><rect x="62" y="12" width="26" height="9" fill="${ac}"/>`;
  return `<svg viewBox="0 0 100 100" aria-hidden="true"><rect width="100" height="100" fill="${bg}"/>${g}</svg>`;
}

export function avatarSvg(id, name = '') {
  const [bg, fg, ac] = PAL[mix(id + 3) % PAL.length], g = 'g' + id;
  const ini = name.replace(/&/g, ' ').split(/\s+/).filter((w) => /^\p{Lu}/u.test(w)).slice(0, 2).map((w) => [...w][0]).join('') || [...name][0] || '?';
  return `<svg viewBox="0 0 100 100" aria-hidden="true"><defs><linearGradient id="${g}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${bg}"/><stop offset="1" stop-color="${ac}" stop-opacity=".75"/></linearGradient></defs><rect width="100" height="100" fill="${bg}"/><rect width="100" height="100" fill="url(#${g})"/><text x="50" y="63" text-anchor="middle" font-family="Bricolage Grotesque,sans-serif" font-weight="700" font-size="38" fill="${fg}">${esc(ini)}</text></svg>`;
}

export const imgTag = (image, size) => (image ? `<img loading="${size >= 600 ? 'eager' : 'lazy'}" decoding="async" src="/img/${encodeURIComponent(image)}/${size}" alt="">` : '');
/** Album/track cover and artist avatar. */
export const sleeve = (id, title, image, size = 128) => html`<span class="sl${image ? ' has-img' : ''}">${raw(sleeveSvg(id, title))}${raw(imgTag(image, size))}</span>`;
export const avatar = (id, name, image, size = 128) => html`<span class="av${image ? ' has-img' : ''}">${raw(avatarSvg(id, name))}${raw(imgTag(image, size))}</span>`;

/** 4500 s -> "1 h 15 min", 1800 s -> "30 min". */
export const hours = (sec) => { const m = Math.round((sec || 0) / 60); return m >= 60 ? `${fmtNum(Math.floor(m / 60))} ${tr('h')}${m % 60 ? ` ${m % 60} min` : ''}` : `${m} min`; };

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
/** A save button that spins while `fn` runs, then shows a check and `done` for a moment. Returns what `fn` returns. */
export async function morph(btn, fn, done) {
  if (!btn) return fn();
  const was = btn.innerHTML;
  btn.style.minWidth = btn.offsetWidth + 'px'; // the label changes, the button must not jump
  btn.classList.add('busy'); btn.setAttribute('aria-busy', 'true');
  try {
    const r = await fn();
    btn.classList.remove('busy');
    btn.innerHTML = CHECK + esc(done); btn.classList.add('done');
    await new Promise((ok) => setTimeout(ok, 800));
    return r;
  } finally {
    btn.classList.remove('busy', 'done'); btn.removeAttribute('aria-busy');
    btn.innerHTML = was; btn.style.minWidth = '';
  }
}

/** A short message at the bottom. `action` ([label, fn]) adds a button; `onDrop` runs once when the toast goes away. */
export function toast(msg, { action, onDrop } = {}) {
  const host = document.querySelector('dialog.swin[open]') || document.body; // above the settings window, which sits in the top layer
  let box = host.querySelector(':scope > .toasts');
  if (!box) {
    box = document.createElement('div'); box.className = 'toasts'; host.append(box);
    // reading the opened stack pauses every timer, like the toasts in Next.js apps
    box.addEventListener('mouseenter', () => live(box).forEach((t) => { clearTimeout(t.timer); t.left -= Date.now() - t.since; }));
    box.addEventListener('mouseleave', () => live(box).forEach((t) => arm(t, box, t.left)));
  }
  const el = document.createElement('div');
  el.className = 'toast';
  el.setAttribute('role', 'status');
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
  arm(el, box, action ? 8000 : 4000); // time to read it and still reach the button
}
const live = (box) => [...box.children].filter((t) => !t.classList.contains('out'));
function arm(t, box, ms) { clearTimeout(t.timer); t.left = ms; t.since = Date.now(); if (!box.matches(':hover')) t.timer = setTimeout(() => drop(t, box), ms); }
function drop(t, box) {
  clearTimeout(t.timer); t.classList.add('out'); restack(box);
  const done = t.onDrop; t.onDrop = null; done?.();
  setTimeout(() => { t.remove(); if (!box.children.length) box.remove(); }, 250);
}

/** Accessible confirmation dialog replacing window.confirm(). */
export function confirmModal(msg, opts = {}) {
  const { okLabel = tr('Confirm'), cancelLabel = tr('Cancel'), danger = false } = typeof opts === 'string' ? { okLabel: opts } : opts;
  const opener = document.activeElement;
  return new Promise((resolve) => {
    const dlg = document.createElement('dialog');
    dlg.className = 'confirm-dlg';
    dlg.setAttribute('aria-labelledby', 'confirmMsg');
    dlg.innerHTML = html`<p id="confirmMsg" class="confirm-msg">${msg}</p><div class="confirm-actions"><button type="button" class="btn ghost" value="cancel">${cancelLabel}</button><button type="button" class="${danger ? 'btn danger' : 'btn pri'}" value="ok">${okLabel}</button></div>`.__raw;
    let settled = false;
    const done = (ok) => {
      if (settled) return;
      settled = true;
      dlg.classList.add('out');
      setTimeout(() => { dlg.close(); dlg.remove(); opener?.focus?.(); resolve(ok); }, matchMedia('(prefers-reduced-motion:reduce)').matches ? 0 : 140);
    };
    dlg.querySelector('[value="cancel"]').addEventListener('click', () => done(false));
    dlg.querySelector('[value="ok"]').addEventListener('click', () => done(true));
    dlg.addEventListener('cancel', (e) => { e.preventDefault(); done(false); });
    dlg.addEventListener('click', (e) => { if (e.target === dlg) done(false); });
    document.body.append(dlg);
    dlg.showModal();
    dlg.querySelector(danger ? '[value="cancel"]' : '[value="ok"]')?.focus();
  });
}

/** "Check for updates" in Settings; on unless switched off. The page asks its own server, which asks GitHub. */
const UPD = 'playtrail-updates';
export const updatesOn = () => { try { return localStorage.getItem(UPD) !== 'off'; } catch { return true; } };
export const setUpdates = (on) => { try { localStorage.setItem(UPD, on ? 'on' : 'off'); } catch { /* storage blocked: only this page */ } };
let upd = null;
export const checkUpdate = (now = false) => (now || !upd ? (upd = api(now ? 'update?now' : 'update').catch(() => { upd = null; return null; })) : upd); // now: the Check now button
