// Playtrail Rewind before 2026 (as in v0.4.5): the share picture (1080×1920, story size), drawn in the current theme colours.
// Layout: big artist picture on a glow of its own colours, top 5 artists and tracks, minutes, listening age and type, logo at the bottom.
import { fmtNum } from './lib.js';
import { tr } from './i18n.js';

const W = 1080, H = 1920, PAD = 81, COL2 = 565;
const load = (src) => new Promise((ok) => { if (!src) return ok(null); const im = new Image(); im.onload = () => ok(im); im.onerror = () => ok(null); im.src = src; });
function fit(x, s, max) { // cut text with … so it stays inside max px
  if (x.measureText(s).width <= max) return s;
  while (s.length > 1 && x.measureText(s + '…').width > max) s = s.slice(0, -1);
  return s + '…';
}

async function draw(d, w, who) {
  const css = getComputedStyle(document.documentElement), tok = (k) => css.getPropertyValue(k).trim();
  const [bg, text, text2, accent] = [tok('--bg'), tok('--text'), tok('--text-2'), tok('--accent-text') || tok('--accent')];
  const dark = document.documentElement.dataset.theme === 'dark';
  const face = getComputedStyle(document.documentElement).getPropertyValue('--story-font').trim(); // the font chosen in Settings
  await Promise.all([`750 80px ${face}`, `650 40px ${face}`, `500 34px ${face}`].map((f) => document.fonts.load(f).catch(() => {})));
  const ar = d.artists[0];
  const [pic, mark] = await Promise.all([load(ar?.image ? `/img/${encodeURIComponent(ar.image)}/600` : ''), load('/icons/icon-192.png')]);
  const c = Object.assign(document.createElement('canvas'), { width: W, height: H }), x = c.getContext('2d');
  const F = (wt, px) => `${wt} ${px}px ${face}, system-ui, sans-serif`;
  const label = (s, cx, y) => { x.fillStyle = text2; x.font = F(500, 34); x.fillText(s, cx, y); };
  x.fillStyle = bg; x.fillRect(0, 0, W, H);
  const S = 760, sx = (W - S) / 2, sy = 120;
  if (pic) {
    x.save(); x.filter = `blur(80px) saturate(${dark ? 1.8 : 1.4})`; x.globalAlpha = dark ? 0.85 : 0.55; x.drawImage(pic, -300, -260, W + 600, W + 300); x.restore();
    const g = x.createLinearGradient(0, 640, 0, 1010); g.addColorStop(0, 'transparent'); g.addColorStop(1, bg);
    x.fillStyle = g; x.fillRect(0, 0, W, 1400); // solid below 1010 and past the blur's reach, so its edge never shows
    x.save(); x.shadowColor = 'rgba(0,0,0,.35)'; x.shadowBlur = 70; x.shadowOffsetY = 24;
    x.beginPath(); x.roundRect(sx, sy, S, S, 18); x.fillStyle = bg; x.fill(); x.restore();
    x.save(); x.beginPath(); x.roundRect(sx, sy, S, S, 18); x.clip(); x.drawImage(pic, sx, sy, S, S); x.restore();
  } else { // no picture: the year, big
    x.fillStyle = accent; x.font = F(750, 300); x.textAlign = 'center'; x.fillText(String(d.year), W / 2, 620); x.textAlign = 'left';
  }
  const age = w.listenAge, L = age ? 1040 : 1060, step = age ? 66 : 74, fs = age ? 42 : 46; // with an age the lists close up for a second stats row
  const col = (title, items, cx) => {
    label(title, cx, L);
    items.slice(0, 5).forEach((it, i) => {
      const y = L + 80 + i * step;
      x.fillStyle = accent; x.font = F(700, fs); x.fillText(String(i + 1), cx, y);
      x.fillStyle = text; x.font = F(650, fs); x.fillText(fit(x, it.title, 430 - 50), cx + 50, y);
    });
  };
  col(tr('Top artists'), d.artists, PAD); col(tr('Top tracks'), d.tracks, COL2);
  const big = (s, cx, y, px, max) => { x.fillStyle = accent; let p = px; x.font = F(750, p); while (x.measureText(s).width > max && p > px * 0.4) { p -= 4; x.font = F(750, p); } x.fillText(fit(x, s, max), cx, y); }; // shrinks step by step, so a long word fits whole
  if (age) {
    label(tr('Minutes listened'), PAD, 1470); label(tr('Listening age'), COL2, 1470);
    big(fmtNum(Math.round(d.seconds / 60)), PAD, 1565, 90, COL2 - PAD - 30); big(String(age), COL2, 1565, 90, W - COL2 - PAD);
    label(tr('Type'), PAD, 1640); big(who, PAD, 1712, 66, W - 2 * PAD);
  } else {
    label(tr('Minutes listened'), PAD, 1560); label(tr('Type'), COL2, 1560);
    big(fmtNum(Math.round(d.seconds / 60)), PAD, 1665, 96, COL2 - PAD - 30); big(who, COL2, 1665, 96, W - COL2 - PAD);
  }
  const fy = age ? 1774 : 1752; // footer: logo and name
  if (mark) { x.save(); x.beginPath(); x.roundRect(PAD, fy, 96, 96, 24); x.clip(); x.drawImage(mark, PAD, fy, 96, 96); x.strokeStyle = 'rgba(255,255,255,.28)'; x.lineWidth = 2; x.beginPath(); x.roundRect(PAD, fy, 96, 96, 24); x.stroke(); x.restore(); }
  x.fillStyle = accent; x.font = F(700, 42); x.textAlign = 'right'; x.fillText(`PLAYTRAIL ${d.year}`, W - PAD, fy + 63);
  return new Promise((ok, bad) => c.toBlob((b) => (b ? ok(b) : bad(new Error('no picture'))), 'image/png'));
}

/** Draws the picture right away, so it can be shown and shared straight from a tap (iOS needs that). */
export function shareCard(d, w, who) {
  return draw(d, w, who).then((blob) => ({
    url: URL.createObjectURL(blob), // freed when the story closes
    async share() {
      const file = new File([blob], `playtrail-${d.year}.png`, { type: 'image/png' });
      if (navigator.canShare?.({ files: [file] })) {
        try { await navigator.share({ files: [file], title: tr('My {y} in music', { y: d.year }) }); return tr('Shared'); } catch (e) { if (e.name === 'AbortError') return tr('Sharing cancelled'); }
      }
      Object.assign(document.createElement('a'), { href: this.url, download: file.name }).click();
      return tr('Picture saved');
    },
  }));
}
