import { html, api, sleeve, avatar } from './lib.js';
import { tr } from './i18n.js';
import { by } from './ui.js';

const $ = (s) => document.querySelector(s);
let deps, items = [], hits0 = [], sel = 0, timer, seq = 0, opener = null, ctl = null;
const memo = new Map(); // term -> hits: typing back and forth costs nothing
const MEMO_MAX = 60;
const split = () => $('.pal').classList.contains('split'); // a loose search bar with the results below it (overlays.css)

/** The window grows out of the search button (or the "Search" tab) and shrinks back into it. */
function aim() {
  const from = [document.activeElement, $('#openPal'), $('[data-pal]')].find((el) => el?.matches?.('#openPal,[data-pal]') && el.offsetParent !== null);
  const pal = $('.pal'), t = from?.getBoundingClientRect();
  if (!t) return pal.style.removeProperty('transform-origin');
  // offsetLeft/Top ignore the closed (scaled) state; the scrim fills the viewport, so they are viewport coordinates
  pal.style.transformOrigin = `${t.left + t.width / 2 - pal.offsetLeft}px ${t.top + t.height / 2 - pal.offsetTop}px`;
}

/** kb: opened with the keyboard; that only fades (no grow from the button). */
export function openPalette(kb = false) {
  opener = document.activeElement;
  $('#scrim').classList.toggle('kb', kb === true);
  $('#scrim').setAttribute('aria-hidden', 'false');
  aim();
  $('#scrim').classList.add('open'); document.body.classList.add('pal-open');
  $('#app').inert = true; // Tab and screen readers stay inside the window
  $('#q').value = ''; sel = 0; $('#qClr').hidden = true;
  render([]);
  $('#q').focus({ preventScroll: true }); // inside the tap itself: iOS only opens the keyboard then
  fit(); window.visualViewport?.addEventListener('resize', fit);
}
/** The on-screen keyboard shrinks the visual viewport; keep the result list above it. */
const fit = () => $('#scrim').style.setProperty('--vvh', (window.visualViewport?.height ?? innerHeight) + 'px');
const close = () => {
  if (!$('#scrim').classList.contains('open')) return;
  aim(); $('#scrim').classList.remove('open'); $('#scrim').setAttribute('aria-hidden', 'true'); document.body.classList.remove('pal-open');
  $('#q').setAttribute('aria-expanded', 'false');
  $('#q').removeAttribute('aria-activedescendant');
  window.visualViewport?.removeEventListener('resize', fit);
  $('#app').inert = false;
  if (opener?.isConnected) opener.focus({ preventScroll: true }); // back to the button that opened it
  opener = null;
};

/** Bold the part of the title that matches what was typed. */
function mark(text, q) {
  const i = q ? text.toLowerCase().indexOf(q) : -1;
  return i < 0 ? html`${text}` : html`${text.slice(0, i)}<b>${text.slice(i, i + q.length)}</b>${text.slice(i + q.length)}`;
}

function build(hits) {
  const q = $('#q').value.trim().toLowerCase();
  if (!q && split()) return []; // nothing typed: only the bar
  const pages = deps.NAV.map(([i, l, h]) => ({ g: tr('Go to'), t: l, s: '', href: h, lead: html`<span class="ic">${deps.ic(i)}</span>` }))
    .filter((p) => !q || p.t.toLowerCase().includes(q));
  const found = hits.map((h) => ({
    g: tr({ artist: 'Artists', album: 'Albums', track: 'Tracks' }[h.kind]), t: h.title, q: true, s: h.sub ? html`${by(h)}` : '',
    href: h.kind === 'artist' ? `/artist/${h.id}` : `/album/${h.albumId || h.id}`,
    lead: h.kind === 'artist' ? avatar(h.id, h.title, h.image, 64) : sleeve(h.albumId || h.id, h.title, h.image, 64),
  }));
  return [...found, ...pages].slice(0, 12);
}

