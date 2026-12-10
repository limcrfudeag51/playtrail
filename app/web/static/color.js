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
          const d = x.getImageData(0, 0, 24, 24).data;
          let r = 0, g = 0, b = 0, w = 0;
          for (let i = 0; i < d.length; i += 4) {
            const mx = Math.max(d[i], d[i + 1], d[i + 2]), mn = Math.min(d[i], d[i + 1], d[i + 2]);
            const wt = 0.05 + (mx - mn) / 255 * (1 - Math.abs(mx + mn - 255) / 255); // lively, not too dark or light
            r += d[i] * wt; g += d[i + 1] * wt; b += d[i + 2] * wt; w += wt;
          }
          const [h, sat, l] = hsl(r / w, g / w, b / w);
          if (sat < 0.14) { resolve(null); return; } // black-and-white or grey: no real colour, so the app colour, not a random hue
          resolve(`hsl(${Math.round(h)} ${Math.round(Math.min(1, sat * 1.5 + 0.08) * 100)}% ${Math.round(Math.min(0.58, Math.max(0.42, l)) * 100)}%)`);
        } catch { resolve(null); }
      };
      img.onerror = () => resolve(null);
      img.src = `/img/${encodeURIComponent(image)}/64`;
    }));
  }
  return cache.get(image);
}
