// One segmented control for the whole app: Day/Week/Month, Artists/Albums/Tracks and the tabs in the edit window.
// A white thumb slides under the active item with a spring.
import { html, raw, esc } from './lib.js';
import { spring } from './spring.js';

/** items: [key, label, href?]. With an href the items are links (aria-current), otherwise tabs (aria-selected). */
export const seg = (items, cur, { attr = '', label = '', cls = '' } = {}) => {
  const links = items.some((i) => i[2]);
  const aLabel = label ? ` aria-label="${esc(label)}"` : '';
  return html`<div class="seg ${cls}" ${raw(links ? `aria-label="${esc(label)}"` : `role="tablist"${aLabel}`)}><i class="thumb" aria-hidden="true"></i>${items.map(([k, l, h]) => h
    ? html`<a href="${h}" class="${k === cur ? 'on' : ''}" ${raw(k === cur ? 'aria-current="page"' : '')}>${l}</a>`
    : html`<button type="button" role="tab" class="${k === cur ? 'on' : ''}" aria-selected="${String(k === cur)}" ${raw(attr)}="${k}">${l}</button>`)}</div>`;
};

/** Segmented controls that carry a thumb (the edit window's tabs are placed by slide()). */
export const segs = (root) => [...root.querySelectorAll('.seg')].filter((g) => g.querySelector('.thumb'));
export const measure = (g) => { const t = g.querySelector('.thumb'); return t ? { left: t.offsetLeft, width: t.offsetWidth } : null; };

const running = new Map(); // key -> springs, so a new click inherits the speed of the one before
/** Puts the thumb under the active item; when `from` is given it glides there from the old spot. */
export function place(g, key, from) {
  const b = g.querySelector('.on'), t = g.querySelector('.thumb');
  if (!b || !t) return;
  const set = (l, w) => { t.style.left = l + 'px'; t.style.width = w + 'px'; };
  const old = running.get(key);
  old?.l.stop(); old?.w.stop();
  if (!from || (from.left === b.offsetLeft && from.width === b.offsetWidth) || matchMedia('(prefers-reduced-motion:reduce)').matches) { running.delete(key); set(b.offsetLeft, b.offsetWidth); return; }
  let left = from.left, width = from.width;
  const cfg = { response: 0.38, damping: 0.78 };
  const l = spring({ ...cfg, from: from.left, to: b.offsetLeft, velocity: old?.l.velocity ?? 0, onUpdate: (x) => { left = x; set(left, width); } });
  const w = spring({ ...cfg, from: from.width, to: b.offsetWidth, velocity: old?.w.velocity ?? 0, onUpdate: (x) => { width = x; set(left, width); }, onDone: () => { if (running.get(key)?.w === w) running.delete(key); } });
  running.set(key, { l, w }); // removed when done, so closed edit windows are not kept
}

// Arrow keys move along a tablist, as screen-reader users expect; the edit window handles its own tabs.
document.addEventListener('keydown', (e) => {
  if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
  const b = e.target.closest?.('.seg[role="tablist"] > [role="tab"]');
  if (!b || b.hasAttribute('data-etab')) return;
  const all = [...b.parentElement.querySelectorAll('[role="tab"]')];
  const next = all[(all.indexOf(b) + (e.key === 'ArrowRight' ? 1 : -1) + all.length) % all.length];
  e.preventDefault(); next.focus(); next.click();
});

/** Marks one item active (used by the edit window, which switches panes itself) and slides the thumb. */
export function activate(g, btn) {
  const from = measure(g);
  g.querySelectorAll('button').forEach((x) => { x.classList.toggle('on', x === btn); x.setAttribute('aria-selected', String(x === btn)); });
  place(g, g, from);
}
