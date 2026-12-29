// The order of Home: Settings → Home page → Order opens /order, where every part of Home is a card you drag to its place.
// The cards are small from the start, so all of them fit on the screen and nothing jumps when you pick one up or let it go.
import { html, toast, AuthError } from './lib.js';
import { tr } from './i18n.js';
import { state, ic, reduced, addViewObs } from './ui.js';
import { partName, saveRows } from './homegrids.js';
import { rowsOf, toSaved, reshape, placeOf, dropAt, tidy, stepTo, withHidden } from './homerows.js';

const GAP = 12, CARD = [64, 150]; // px, between the cards and how high they are
const EASE = 'cubic-bezier(.2,.8,.2,1)';
const kindOf = (card) => card.dataset.part, same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

/** The page: what Home shows, small and not clickable, each with a handle. */
export function orderBody(lists, blocks) {
  const card = (k) => html`<section class="mvcard" data-part="${k}"><div class="peek" inert>${lists[k] || blocks[k]}</div>
    <button type="button" class="ibtn grip" aria-label="${tr('Move {name}', { name: partName(k) })}">${ic('grip')}</button></section>`;
  return html`<div class="mvhead"><div><h1 class="ttl">${tr('Order of Home')}</h1><p class="muted">${tr('Drag the parts to where you want them.')} <span class="mvwide">${tr('Drop one on the left or right of another to put them next to each other.')}</span></p></div><a class="btn pri" href="/" id="mvdone">${tr('Done')}</a></div>
    <div class="mvbox">${state.me.grids.order.filter((k) => lists[k] || blocks[k]).map(card)}</div>`;
}

