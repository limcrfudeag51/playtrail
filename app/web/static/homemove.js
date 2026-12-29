// Dragging the parts of Home into another order, on Home itself. While you drag, every part shrinks to a card, so all
// of them fit on the screen and you see where it ends up. homegrids.js draws the parts and saves the order.
import { toast, AuthError } from './lib.js';
import { tr } from './i18n.js';
import { state, reduced } from './ui.js';
import { groups, isList, partName, saveOrder } from './homegrids.js';

const GAP = 12, SIDE = 32, PAD = 12, CARD = [76, 150]; // px; two lists stand side by side, SIDE apart
const EASE = 'cubic-bezier(.2,.8,.2,1)';
const partsOf = (view) => [...view.querySelectorAll('.hpart')];
const kindOf = (part) => part.dataset.part;

/** Whoever moved gets there from where it was; from holds the places before the change. */
function glide(els, from, ms = 320) {
  if (reduced()) return;
  els.forEach((el) => {
    const a = from.get(el), b = el.getBoundingClientRect();
    if (!a || (Math.abs(a.left - b.left) < 1 && Math.abs(a.top - b.top) < 1)) return;
    el.animate([{ translate: `${a.left - b.left}px ${a.top - b.top}px` }, { translate: '0 0' }], { duration: ms, easing: EASE, id: 'glide' });
  });
}
/** Where everything is on the screen now, also halfway a glide. */
function rects(els) {
  const at = new Map(els.map((el) => [el, el.getBoundingClientRect()]));
  els.forEach((el) => el.getAnimations().filter((a) => a.id === 'glide').forEach((a) => a.cancel()));
  return at;
}

/** Puts the parts in this order, in the same containers as inOrder() in homegrids.js. */
function arrange(view, seq) {
  const part = Object.fromEntries(partsOf(view).map((p) => [kindOf(p), p])), old = [...view.querySelectorAll('.hcols')], hint = view.querySelector('.cpentry:not(.top2 *)');
  view.classList.remove('enter'); // or everything that moves plays its entrance again
  let above = hint;
  if (hint && !seq.some((k) => isList(part[k]))) { view.append(hint); above = null; }
  groups(seq, (k) => isList(part[k])).forEach((g) => {
    if (!isList(part[g[0]])) { view.append(part[g[0]]); return; }
    if (above) { view.append(above); above = null; }
    const cols = document.createElement('div');
    cols.className = 'cols hcols' + (g.length > 1 ? '' : ' one');
    cols.append(...g.map((k) => part[k])); view.append(cols);
  });
  old.forEach((c) => c.remove());
}
const fullOrder = (seq) => { const next = [...seq]; return state.me.grids.order.map((k) => (seq.includes(k) ? next.shift() : k)); }; // what is hidden keeps its place

let saving = Promise.resolve();
function keep(view, seq, was) {
  const order = fullOrder(seq), before = state.me.grids.order;
  state.me.grids.order = order;
  saving = saving.then(() => saveOrder(order)).catch((err) => {
    if (state.me?.grids?.order === order) { state.me.grids.order = before; if (partsOf(view).length === was.length) arrange(view, was); }
    if (!(err instanceof AuthError)) toast(err.message || tr('Something went wrong'));
  });
}

