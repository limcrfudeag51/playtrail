// Right-click menu on albums, artists and tracks: open, new tab, search on Spotify/Tidal, copy, delete a listen.
// Shift + right-click, text inputs and selected text keep the browser's own menu.
import { html, toast } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const TARGET = 'a[href^="/album/"], a[href^="/artist/"]';
let menu = null, ctl = null, remove = null; // remove(key, title): deletes a listen (from app.js)

async function copy(text) {
  try { if (navigator.clipboard && isSecureContext) return await navigator.clipboard.writeText(text); } catch { /* try the old way below */ }
  // plain http has no clipboard API; Safari only copies from a focused, selected field
  const t = Object.assign(document.createElement('textarea'), { value: text, readOnly: true });
  t.style.cssText = 'position:fixed;top:0;left:0;opacity:0;pointer-events:none';
  document.body.append(t); t.focus({ preventScroll: true }); t.select(); t.setSelectionRange(0, text.length);
  const ok = document.execCommand('copy'); t.remove();
  if (!ok) throw new Error('copying failed');
}

/** The menu items for one link; each is [label, action] or '-' for a line. */
function itemsFor(a) {
  const row = a.closest('.row, .tile') || a, title = row.querySelector('.t')?.textContent.trim() || '';
  const sub = row.querySelector('.s')?.textContent.trim() || '', artist = a.matches('[href^="/artist/"]');
  const q = encodeURIComponent(`${artist ? '' : sub.split(/,| · /)[0]} ${title}`.trim());
  const del = row.querySelector('[data-del]'), key = row.dataset.listen;
  return [
    [tr('Open'), () => a.click(), false, 'open'],
    [tr('Open in new tab'), () => open(a.href, '_blank', 'noopener'), false, 'newtab'],
    '-',
    [tr('Search on Spotify'), () => open(`https://open.spotify.com/search/${q}`, '_blank', 'noopener'), false, 'spotify'],
    [tr('Search on Tidal'), () => open(`https://tidal.com/search?q=${q}`, '_blank', 'noopener'), false, 'tidal'],
    '-',
    [tr('Copy name'), () => copy(title).then(() => toast(tr('Name copied')), () => toast(tr('Copying failed'))), false, 'copy'],
    [tr('Copy link'), () => copy(a.href).then(() => toast(tr('Link copied')), () => toast(tr('Copying failed'))), false, 'link'],
    ...(del ? ['-', [tr('Delete listen'), () => del.click(), true, 'trash']] : key && remove ? ['-', [tr('Delete listen'), () => remove(key, title), true, 'trash']] : []),
  ];
}

function close(focusBack = false) {
  if (!menu) return;
  const m = menu, from = m.from; ctl.abort(); menu = null;
  m.inert = true; m.classList.add('out'); setTimeout(() => m.remove(), 120);
  if (focusBack) from?.focus({ preventScroll: true });
}

function show(a, x, y, kb) {
  close();
  const items = itemsFor(a);
  menu = document.createElement('div');
  menu.className = 'pop ctx'; menu.setAttribute('role', 'menu'); menu.from = a;
  menu.innerHTML = html`${items.map((it, i) => (it === '-' ? html`<hr>` : html`<button type="button" role="menuitem" data-i="${i}" class="${it[2] ? 'danger' : ''}">${it[3] ? ic(it[3]) : ''}${it[0]}</button>`))}`.__raw;
  document.body.append(menu);
  const r = menu.getBoundingClientRect(); // stays on screen, opens up/left when there is no room
  menu.style.left = Math.max(8, x + r.width > innerWidth - 8 ? x - r.width : x) + 'px';
  menu.style.top = Math.max(8, y + r.height > innerHeight - 8 ? y - r.height : y) + 'px';
  menu.style.transformOrigin = `${x + r.width > innerWidth - 8 ? 'right' : 'left'} ${y + r.height > innerHeight - 8 ? 'bottom' : 'top'}`;
  const btns = [...menu.querySelectorAll('button')];
  if (kb) btns[0].focus();
  ctl = new AbortController();
  const sig = { signal: ctl.signal, capture: true };
  menu.addEventListener('click', (e) => { const b = e.target.closest('[data-i]'); if (b) { const act = items[b.dataset.i][1]; act(); close(); } }); // act first: copying needs the click to still be going on
  addEventListener('pointerdown', (e) => { if (!menu.contains(e.target)) close(); }, sig);
  addEventListener('keydown', (e) => {
    const i = btns.indexOf(document.activeElement);
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); }
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); e.stopPropagation(); btns[(i + (e.key === 'ArrowDown' ? 1 : btns.length - 1)) % btns.length].focus(); }
    else if (e.key === 'Tab') close();
  }, sig);
  for (const ev of ['scroll', 'resize', 'blur']) addEventListener(ev, (e) => { if (ev !== 'blur' || e.target === window) close(); }, sig); // a link losing focus to the menu is not the window losing focus
}

export function initContextMenu(opts = {}) {
  remove = opts.remove || null;
  document.addEventListener('contextmenu', (e) => {
    const a = e.target.closest?.(TARGET);
    if (!a || e.shiftKey || String(getSelection()).trim() || a.closest('.wr, .pal')) { close(); return; }
    e.preventDefault();
    const kb = e.button !== 2 && !e.clientX && !e.clientY; // menu key or Shift+F10: under the item
    const r = a.getBoundingClientRect();
    show(a, kb ? r.left + 12 : e.clientX, kb ? r.top + Math.min(r.height, 48) : e.clientY, kb);
  });
}
