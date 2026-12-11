// Dominant colour of a cover, taken from the small thumbnail in the browser (nothing is stored).
const cache = new Map();
function hsl(r, g, b) {
  r /= 255; g /= 255; b /= 255;
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2, d = mx - mn;
  if (!d) return [0, 0, l];
  const s = d / (1 - Math.abs(2 * l - 1));
  const h = mx === r ? ((g - b) / d + 6) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h * 60, s, l];
}

/**
 * The colour a cover is about. Pixels are grouped by hue and the biggest lively group wins, so a small
 * red logo on a white sleeve still gives red. With no colour at all (black, white, grey) it gives a grey
 * that follows the cover's brightness and is flipped per theme by light-dark(), so the bars stay visible.
 */
export function pick(d) {
  const bins = Array.from({ length: 12 }, () => ({ r: 0, g: 0, b: 0, w: 0 }));
  let lum = 0, n = 0;
  for (let i = 0; i < d.length; i += 4) {
    if (d[i + 3] < 128) continue; // transparent edges say nothing
    const [h, s, l] = hsl(d[i], d[i + 1], d[i + 2]);
    lum += l; n++;
    if (s < 0.2 || l < 0.1 || l > 0.92) continue; // grey, near black or near white
    const px = (i / 4) % 24 - 11.5, py = Math.floor(i / 96) - 11.5; // the middle of a cover is usually what it is about
    const w = s * (1 - Math.abs(2 * l - 1) * 0.5) * (1.6 - Math.hypot(px, py) / 16), bin = bins[Math.floor(h / 30) % 12];
    bin.r += d[i] * w; bin.g += d[i + 1] * w; bin.b += d[i + 2] * w; bin.w += w;
  }
  if (!n) return null;
  // a hue on the edge of two bins must not lose to a smaller one, so each bin counts half of its neighbours
  const around = (k) => [bins[(k + 11) % 12], bins[k], bins[(k + 1) % 12]];
  const score = (k) => around(k).reduce((a, c, j) => a + c.w * (j === 1 ? 1 : 0.5), 0);
  const k = bins.reduce((m, _, j) => (score(j) > score(m) ? j : m), 0);
  const best = around(k).reduce((a, c) => ({ r: a.r + c.r, g: a.g + c.g, b: a.b + c.b, w: a.w + c.w }), { r: 0, g: 0, b: 0, w: 0 });
  if (best.w < n * 0.008) { // hardly any lively pixels: a black-and-white cover
    const l = lum / n;
    return `light-dark(hsl(0 0% ${Math.round(18 + l * 30)}%), hsl(0 0% ${Math.round(58 + l * 30)}%))`;
  }
  const [h, sat, l] = hsl(best.r / best.w, best.g / best.w, best.b / best.w);
  return `hsl(${Math.round(h)} ${Math.round(Math.min(1, sat * 1.2 + 0.1) * 100)}% ${Math.round(Math.min(0.58, Math.max(0.42, l)) * 100)}%)`;
}

export function tintOf(image) {
  if (!image) return Promise.resolve(null);
  if (!cache.has(image)) {
    cache.set(image, new Promise((resolve) => {
      const img = new Image();
      img.onload = () => {
        try {
          const c = document.createElement('canvas'); c.width = c.height = 24;
          const x = c.getContext('2d', { willReadFrequently: true });
          x.drawImage(img, 0, 0, 24, 24);
          resolve(pick(x.getImageData(0, 0, 24, 24).data));
        } catch { resolve(null); }
      };
      img.onerror = () => resolve(null);
      img.crossOrigin = 'anonymous'; // the demo's covers come from a CDN; without this the canvas cannot be read
      img.src = /^https:\/\//.test(image) ? image : `/img/${encodeURIComponent(image)}/64`;
    }));
  }
  return cache.get(image);
}
