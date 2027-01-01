// The floating menu: right-click on albums, artists and tracks (open, new tab, copy, delete a listen) and the profile button.
// Shift + right-click, text inputs and selected text keep the browser's own menu.
import { html, raw, toast } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';
import { play, playKey, playMode } from './play.js';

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

/** The menu items for one link; each is [label, action, danger, icon, chosen] or '-' for a line. */
function itemsFor(a) {
  const row = a.closest('.row, .tile') || a, title = row.querySelector('.t')?.textContent.trim() || '';
  const del = row.querySelector('[data-del]'), key = row.dataset.listen;
  return [
    [tr('Open'), () => a.click(), false, 'open'],
    [tr('Open in new tab'), () => open(a.href, '_blank', 'noopener'), false, 'newtab'],
    ...(playMode() !== 'off' && playKey(a) ? [[tr('Play on Spotify'), () => play(playKey(a)), false, 'play']] : []),
    '-',
    [tr('Copy name'), () => copy(title).then(() => toast(tr('Name copied')), () => toast(tr('Copying failed'))), false, 'copy'],
    [tr('Copy link'), () => copy(a.href).then(() => toast(tr('Link copied')), () => toast(tr('Copying failed'))), false, 'link'],
    ...(del ? ['-', [tr('Delete listen'), () => del.click(), true, 'trash']] : key && remove ? ['-', [tr('Delete listen'), () => remove(key, title), true, 'trash']] : []),
  ];
}

function close(focusBack = false) {
  if (!menu) return;
  const m = menu, from = m.from; ctl.abort(); menu = null;
  m.toggle?.setAttribute('aria-expanded', 'false');
  m.inert = true; m.classList.add('out'); setTimeout(() => m.remove(), 120);
  if (focusBack) from?.focus({ preventScroll: true });
}

function show(a, x, y, kb, items = itemsFor(a)) {
  close();
  menu = document.createElement('div');
  menu.className = 'pop ctx'; menu.setAttribute('role', 'menu'); menu.from = a;
  menu.innerHTML = html`${items.map((it, i) => (it === '-' ? html`<hr>` : html`<button type="button" role="${it[4] === undefined ? 'menuitem' : 'menuitemradio'}"${it[4] === undefined ? '' : raw(` aria-checked="${it[4]}"`)} data-i="${i}" class="${it[2] ? 'danger' : ''}">${it[3] ? ic(it[3]) : ''}${it[0]}</button>`))}`.__raw;
  document.body.append(menu);
  const r = menu.getBoundingClientRect(); // stays on screen, opens up/left when there is no room
  menu.style.left = Math.max(8, x + r.width > innerWidth - 8 ? x - r.width : x) + 'px';
  menu.style.top = Math.max(8, y + r.height > innerHeight - 8 ? y - r.height : y) + 'px';
  menu.style.transformOrigin = `${x + r.width > innerWidth - 8 ? 'right' : 'left'} ${y + r.height > innerHeight - 8 ? 'bottom' : 'top'}`;
  const btns = [...menu.querySelectorAll('button')];
  if (kb) (menu.querySelector('[aria-checked=true]') || btns[0]).focus();
  ctl = new AbortController();
  const sig = { signal: ctl.signal, capture: true };
  menu.addEventListener('click', (e) => { const b = e.target.closest('[data-i]'); if (b) { const act = items[b.dataset.i][1]; act(); close(); } }); // act first: copying needs the click to still be going on
  addEventListener('pointerdown', (e) => { if (!menu.contains(e.target) && !menu.toggle?.contains(e.target)) close(); }, sig); // the menu's own button closes it on click
  addEventListener('keydown', (e) => {
    const i = btns.indexOf(document.activeElement);
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); }
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); e.stopPropagation(); btns[(i + (e.key === 'ArrowDown' ? 1 : btns.length - 1)) % btns.length].focus(); }
    else if (e.key === 'Home' || e.key === 'End') { e.preventDefault(); e.stopPropagation(); btns.at(e.key === 'Home' ? 0 : -1).focus(); }
    else if (e.key === 'Tab') close();
    else if (/^[^\s]$/.test(e.key) && !e.metaKey && !e.ctrlKey && !e.altKey) { // a letter jumps to the next item that starts with it, as in the browser's own list
      e.preventDefault(); e.stopPropagation();
      [...btns.slice(i + 1), ...btns.slice(0, i + 1)].find((b) => b.textContent.trim().toLowerCase().startsWith(e.key.toLowerCase()))?.focus();
    }
  }, sig);
  for (const ev of ['scroll', 'resize', 'blur']) addEventListener(ev, (e) => { if (ev === 'scroll' ? !menu.contains(e.target) : ev !== 'blur' || e.target === window) close(); }, sig); // a link losing focus to the menu is not the window losing focus
}

/** A menu hanging under a button (above it when there is more room), right edges aligned; the same button closes it again. */
export function openMenu(btn, items, kb) {
  if (menu?.toggle === btn) { close(); return; }
  const r = btn.getBoundingClientRect();
  show(btn, r.right, r.bottom + 8, kb, items);
  menu.toggle = btn; btn.setAttribute('aria-expanded', 'true');
  if (btn.matches('.picker')) menu.style.width = Math.max(r.width, 160) + 'px'; // exactly under its button, so it opens where you click
  menu.style.left = Math.max(8, r.right - menu.offsetWidth) + 'px';
  const below = innerHeight - r.bottom - 16, above = r.top - 16, up = Math.min(menu.offsetHeight, 360) > below && above > below;
  menu.style.maxHeight = Math.min(up ? above : below, 360) + 'px'; // a long list scrolls inside
  menu.style.top = (up ? r.top - 8 - menu.offsetHeight : r.bottom + 8) + 'px';
  menu.style.transformOrigin = up ? 'right bottom' : 'right top';
  const on = menu.querySelector('[aria-checked=true]');
  if (on) menu.scrollTop = on.offsetTop - (menu.clientHeight - on.offsetHeight) / 2;
}

/** A list to choose from in Playtrail's own style. The hidden <select> keeps the value, so forms and change events work as usual. */
export const picker = (attrs, label, options, value = options[0][0]) => html`<select hidden ${raw(attrs)}>${options.map(([v, l]) => html`<option value="${v}" ${v === value ? 'selected' : ''}>${l}</option>`)}</select><button class="field picker" type="button" aria-haspopup="menu" aria-expanded="false"><span class="vh">${label}: </span><span data-value>${options.find(([v]) => v === value)[1]}</span>${ic('down')}</button>`;

/** Shows another choice in the menu of this select, without telling anyone. */
export function setPicker(sel, value) { sel.value = value; sel.nextElementSibling.querySelector('[data-value]').textContent = sel.selectedOptions[0]?.text || ''; }

export function wirePickers(root) {
  const open = (btn, kb) => {
    const sel = btn.previousElementSibling;
    openMenu(btn, [...sel.options].map((o) => [o.text, () => {
      btn.focus({ preventScroll: true });
      if (o.value === sel.value) return;
      sel.value = o.value; btn.querySelector('[data-value]').textContent = o.text;
      sel.dispatchEvent(new Event('change', { bubbles: true }));
    }, false, '', o.selected]), kb);
  };
  root.addEventListener('click', (e) => { const b = e.target.closest('.picker'); if (b) open(b, !e.detail); });
  root.addEventListener('keydown', (e) => {
    const b = e.target.closest('.picker');
    if (b && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) { e.preventDefault(); if (b.getAttribute('aria-expanded') !== 'true') open(b, true); }
  });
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
