// The album row in the Platenkast style (shelf.css): a crate you flip through. One spring holds the place of your hand among the sleeves,
// and every sleeve turns, moves aside and darkens by how far it is from there. The idea of one value for all of them comes from Cover Flow
// (github.com/ashishgogula/coverflow, MIT). Only variables are set here, so the other styles never notice.
import { spring, still } from './spring.js';

const wide = matchMedia('(min-width:861px) and (hover:hover)');
const TURN = 46, ASIDE = 0.13, BACK = 110, EDGE = 0.325; // degrees, part of a sleeve, px: how far the sleeves next to the open one give way; EDGE: the empty space left of a turned one, part of a sleeve
const SHUT = -1;
const clamp = (x, a, b) => Math.max(a, Math.min(b, x));

/** sc: the scrolling row, inner: the layer with the tiles, back: the sleeve that faced you when you left. Without a hand in it the crate is shut: every sleeve is turned the same way (open -1). */
export function crate(sc, inner, back, signal) {
  const tiles = [...inner.querySelectorAll('.tile')], n = tiles.length;
  let w = 0, step = 0, at = 0, ctl = null, open = SHUT; // at: hundredths of a sleeve, spring.js stops within 0.05
  if (!n) return;
  const on = () => document.documentElement.dataset.style === 'shelf' && wide.matches;
  const paint = (v) => {
    at = v;
    const flush = clamp(-v / 100, 0, 1) * EDGE * w; // shut: the first sleeve starts where the title starts, the last one stays
    tiles.forEach((t, i) => {
      const d = i - v / 100, near = clamp(d, -1, 1), far = Math.abs(near), s = t.style;
      s.setProperty('--x', `${(i * step + near * ASIDE * w - flush * (n > 1 ? 1 - i / (n - 1) : 1)).toFixed(2)}px`); s.setProperty('--z', `${(-far * BACK).toFixed(2)}px`); s.setProperty('--r', `${(-near * TURN).toFixed(2)}deg`);
      s.setProperty('--dim', (far * 0.2).toFixed(3)); s.setProperty('--name', clamp(1 - Math.abs(d) * 2.4, 0, 1).toFixed(3)); s.setProperty('--on', String(1000 - Math.round(Math.abs(d) * 10)));
    });
  };
  const go = (i) => {
    if (i === open) return;
    open = i; sc.dataset.open = i;
    if (ctl?.live && !still()) ctl.retarget(i * 100); else ctl = spring({ from: at, to: i * 100, response: 0.44, damping: 0.8, onUpdate: paint });
  };
  const measure = () => {
    if (!on()) return;
    const room = sc.clientWidth - 64; // the padding of the row in shelf.css
    if (room <= 0) return;
    w = clamp(room / (1 + 0.58 * (n - 1)), 170, 250); step = n > 1 ? clamp((room - w) / (n - 1), w * 0.42, w * 0.7) : 0;
    inner.style.setProperty('--w', `${w.toFixed(2)}px`); inner.style.setProperty('--long', `${(w + step * (n - 1)).toFixed(2)}px`);
    if (!ctl?.live) paint(open * 100);
  };
  open = Number.isInteger(back) ? clamp(back, SHUT, n - 1) : SHUT; sc.dataset.open = open;
  measure(); addEventListener('resize', measure, { signal });
  // From the place of the hand, not from the sleeve under it: those move, and would then open and close each other.
  sc.addEventListener('pointermove', (e) => {
    if (e.pointerType === 'touch' || sc.classList.contains('drag') || !step || !on()) return;
    go(clamp(Math.round((e.clientX - sc.getBoundingClientRect().left - 32 + sc.scrollLeft - w / 2) / step), 0, n - 1));
  });
  const busy = () => sc.matches(':hover') || inner.contains(document.activeElement?.closest(':focus-visible'));
  const shut = () => { if (on() && !busy()) go(SHUT); };
  sc.addEventListener('pointerleave', shut); inner.addEventListener('focusout', () => setTimeout(shut));
  if (open !== SHUT) { const t = setTimeout(shut, 700); signal.addEventListener('abort', () => clearTimeout(t)); } // back from an album: its cover lands on the open sleeve first
  inner.addEventListener('focusin', (e) => { const t = e.target.closest('.tile'); if (t && on() && e.target.matches(':focus-visible')) go(tiles.indexOf(t)); });
}
