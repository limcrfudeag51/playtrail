// Ambient background in the Playtrail colour: soft blobs, one aurora band and record grooves in the top right, with grain.
// It follows the scroll a little late, so it eases into place. Off in Settings, or with reduced transparency: the glow of 0.4.5
// (data-ambient="off"), and then no layer, listener or frame loop at all.
const root = document.documentElement, KEY = 'playtrail-ambient', LAG = 0.85;
const ls = { get: (k) => { try { return localStorage.getItem(k); } catch { return null; } }, set: (k, v) => { try { v == null ? localStorage.removeItem(k) : localStorage.setItem(k, v); } catch { /* private mode */ } } };
export const ambient = () => (ls.get(KEY) === 'off' ? 'off' : 'on');
const plain = () => ambient() === 'off' || matchMedia('(prefers-reduced-transparency:reduce)').matches;
const mark = () => { if (plain()) root.dataset.ambient = 'off'; else delete root.dataset.ambient; };
mark();
['playtrail-tune', 'playtrail-tune-values'].forEach((k) => ls.set(k, null)); // left behind by the tuning panel of the first betas

export function setAmbientPref(v) {
  ls.set(KEY, v === 'off' ? 'off' : null);
  mark();
  setAmbient();
}

let layer, move, grain;
// grain on a canvas (the CSP blocks data: and blob: images): one 256px tile of noise, repeated, one dot per screen pixel
let tile;
function paintGrain() {
  if (!tile) {
    tile = document.createElement('canvas'); tile.width = tile.height = 256;
    const x = tile.getContext('2d'), im = x.createImageData(256, 256);
    for (let i = 0; i < im.data.length; i += 4) { const v = Math.random() * 255; im.data[i] = im.data[i + 1] = im.data[i + 2] = v; im.data[i + 3] = 255; }
    x.putImageData(im, 0, 0);
  }
  const d = Math.min(2, devicePixelRatio || 1);
  grain.width = Math.ceil(innerWidth * d); grain.height = Math.ceil(innerHeight * d);
  const x = grain.getContext('2d');
  x.fillStyle = x.createPattern(tile, 'repeat'); x.fillRect(0, 0, grain.width, grain.height);
}

// the layer follows the page late: s eases towards scrollY, frame-rate independent
let s = scrollY, last = 0, raf = 0, rt = 0;
const still = () => matchMedia('(prefers-reduced-motion:reduce)').matches;
function step(t) {
  const dt = last ? Math.min(64, t - last) : 16.7; last = t;
  const goal = scrollY;
  s = still() ? goal : goal + (s - goal) * Math.pow(LAG, dt / 16.7);
  if (Math.abs(goal - s) < 0.3) s = goal;
  move.style.transform = `translate3d(0,${(-s).toFixed(1)}px,0)`;
  raf = s === goal ? 0 : requestAnimationFrame(step);
  if (!raf) last = 0;
}
const kick = () => { if (!raf) raf = requestAnimationFrame(step); };
const resize = () => { clearTimeout(rt); rt = setTimeout(paintGrain, 200); };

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
  layer = document.createElement('div');
  layer.id = 'mist'; // not 'ambient': that is the switch in Settings
  layer.setAttribute('aria-hidden', 'true');
  layer.innerHTML = '<div class="mv"><i class="b1"></i><i class="b2"></i><i class="b3"></i><i class="au"></i><i class="gv"></i></div><canvas class="gn"></canvas>';
  document.body.prepend(layer);
  move = layer.firstChild; grain = layer.lastChild;
  // further down a long page: about every screen and a half a soft blob somewhere across the width, so a long list is not only black
  for (let k = 1; k <= 12; k++) {
    const b = document.createElement('i'); b.className = 'bd';
    b.style.top = (k * 150 + (Math.random() - 0.5) * 60) + 'vh'; b.style.left = Math.round(Math.random() * 100) + '%';
    if (k % 3 === 2) b.style.background = 'var(--mist-deep)';
    move.append(b);
  }
  paintGrain(); s = scrollY; step(0);
  addEventListener('scroll', kick, { passive: true });
  addEventListener('resize', resize);
}
