// Ambient background in the colour of the theme: soft blobs, one aurora band and record grooves in the top right.
// It follows the scroll a little late, so it eases into place. Classic in Settings, or with reduced transparency: the glow of 0.4.5
// (data-ambient="off"), and then no layer, listener or frame loop at all.
import { tr } from './i18n.js';
const root = document.documentElement, KEY = 'playtrail-ambient', LAG = 0.85;
const ls = { get: (k) => { try { return localStorage.getItem(k); } catch { return null; } }, set: (k, v) => { try { v == null ? localStorage.removeItem(k) : localStorage.setItem(k, v); } catch { /* private mode */ } } };
export const AMBIENTS = [['on', tr('New')], ['off', tr('Classic')]];
export const ambient = () => (ls.get(KEY) === 'off' ? 'off' : 'on');
const plain = () => ambient() === 'off' || matchMedia('(prefers-reduced-transparency:reduce)').matches;
const mark = () => { if (plain()) root.dataset.ambient = 'off'; else delete root.dataset.ambient; };
mark();
['playtrail-tune', 'playtrail-tune-values', 'playtrail-seen'].forEach((k) => ls.set(k, null)); // left behind by earlier betas

export function setAmbientPref(v) {
  ls.set(KEY, v === 'off' ? 'off' : null);
  mark();
  setAmbient();
}

let layer, move;

// The blur of the shapes, worked out once as gradients: a real filter:blur(200px) on sixteen of them made phones hold still for a moment.
const BLUR = 200, EDGE = 520, STOPS = 20; // EDGE: --edge in ambient.css
const cdf = (x) => 1 / (1 + Math.exp(-1.5976 * x - 0.07056 * x ** 3)); // the bell curve, summed up to x
const between = (a, b) => cdf(b / BLUR) - cdf(a / BLUR);
const mix = (n) => Array.from({ length: STOPS + 1 }, (_, i) => n(i / STOPS) + ' ' + (i / STOPS * 100).toFixed(1) + '%').join(',');
const pc = (x) => (x * 100).toFixed(2) + '%';
function soften() {
  const discs = new Map(); // size -> gradient: the twelve later blobs share one
  move.querySelectorAll('.b1,.b2,.b3,.bd').forEach((el) => {
    const size = el.offsetWidth, R = size / 2 - EDGE;
    if (!discs.has(size)) discs.set(size, `radial-gradient(closest-side,${mix((t) => {
      let a = 0; // how much of a disc with radius R ends up at this distance from its middle
      for (let k = 0; k < 40; k++) { const y = R * (k + 0.5) / 20 - R, half = Math.sqrt(R * R - y * y), d = t * size / 2; a += between(y - R / 40, y + R / 40) * between(-half - d, half - d); }
      return t === 1 ? 'transparent' : `color-mix(in srgb,var(--c) ${pc(a)},transparent)`;
    })})`);
    el.style.background = discs.get(size);
  });
  // the aurora: from nothing to the accent (30%), its deep tone (60%) and back to nothing
  const au = move.querySelector('.au'), w = au.offsetWidth, h = au.offsetHeight, W = w - 2 * EDGE, H = h - 2 * EDGE;
  au.style.background = `linear-gradient(90deg,${mix((t) => {
    let a = 0, b = 0;
    for (let k = 0; k < 60; k++) { const x = (k + 0.5) / 60, d = t * w - EDGE, n = between(x * W - W / 120 - d, x * W + W / 120 - d); a += n * (x < 0.3 ? x / 0.3 : x < 0.6 ? (0.6 - x) / 0.3 : 0); b += n * (x < 0.3 ? 0 : x < 0.6 ? (x - 0.3) / 0.3 : (1 - x) / 0.4); }
    return a + b < 0.0005 ? 'transparent' : `color-mix(in srgb,var(--mist-a) ${pc(a)},var(--mist-deep) ${pc(b)})`; // together less than 100%: the rest is see-through
  })})`;
  au.style.maskImage = au.style.webkitMaskImage = `linear-gradient(${mix((t) => `rgb(0 0 0/${pc(between(EDGE - t * h, EDGE + H - t * h))})`)})`;
}

// the layer follows the page late: s eases towards scrollY, frame-rate independent
let s = scrollY, last = 0, raf = 0, rt = 0;
const calm = matchMedia('(prefers-reduced-motion:reduce)');
function step(t) {
  const dt = last ? Math.min(64, t - last) : 16.7; last = t;
  const goal = scrollY;
  s = calm.matches ? goal : goal + (s - goal) * Math.pow(LAG, dt / 16.7);
  if (Math.abs(goal - s) < 0.3) s = goal;
  move.style.transform = `translate3d(0,${(-s).toFixed(1)}px,0)`;
  raf = s === goal ? 0 : requestAnimationFrame(step);
  if (!raf) last = 0;
}
const kick = () => { if (!raf && root.dataset.style !== 'shelf') raf = requestAnimationFrame(step); }; // the Record shelf style hides the layer
const resize = () => { clearTimeout(rt); rt = setTimeout(soften, 200); };

document.addEventListener('playtrail:style', () => { if (layer && move.offsetWidth) { soften(); kick(); } }); // hidden in the Record shelf style, so nothing could be measured there

/** Makes the layer once (the background is the same on every page), or takes it away when it is off. */
export function setAmbient() {
  if (plain()) {
    if (!layer) return;
    removeEventListener('scroll', kick); removeEventListener('resize', resize);
    cancelAnimationFrame(raf); raf = 0; last = 0; clearTimeout(rt);
    layer.remove(); layer = null;
    return;
  }
  if (layer) return kick();
  layer = document.getElementById('mist'); // boot.js kept it over a change of language
  const kept = Boolean(layer);
  if (!kept) {
    layer = document.createElement('div');
    layer.id = 'mist'; // not 'ambient': that is the switch in Settings
    layer.setAttribute('aria-hidden', 'true');
    layer.innerHTML = '<div class="mv"><i class="b1"></i><i class="b2"></i><i class="b3"></i><i class="au"></i><i class="gv"></i></div>';
    document.body.prepend(layer);
  }
  move = layer.firstChild;
  // further down a long page: about every screen and a half a soft blob somewhere across the width, so a long list is not only black
  for (let k = 1; k <= 12 && !kept; k++) {
    const b = document.createElement('i'); b.className = 'bd';
    b.style.top = (k * 150 + (Math.random() - 0.5) * 60) + 'vh'; b.style.left = Math.round(Math.random() * 100) + '%';
    if (k % 3 === 2) b.style.setProperty('--c', 'var(--mist-deep)');
    move.append(b);
  }
  soften(); s = scrollY; step(0);
  addEventListener('scroll', kick, { passive: true });
  addEventListener('resize', resize);
}