/** wait: the server is still being asked. A closed list stays closed until the answer, an open one keeps its rows instead of "nothing found". */
function render(hits, wait = false) {
  hits0 = hits;
  items = build(hits);
  const typed = Boolean($('#q').value.trim()), quiet = split() && (!typed || (wait && !(items.length && $('.pal').classList.contains('has'))));
  if (!quiet || !typed) $('.pal').classList.toggle('has', !quiet);
  if ($('#scrim').classList.contains('open')) $('#q').setAttribute('aria-expanded', String(!split() || $('.pal').classList.contains('has')));
  if (quiet) { items = []; return $('#q').removeAttribute('aria-activedescendant'); } // the old rows stay in view, but Enter does nothing
  sel = Math.min(sel, Math.max(items.length - 1, 0));
  let g = '';
  $('#res').innerHTML = items.length
    ? items.map((x, i) => { const head = x.g !== g ? html`<div class="grp" role="presentation">${x.g}</div>`.__raw : ''; g = x.g;
        return head + html`<div class="row ${i === sel ? 'sel' : ''}" id="pal-opt-${i}" role="option" aria-selected="${String(i === sel)}" data-i="${i}">${x.lead}<div class="meta"><div class="t">${x.q ? mark(x.t, $('#q').value.trim().toLowerCase()) : x.t}</div>${x.s ? html`<div class="s">${x.s}</div>` : ''}</div><span class="go" aria-hidden="true">↵</span></div>`.__raw; }).join('')
    : html`<div class="none" role="status">${$('#q').value.trim() ? html`${tr('Nothing found for')} <b>${$('#q').value.trim()}</b>` : tr('Type to search')}</div>`.__raw;
  if (items.length) $('#q').setAttribute('aria-activedescendant', `pal-opt-${sel}`);
  else $('#q').removeAttribute('aria-activedescendant');
  $('#res').querySelectorAll('.sl,.av,.ic').forEach((c) => (c.style.width = '36px'));
  $('#res').querySelectorAll('img').forEach((i) => { if (i.complete && i.naturalWidth) i.classList.add('on', 'i'); });
  $('#res .sel')?.scrollIntoView({ block: 'nearest' });
}

/** Arrow keys only move the highlight; rebuilding the list would reload every picture. */
function moveSel(n) {
  const rows = $('#res').querySelectorAll('[data-i]');
  if (!items.length) return;
  rows[sel]?.classList.remove('sel'); rows[sel]?.setAttribute('aria-selected', 'false');
  sel = Math.max(0, Math.min(n, rows.length - 1));
  rows[sel].classList.add('sel'); rows[sel].setAttribute('aria-selected', 'true');
  $('#q').setAttribute('aria-activedescendant', rows[sel].id);
  rows[sel].scrollIntoView({ block: 'nearest' });
}

const go = (href) => { close(); deps.navigate(href); };
const pick = (i) => { if (items[i]) go(items[i].href); };

async function search() {
  const q = $('#q').value.trim(), mine = ++seq;
  ctl?.abort(); // a slower answer to an older term must not overwrite this one
  if (!q) { $('#palBar').classList.remove('busy'); return render([]); }
  const key = q.toLowerCase();
  if (memo.has(key)) { $('#palBar').classList.remove('busy'); return render(memo.get(key)); }
  $('#palBar').classList.add('busy');
  ctl = new AbortController();
  try {
    const hits = await api('search?q=' + encodeURIComponent(q), { signal: ctl.signal });
    if (memo.size >= MEMO_MAX) memo.delete(memo.keys().next().value);
    memo.set(key, hits);
    if (mine === seq) render(hits);
  } catch { if (mine === seq) render(hits0); /* offline or logged out: what we have. Aborted: a newer search answers */ }
  if (mine === seq) $('#palBar').classList.remove('busy');
}

export function initPalette(d) {
  deps = d;
  // keep showing the last results while typing, only the page links follow the text: no flicker per letter
  $('#palIc').innerHTML = d.ic('search').__raw; $('#qClr').innerHTML = d.ic('close').__raw;
  const sync = () => { $('#qClr').hidden = !$('#q').value; };
  $('#q').addEventListener('input', () => {
    sel = 0; sync(); render($('#q').value.trim() ? hits0 : [], true); clearTimeout(timer);
    timer = setTimeout(search, memo.has($('#q').value.trim().toLowerCase()) ? 0 : 50);
  });
  $('#qClr').addEventListener('click', () => { $('#q').value = ''; sync(); sel = 0; search(); $('#q').focus(); });
  $('#res').addEventListener('click', (e) => {
    const a = e.target.closest('[data-artist]'), r = e.target.closest('[data-i]');
    if (a) { e.stopPropagation(); go('/artist/' + a.dataset.artist); } // app.js would open it too, but leaves this window open
    else if (r) pick(+r.dataset.i);
  });
  $('#scrim').addEventListener('click', (e) => { if (e.target.id === 'scrim') close(); });
  addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === 'k') { if (document.querySelector('#login:not([hidden])') || document.documentElement.classList.contains('wr-on')) return; e.preventDefault(); $('#scrim').classList.contains('open') ? close() : openPalette(true); return; }
    if (!$('#scrim').classList.contains('open')) return;
    if (e.key === 'Tab') { e.preventDefault(); const c = $('#qClr'); (document.activeElement === $('#q') && !c.hidden ? c : $('#q')).focus(); } // the field and its clear button
    else if (e.key === 'Escape') close();
    else if (e.key === 'ArrowDown') { e.preventDefault(); moveSel(sel + 1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); moveSel(sel - 1); }
    else if (e.key === 'Enter') { e.preventDefault(); pick(sel); }
  });
}
