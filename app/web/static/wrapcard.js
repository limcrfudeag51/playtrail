// Headliner uses the edition's poster palette in both app themes. Draw at 2× for sharing.
import { fmtNum } from './lib.js';
import { tr } from './i18n.js';

import { editionFor, palette } from './wrapedition.js';

// Snapshot all styling before loading images, including when a recap is reopened.
function poster(theme, colors) {
  const {bg: ink, ink: paper, ice: pink, coral: hot, ice: soft, violet: sheen, label, soft: badge} = colors;
  const layout = theme.poster;
  const rgb = (hex) => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));
  const display = (size, weight = 800) => `${weight} ${size}px ${colors.display}, system-ui, sans-serif`;
  const yearFont = `800 ${layout.yearSize}px ${colors.year}, ${colors.display}, system-ui, sans-serif`;
  const inter = (size, weight = 600) => `${weight} ${size}px ${colors.text}, system-ui, sans-serif`;

  function load(src) {
    if (!src) return Promise.resolve(null);
    return new Promise((resolve) => {
      const im = new Image();
      im.onload = () => resolve(im);
      im.onerror = () => resolve(null);
      im.src = src;
    });
  }

  // Keep words together where possible. Split unspaced titles only between graphemes.
  const segmenter = typeof Intl.Segmenter === 'function' ? new Intl.Segmenter(undefined, { granularity: 'grapheme' }) : null;
  const letters = (s) => segmenter ? Array.from(segmenter.segment(s), part => part.segment) : Array.from(s);
  function wrap(x, text, width, maxLines) {
    const lines = [];
    let line = '';
    const fits = s => x.measureText(s).width <= width;
    for (const word of text.trim().split(/\s+/)) {
      const next = line ? line + ' ' + word : word;
      if (fits(next)) {
        line = next;
        continue;
      }
      if (line) lines.push(line);
      if (lines.length >= maxLines) break;
      line = word;
      if (!fits(word)) {
        line = '';
        for (const ch of letters(word)) {
          if (!fits(line + ch)) {
            lines.push(line);
            if (lines.length >= maxLines) break;
            line = '';
          }
          line += ch;
        }
      }
      if (lines.length >= maxLines) break;
    }
    if (lines.length < maxLines) return [...lines, line];
    const last = letters(lines.pop());
    while (last.length && !fits(last.join('') + '…')) last.pop();
    return [...lines, last.join('') + '…'];
  }

  function text(x, value, font, color, left, baseline, width) {
    x.font = font;
    x.fillStyle = color;
    x.fillText(value, left, baseline, width);
  }

  // Keep the year clear, centre-crop wide photos and preserve detail in dark portraits.
  function portrait(x, pic, name) {
    if (!pic) {
      x.save();
      x.translate(270, 331);
      x.rotate(-0.15);
      x.strokeStyle = ink;
      for (let i = 0; i < 13; i++) {
        x.beginPath();
        x.ellipse(0, 0, 137 + 14 * i, 73 + 4 * i, i * 0.035, 0, 2 * Math.PI);
        x.stroke();
      }
      x.textAlign = 'center';
      const initials = name.trim().split(/\s+/).slice(0, 2).map(s => letters(s)[0]).join('').toUpperCase();
      text(x, initials, display(118), ink, 0, 39, 208);
      x.restore();
      return;
    }
    const layer = Object.assign(document.createElement('canvas'), { width: 1080, height: 660 });
    const ctx = layer.getContext('2d');
    const scale = Math.max(layer.width / pic.width, layer.height / pic.height);
    const w = pic.width * scale, h = pic.height * scale;
    ctx.drawImage(pic, (layer.width - w) / 2, (layer.height - h) * 0.23, w, h);
    const pixels = ctx.getImageData(0, 0, layer.width, layer.height);
    const p = pixels.data;
    const [r, g, b] = rgb(ink);
    for (let i = 0; i < p.length; i += 4) {
      const luma = (p[i] * 0.299 + p[i + 1] * 0.587 + p[i + 2] * 0.114) / 255;
      const tone = Math.pow(luma, 0.86);
      p[i] = r + (255 - r) * tone; // shadows take the edition's ink, so multiply tints the photo
      p[i + 1] = g + (255 - g) * tone;
      p[i + 2] = b + (255 - b) * tone;
    }
    ctx.putImageData(pixels, 0, 0);
    const fade = ctx.createLinearGradient(0, 0, 0, 180);
    fade.addColorStop(0, 'transparent');
    fade.addColorStop(1, 'black');
    ctx.globalCompositeOperation = 'destination-in';
    ctx.fillStyle = fade;
    ctx.fillRect(0, 0, layer.width, layer.height);
    x.save();
    x.globalCompositeOperation = 'multiply';
    x.drawImage(layer, 0, 187, 540, 330);
    x.restore();
  }

  function headline(x, name) {
    x.save();
    x.translate(270, 467);
    x.rotate(layout.tilt * Math.PI / 180);
    x.fillStyle = ink;
    x.fillRect(-330, -4, 660, 600);
    const shade = x.createLinearGradient(0, -89, 0, 0);
    shade.addColorStop(0, ink + '00');
    shade.addColorStop(1, ink);
    x.fillStyle = shade;
    x.fillRect(-330, -89, 660, 89);
    x.shadowColor = ink;
    x.shadowBlur = 12;
    x.shadowOffsetY = 3;
    let size = 82, lines;
    for (; size >= 20; size -= 2) {
      x.font = display(size);
      lines = wrap(x, name, 366, 4);
      if (lines.length * size <= 87 && !lines.at(-1).endsWith('…')) break;
    }
    size = Math.max(20, size);
    const first = size * 0.34 - (lines.length - 1) * size * 0.52;
    lines.forEach((s, i) => text(x, s, display(size), paper, -241, first + i * size * 1.04, 366));
    x.restore();

    x.save();
    x.translate(...layout.badge.slice(0, 2));
    x.scale(layout.badge[2]/62, layout.badge[2]/62);
    x.rotate(0.21);
    x.fillStyle = badge;
    x.beginPath();
    for (let i = 0; i < 36; i++) {
      const r = i % 2 ? 53 : 62;
      x.lineTo(r * Math.cos(i * Math.PI / 18), r * Math.sin(i * Math.PI / 18));
    }
    x.fill();
    x.textAlign = 'center';
    text(x, '#1', display(43), ink, 0, 4, 76);
    text(x, tr('artist'), display(21), ink, 0, 27, 85);
    x.restore();
  }

  function ranking(x, title, items, left, width) {
    text(x, title, display(24), pink, left, 575, width);
    const names = items.slice(0, 5).map(it => it.title);
    if (!names.length) return;
    let rows, size = 20;
    // Allocate extra lines to the names that need them, keeping all five ranks.
    for (; size >= 14; size--) {
      x.font = display(size, 700);
      rows = names.map(name => wrap(x, name, width - 22, 14));
      if (rows.flat().length * size * 1.12 + rows.length * 5 <= 217) break;
    }
    size = Math.max(size, 14);
    while (rows.flat().length * size * 1.12 + rows.length * 5 > 217) {
      const longest = Math.max(...rows.map(r => r.length));
      const i = rows.findIndex(r => r.length === longest);
      rows[i] = wrap(x, names[i], width - 22, longest - 1);
    }
    const line = size * 1.12;
    const gap = Math.min(40 - line, (217 - rows.flat().length * line) / rows.length);
    let y = 614;
    rows.forEach((row, i) => {
      text(x, String(i + 1), inter(14), pink, left, y, 16);
      for (const s of row) {
        text(x, s, display(size, 700), paper, left + 22, y, width - 22);
        y += line;
      }
      y += gap;
    });
  }

  return async function draw(d, w) {
    const ar = d.artists[0];
    const [pic, mark] = await Promise.all([
      load(ar?.image ? `/img/${encodeURIComponent(ar.image)}/1000` : ''),
      load('/icons/rewind-mono.svg'),
      ...[yearFont, display(82), display(20, 700), inter(15), inter(13, 700)].map(f => document.fonts.load(f).catch(() => {})),
    ]);
    const c = Object.assign(document.createElement('canvas'), { width: 1080, height: 1920 });
    const x = c.getContext('2d');
    x.scale(2, 2);
    const gradient = x.createLinearGradient(...layout.gradient);
    gradient.addColorStop(0, soft);
    gradient.addColorStop(0.55, sheen);
    gradient.addColorStop(1, hot);
    if (mark) {
      const width = 260;
      x.drawImage(mark, (540 - width) / 2, 26, width, width * mark.naturalHeight / mark.naturalWidth);
      x.globalCompositeOperation = 'source-in';
      x.fillStyle = ink;
      x.fillRect(0, 0, 540, 960);
      x.globalCompositeOperation = 'destination-over';
    }
    x.fillStyle = gradient;
    x.fillRect(0, 0, 540, 960);
    x.globalCompositeOperation = 'source-over';
    x.textAlign = 'center';
    if (!mark) text(x, tr('Playtrail Rewind'), display(26), ink, 270, 51, 350);
    text(x, String(d.year), yearFont, ink, 270, 185, 482);
    x.textAlign = 'left';
    // Keep the centre of the portrait clear, even with bright or transparent photos.
    const halo = Object.assign(document.createElement('canvas'), { width: 1080, height: 660 });
    const g = halo.getContext('2d');
    g.setTransform(2, 0, 0, 2, 0, -380);
    theme.drawSignal(g, w, colors, ...layout.signal, true);
    g.globalCompositeOperation = 'destination-in';
    const edges = g.createLinearGradient(0, 190, 0, 520);
    const face = g.createLinearGradient(0, 0, 540, 0);
    for (const [pos, color] of [[0, 'transparent'], [.31, 'black'], [.78, 'black'], [1, 'transparent']]) edges.addColorStop(pos, color);
    for (const [pos, color] of [[0, 'black'], [.16, 'black'], [.35, 'transparent'], [.65, 'transparent'], [.84, 'black'], [1, 'black']]) face.addColorStop(pos, color);
    for (const mask of [edges, face]) {
      g.fillStyle = mask;
      g.fillRect(0, 190, 540, 330);
    }
    x.drawImage(halo, 0, 190, 540, 330);
    portrait(x, pic, ar?.title || 'Playtrail');
    if (ar) headline(x, ar.title);
    else {
      x.fillStyle = ink;
      x.fillRect(0, 478, 540, 482);
    }
    ranking(x, tr('Top artists'), d.artists, 32, 194);
    ranking(x, tr('Top tracks'), d.tracks, 246, 262);
    x.fillStyle = '#ffffff47';
    x.fillRect(32, 824, 476, 1);
    const stats = [];
    if (d.seconds > 0) stats.push([tr('Minutes listened'), Math.round(d.seconds / 60)]);
    stats.push([tr('Plays'), d.total], [tr('Days active'), d.activeDays]);
    stats.forEach(([name, count], i) => {
      const last = i === stats.length - 1;
      const left = last ? 508 : i ? 239 : 32;
      const width = last ? 118 : i ? 133 : 188;
      x.textAlign = last ? 'right' : 'left';
      text(x, fmtNum(count), display(46), paper, left, 882, width);
      text(x, name, inter(18, 600), label, left, 916, width);
    });
    return new Promise((ok, bad) => c.toBlob(b => b ? ok(b) : bad(new Error('no picture')), 'image/png'));
  };
}

/** Draws the picture right away, so it can be shown and shared straight from a tap (iOS needs that). */
export function shareCard(d, w, root) {
  const theme = editionFor(d.year);
  const draw = theme.renderPoster || poster;
  return draw(theme, palette(root))(d, w).then((blob) => ({
    url: URL.createObjectURL(blob), // freed when the story closes
    async share() {
      const file = new File([blob], `playtrail-rewind-${d.year}.png`, { type: 'image/png' });
      if (navigator.canShare?.({ files: [file] })) {
        try {
          await navigator.share({ files: [file], title: tr('Playtrail Rewind {y}', { y: d.year }) });
          return tr('Shared');
        } catch (e) {
          if (e.name === 'AbortError') return tr('Sharing cancelled');
        }
      }
      Object.assign(document.createElement('a'), { href: this.url, download: file.name }).click();
      return tr('Picture saved');
    },
  }));
}