function lift(view, part, grip, id) {
  const parts = partsOf(view), all = [view.querySelector('.top2'), ...parts], was = parts.map(kindOf), kind = kindOf(part), home = scrollY;
  const byKind = Object.fromEntries(parts.map((p) => [kindOf(p), p]));
  const probe = document.createElement('div'); probe.className = 'cols hcols'; view.append(probe);
  const two = getComputedStyle(probe).gridTemplateColumns.split(' ').length > 1; probe.remove();
  const from = rects(all), bar = document.querySelector('.top').offsetHeight, tabs = document.querySelector('#tabbar')?.offsetHeight || 0;
  view.style.minHeight = view.offsetHeight + 'px'; // the page stays as long as it was, so nothing jumps to another place
  view.classList.remove('enter'); view.classList.add('arranging'); part.classList.add('lifted'); document.documentElement.classList.add('grabbing');
  const room = innerHeight - bar - tabs - 2 * GAP, high = Math.max(CARD[0], Math.min(CARD[1], room / parts.length - GAP));
  const css = getComputedStyle(view), x0 = parseFloat(css.paddingLeft), wide = view.clientWidth - x0 - parseFloat(css.paddingRight);
  const top2 = all[0], y0 = top2.offsetTop + top2.offsetHeight + 2 * GAP;
  const slots = (seq) => {
    const out = {}; let row = 0;
    groups(seq, (k) => two && isList(byKind[k])).forEach((g) => {
      const w = g.length > 1 ? (wide - SIDE) / 2 : wide;
      g.forEach((k, i) => { out[k] = { x: x0 + i * (w + SIDE) - PAD, y: y0 + row * (high + GAP), w: w + 2 * PAD }; });
      row++;
    });
    return { at: out, rows: row };
  };
  let seq = was, now = slots(seq), px = 0, py = 0, done = false;
  const put = () => parts.forEach((p) => { const s = now.at[kindOf(p)]; p.style.cssText = `left:${s.x}px;top:${s.y}px;width:${s.w}px;height:${high}px`; });
  put();
  const g = grip.getBoundingClientRect(), r = part.getBoundingClientRect(), right = r.right - (g.left + g.width / 2), down = g.top + g.height / 2 - r.top; // the grip stays under the pointer
  scrollTo({ top: view.getBoundingClientRect().top + scrollY + y0 - bar - GAP, behavior: 'instant' });
  glide(all.filter((el) => el !== part), from);
  const options = was.map((_, i) => { const o = was.filter((k) => k !== kind); o.splice(i, 0, kind); return { seq: o, ...slots(o) }; });
  const follow = () => {
    const v = view.getBoundingClientRect(), s = now.at[kind];
    part.style.transform = `translate(${px - v.left - (s.x + s.w - right)}px,${py - v.top - (s.y + down)}px)`;
  };
  /** The place whose grip is nearest: first the row, then left or right. A little further than halfway, so it never flickers between two. */
  const choose = () => {
    const v = view.getBoundingClientRect(), far = (o) => { const s = o.at[kind]; return [Math.abs(py - v.top - s.y - down), Math.abs(px - v.left - (s.x + s.w - right))]; };
    const here = far(now);
    let best = null, bd = null;
    for (const o of options) {
      const d = far(o);
      if (!best || d[0] < bd[0] - 1 || (Math.abs(d[0] - bd[0]) <= 1 && (d[1] < bd[1] - 1 || (Math.abs(d[1] - bd[1]) <= 1 && o.rows < best.rows)))) { best = o; bd = d; }
    }
    if (best.seq.join() === seq.join() || !(bd[0] < here[0] - 10 || (Math.abs(bd[0] - here[0]) <= 1 && bd[1] < here[1] - 20))) return;
    const others = parts.filter((p) => p !== part), old = rects(others);
    seq = best.seq; now = best; put(); glide(others, old, 260);
  };
  const ctl = new AbortController(), on = (type, fn) => addEventListener(type, fn, { signal: ctl.signal, capture: true, passive: false });
  const end = (cancel) => {
    if (done) return;
    done = true; ctl.abort();
    const old = rects(all), rest = now.at[kind].y + view.getBoundingClientRect().top;
    document.documentElement.classList.remove('grabbing'); view.classList.remove('arranging'); view.style.minHeight = '';
    parts.forEach((p) => { p.style.cssText = ''; });
    if (!view.contains(part)) return; // another page came in meanwhile
    const changed = !cancel && seq.join() !== was.join();
    if (changed) arrange(view, seq);
    scrollTo({ top: cancel ? home : scrollY + part.getBoundingClientRect().top - Math.max(rest, bar + GAP), behavior: 'instant' });
    glide([part], old, 340);
    if (!reduced()) all.filter((el) => el !== part).forEach((el) => el.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 300, delay: 60, easing: 'ease-out', fill: 'backwards', id: 'glide' })); // the rest fades in where it belongs: gliding too, the texts would cross each other
    const land = part.getAnimations().find((a) => a.id === 'glide');
    const settle = () => part.classList.remove('lifted');
    if (land) land.finished.then(settle, settle); else settle();
    if (changed) keep(view, seq, was);
  };
  const eat = (e) => { e.stopImmediatePropagation(); e.preventDefault(); };
  on('pointermove', (e) => { if (e.pointerId !== id) return; if (!view.contains(part)) return end(true); px = e.clientX; py = e.clientY; choose(); follow(); });
  on('pointerup', (e) => { if (e.pointerId !== id) return; end(false); addEventListener('click', eat, true); setTimeout(() => removeEventListener('click', eat, true)); }); // letting go is no click on what is under it
  on('pointercancel', (e) => { if (e.pointerId === id) end(true); });
  on('keydown', (e) => { if (e.key === 'Escape') { eat(e); end(true); } });
  on('blur', (e) => { if (e.target === window) end(true); });
  return (x, y) => { px = x; py = y; follow(); };
}

export function bindMoves(view) {
  view.querySelectorAll('.grip').forEach((grip) => {
    const part = grip.closest('.hpart');
    let down = false;
    grip.addEventListener('pointerdown', (e) => {
      if (e.button || down) return;
      down = true; view.setPointerCapture(e.pointerId); // the page holds the pointer: the part itself moves in the document
      const ctl = new AbortController(), on = (type, fn) => view.addEventListener(type, (ev) => { if (ev.pointerId === e.pointerId) fn(ev); }, { signal: ctl.signal });
      const stop = () => { down = false; ctl.abort(); };
      on('pointermove', (ev) => { if (Math.hypot(ev.clientX - e.clientX, ev.clientY - e.clientY) < 4) return; stop(); lift(view, part, grip, e.pointerId)(ev.clientX, ev.clientY); });
      on('pointerup', () => { stop(); toast(tr('Drag to move, or use the arrow keys')); });
      on('pointercancel', stop);
    });
    grip.addEventListener('keydown', (e) => {
      const by = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }[e.key];
      if (!by) return;
      e.preventDefault();
      const all = partsOf(view), was = all.map(kindOf), i = was.indexOf(kindOf(part)), to = i + by;
      if (to < 0 || to >= was.length) return;
      const seq = [...was]; seq.splice(i, 1); seq.splice(to, 0, was[i]);
      const old = rects(all), top = part.getBoundingClientRect().top;
      arrange(view, seq); scrollBy({ top: part.getBoundingClientRect().top - top, behavior: 'instant' });
      glide(all, old); grip.focus({ preventScroll: true });
      keep(view, seq, was);
      toast(tr('{name}: {n} of {total}', { name: partName(kindOf(part)), n: to + 1, total: was.length }));
    });
  });
}
