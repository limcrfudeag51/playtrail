// The album row in the Platenkast style (shelf.css): a crate you flip through. One spring holds the place of your hand among the sleeves,
// another how far the crate is open,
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
  let w = 0, step = 0, open = SHUT;
  let at = 0, ctl = null, ajar = 0, fold = null; // at: the place of the hand, in hundredths of a sleeve. ajar: how far the crate is open, 0 to 100. spring.js stops within 0.05
  if (!n) return;
  const on = () => document.documentElement.dataset.style === 'shelf' && wide.matches;
  const paint = () => {
    const a = ajar / 100, seen = clamp(a, 0, 1);
    tiles.forEach((t, i) => {
      const d = i - at / 100, side = clamp(d, -1, 1), far = 1 - (1 - Math.abs(side)) * seen, s = t.style;
      const near = 1 + (side - 1) * a; // shut: all turned the same way
      const flush = (1 - a) * EDGE * w * (n > 1 ? 1 - i / (n - 1) : 1); // shut: the first sleeve starts where the title starts, the last one stays
      const swing = 4 * seen * (1 - seen) * clamp(-d, 0, 1) * 0.12 * w; // a sleeve left of the hand turns over and is widest halfway: it may not stick out of the row
      s.setProperty('--x', `${(i * step + near * ASIDE * w - flush + swing).toFixed(2)}px`); s.setProperty('--z', `${(-far * BACK).toFixed(2)}px`); s.setProperty('--r', `${(-near * TURN).toFixed(2)}deg`);
      s.setProperty('--dim', (far * 0.2).toFixed(3)); s.setProperty('--name', (clamp(1 - Math.abs(d) * 2.4, 0, 1) * seen).toFixed(3)); s.setProperty('--on', String(1000 - Math.round(Math.abs(d) * 10)));
    });
  };
  const move = (ctl, from, to, damping, set) => {
    if (ctl?.live && !still()) { ctl.retarget(to); return ctl; }
    return spring({ from, to, response: 0.44, damping, onUpdate: (v) => { set(v); paint(); } });
  };
  // The sleeve under the hand opens where it is and shuts where it is. Only a hand that moves through the open crate flips from one to the next.
  const go = (i) => {
    if (i === open) return;
    open = i; sc.dataset.open = i;
    if (i !== SHUT) { if (ajar < 2) { ctl?.stop(); ctl = null; at = i * 100; } else ctl = move(ctl, at, i * 100, 0.8, (v) => { at = v; }); }
    fold = move(fold, ajar, i === SHUT ? 0 : 100, 1, (v) => { ajar = v; });
  };
  const measure = () => {
    if (!on()) return;
    const room = sc.clientWidth - 64; // the padding of the row in shelf.css
    if (room <= 0) return;
    w = clamp(room / (1 + 0.58 * (n - 1)), 170, 250); step = n > 1 ? clamp((room - w) / (n - 1), w * 0.42, w * 0.7) : 0;
    inner.style.setProperty('--w', `${w.toFixed(2)}px`); inner.style.setProperty('--long', `${(w + step * (n - 1)).toFixed(2)}px`);
    paint();
  };
  open = Number.isInteger(back) ? clamp(back, SHUT, n - 1) : SHUT; sc.dataset.open = open;
  if (open !== SHUT) { at = open * 100; ajar = 100; }
  measure(); addEventListener('resize', measure, { signal });
  // From the place of the hand, not from the sleeve under it: those move, and would then open and close each other.
  // Beside the sleeves is not in the crate. Under them are the names: there the open one stays open, and nothing opens.
  const under = (e) => {
    const b = inner.getBoundingClientRect(), x = e.clientX - b.left, y = e.clientY - b.top;
    if (y > w) return open !== SHUT && x >= open * step && x <= open * step + w ? open : SHUT;
    return y < 0 || x < 0 || x > w + step * (n - 1) ? SHUT : step ? clamp(Math.round((x - w / 2) / step), 0, n - 1) : 0;
  };
  const focused = () => inner.contains(document.activeElement?.closest(':focus-visible'));
  sc.addEventListener('pointermove', (e) => {
    if (e.pointerType === 'touch' || sc.classList.contains('drag') || !w || !on()) return;
    const i = under(e);
    if (i !== SHUT || !focused()) go(i);
  });
  const busy = () => inner.matches(':hover') || focused();
  const shut = () => { if (on() && !busy()) go(SHUT); };
  sc.addEventListener('pointerleave', shut); inner.addEventListener('focusout', () => setTimeout(shut));
  if (open !== SHUT) { const t = setTimeout(shut, 700); signal.addEventListener('abort', () => clearTimeout(t)); } // back from an album: its cover lands on the open sleeve first
  inner.addEventListener('focusin', (e) => { const t = e.target.closest('.tile'); if (t && on() && e.target.matches(':focus-visible')) go(tiles.indexOf(t)); });
}