export function bindOrder(view, done) {
  const box = view.querySelector('.mvbox'), cards = [...box.children], by = Object.fromEntries(cards.map((c) => [kindOf(c), c]));
  const spot = document.createElement('div'); spot.className = 'mvspot'; spot.hidden = true; box.prepend(spot); // where the card you hold will land
  const visible = () => tidy(rowsOf(state.me.grids).map((r) => r.filter((k) => by[k])));
  let rows = visible(), high, wide, one, drop = null; // one: a phone, where everything stands below each other
  const slots = (now) => {
    const at = {};
    (one ? now.flat().map((k) => [k]) : now).forEach((r, y) => r.forEach((k, i) => { const w = (wide - (r.length - 1) * GAP) / r.length; at[k] = { x: i * (w + GAP), y: y * (high + GAP), w }; }));
    return at;
  };
  const set = (el, s) => { el.style.left = s.x + 'px'; el.style.top = s.y + 'px'; el.style.width = s.w + 'px'; el.style.height = high + 'px'; };
  const seen = (els) => { const at = new Map(els.map((el) => [el, el.getBoundingClientRect()])); els.forEach((el) => el.getAnimations().filter((a) => a.id === 'glide').forEach((a) => a.cancel())); return at; };
  /** The cards go from where they are on the screen, also halfway another glide, to their place in this order. */
  const put = (next, held, ms = 280) => {
    const now = slots(next), els = cards.filter((c) => c !== held), from = seen(els);
    els.forEach((c) => {
      const s = now[kindOf(c)], a = from.get(c); set(c, s);
      if (reduced() || !ms) return;
      const b = c.getBoundingClientRect();
      if (Math.abs(a.left - b.left) < 1 && Math.abs(a.top - b.top) < 1 && Math.abs(a.width - b.width) < 1) return;
      c.animate([{ translate: `${a.left - b.left}px ${a.top - b.top}px`, width: a.width + 'px' }, { translate: '0 0', width: b.width + 'px' }], { duration: ms, easing: EASE, id: 'glide' });
    });
    return now;
  };
  const measure = () => {
    drop?.();
    const tabs = document.querySelector('#tabbar')?.offsetHeight || 0, room = innerHeight - (box.getBoundingClientRect().top + scrollY) - tabs - GAP;
    high = Math.max(CARD[0], Math.min(CARD[1], room / cards.length - GAP));
    wide = box.clientWidth; one = !matchMedia('(min-width:861px)').matches;
    const all = cards.length * (high + GAP);
    box.style.height = all + 'px'; // as many rows as there can be: the page keeps its length while you drag
    box.classList.toggle('fits', all <= room + GAP); // everything in view: a finger anywhere on a card drags it, otherwise only the handle, so the page can scroll
    put(rows, null, 0);
  };
  let saving = Promise.resolve(), last = 0;
  const inDom = () => rows.flat().forEach((k) => box.append(by[k])); // Tab follows what you see
  const keep = () => {
    const { order, side } = state.me.grids, next = withHidden(rows, rowsOf(state.me.grids)), mine = ++last;
    inDom(); Object.assign(state.me.grids, toSaved(next));
    saving = saving.then(() => saveRows(next)).then(() => { if (mine !== last) Object.assign(state.me.grids, toSaved(withHidden(rows, next))); }, (err) => {
      if (mine === last) { Object.assign(state.me.grids, { order, side }); if (box.isConnected) { drop?.(); rows = visible(); put(rows); inDom(); } }
      if (!(err instanceof AuthError)) toast(err.message || tr('Something went wrong'));
    });
  };

  const lift = (card, e) => {
    const kind = kindOf(card), was = rows, start = card.getBoundingClientRect(), ctl = new AbortController(), pitch = high + GAP;
    let now = was, at = slots(was)[kind], x = e.clientX, y = e.clientY;
    const x0 = x, y0 = y, home = scrollY, base = at, grab = [(x - start.left) / start.width, y - start.top];
    let [row, z] = one ? [was.flat().indexOf(kind), 1] : placeOf(was, kind);
    const rest = was.flat().filter((k) => k !== kind);
    view.classList.remove('enter'); seen([card]);
    card.classList.add('held'); document.documentElement.classList.add('grabbing');
    set(card, { x: 0, y: 0, w: start.width }); set(spot, at); spot.hidden = false;
    /** The middle of the card, as if you held it there: it does not matter where you grab it. The rows and halves lie still while you drag, so nothing flickers. */
    const choose = () => {
      const cy = base.y + y - y0 + scrollY - home, cx = (base.x + base.w / 2 + x - x0) / wide, slack = 20 / wide, max = one ? rest.length : cards.length - 1;
      if (Math.abs(cy - row * pitch) > pitch / 2 + 8) row = Math.max(0, Math.min(max, Math.round(cy / pitch)));
      if (!one) z = cx < .375 + (z === 0 ? slack : -slack) ? 0 : cx > .625 + (z === 2 ? -slack : slack) ? 2 : 1;
      if (one) { const flat = [...rest]; flat.splice(row, 0, kind); return reshape(was, flat); }
      return dropAt(was, kind, row, z);
    };
    const move = () => {
      const b = box.getBoundingClientRect(), next = choose();
      card.style.transform = `translate(${x - b.left}px,${y - b.top - grab[1]}px) translateX(${-100 * grab[0]}%)`; // as wide as the place it will get, and always under the pointer
      if (same(next, now)) return;
      now = next; at = slots(now)[kind]; put(now, card); set(spot, at); card.style.width = at.w + 'px';
    };
    move();
    const end = (cancel) => {
      ctl.abort(); drop = null;
      document.documentElement.classList.remove('grabbing');
      const a = card.getBoundingClientRect();
      card.classList.add('landing'); card.style.transform = ''; spot.hidden = true;
      rows = cancel ? was : tidy(now); put(rows, card); set(card, slots(rows)[kind]);
      const b = card.getBoundingClientRect(), settle = () => card.classList.remove('held', 'landing');
      if (!same(rows, was)) keep();
      if (reduced()) settle();
      else card.animate([{ translate: `${a.left - b.left}px ${a.top - b.top}px`, width: a.width + 'px' }, { translate: '0 0', width: b.width + 'px' }], { duration: 260, easing: EASE, id: 'glide' }).finished.then(settle, settle);
    };
    drop = () => end(true);
    const on = (type, fn) => addEventListener(type, fn, { signal: ctl.signal, capture: true });
    on('pointermove', (ev) => { if (ev.pointerId === e.pointerId) { x = ev.clientX; y = ev.clientY; move(); } });
    on('pointerup', (ev) => { if (ev.pointerId === e.pointerId) end(false); });
    on('pointercancel', (ev) => { if (ev.pointerId === e.pointerId) end(true); });
    on('scroll', move);
    on('keydown', (ev) => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopImmediatePropagation(); end(true); } });
    on('blur', (ev) => { if (ev.target === window) end(true); });
  };

  cards.forEach((card) => {
    const grip = card.querySelector('.grip');
    card.addEventListener('pointerdown', (e) => {
      if (e.button || drop || (e.pointerType === 'touch' && !box.classList.contains('fits') && !grip.contains(e.target))) return;
      if (!grip.contains(e.target)) e.preventDefault(); // no text selection
      lift(card, e);
    });
    grip.addEventListener('keydown', (e) => {
      if (!/^Arrow/.test(e.key) || drop) return;
      e.preventDefault();
      const kind = kindOf(card), flat = rows.flat(), i = flat.indexOf(kind), to = i + (/Up|Left/.test(e.key) ? -1 : 1);
      if (one) { if (to < 0 || to >= flat.length) return; flat.splice(i, 1); flat.splice(to, 0, kind); }
      const next = one ? reshape(rows, flat) : stepTo(rows, kind, e.key);
      if (!next || same(next, rows)) return;
      rows = next; put(rows); keep(); grip.focus({ preventScroll: true }); card.scrollIntoView({ block: 'nearest' });
      const [r, z] = placeOf(rows, kind), name = partName(kind);
      toast(one || z === 1 ? tr('{name}: {n} of {total}', { name, n: rows.flat().indexOf(kind) + 1, total: flat.length }) : tr('{name}: next to {other}', { name, other: partName(rows[r].find((k) => k !== kind)) }));
    });
  });
  view.querySelector('#mvdone').addEventListener('click', (e) => { if (e.metaKey || e.ctrlKey || e.shiftKey) return; e.preventDefault(); e.stopPropagation(); done(); });
  addEventListener('resize', measure);
  addViewObs({ disconnect() { removeEventListener('resize', measure); drop?.(); } });
  measure();
}
