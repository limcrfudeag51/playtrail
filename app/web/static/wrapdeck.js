import { html, avatar, fmtNum, announce } from './lib.js';
import { tr, LOC } from './i18n.js';
import { editionFor, palette } from './wrapedition.js';

export function collection(artists) {
  return html`<div class="rc-deck">
    <h2>Rewind Cards</h2>
    <div class="rc-space">
      <div class="rc-turn">
        <div class="rc-face"><canvas width="1080" height="1440" role="img"></canvas><i></i></div>
      </div>
    </div>
    <div class="rc-tools">
      <div class="rc-picker" role="group" aria-label="${tr('Artists')}">
        ${artists.slice(0, 5).map((a, i) => html`<button type="button" aria-label="${i + 1}. ${a.title}" data-rank="${i}">${avatar(a.id, a.title, a.image, 1000)}</button>`)}
      </div>
      <button type="button" class="rc-save">
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4" /></svg
        >${tr('Save card')}
      </button>
      <span class="rc-read" role="status"></span>
    </div>
  </div>`;
}

function cardData(a, w) {
  const stat = w.artistCards?.[a.id];
  const info = [[tr('Plays'), fmtNum(a.count)]];
  if (stat)
    info.push(
      [
        tr('First play'),
        new Date(stat.first + 'T12:00:00').toLocaleDateString(LOC, { day: 'numeric', month: 'short' }),
      ],
      [tr('Peak month'), new Date(2000, stat.month, 1).toLocaleDateString(LOC, { month: 'short' })],
    );
  return info;
}

// Render the exact same artwork for display and export. All coordinates in 540×720 units.
function draw(canvas, d, w, rank, colors, pic, logo, stats) {
  const a = d.artists[rank],
    x = canvas.getContext('2d');
  const { bg, ink, ice, coral, violet, soft } = colors;
  const [hi, mid, lo] = [
    [ice, violet, soft],
    [soft, coral, violet],
    [violet, ice, soft],
    [ice, coral, violet],
    [soft, violet, ice],
  ][rank];
  x.setTransform(2, 0, 0, 2, 0, 0);
  const fill = (paint, l, t, width, height) => {
    x.fillStyle = paint;
    x.fillRect(l, t, width, height);
  };
  const gradient = (coords, list) => {
    const g = x.createLinearGradient(...coords);
    list.forEach(([f, c]) => g.addColorStop(f, c));
    return g;
  };
  const foil = gradient(
    [0, 40, 520, 690],
    [
      [0, hi],
      [0.18, ink],
      [0.32, mid],
      [0.55, lo],
      [0.68, ink],
      [0.84, hi],
      [1, mid],
    ],
  );
  const font = (size, weight = 800) => weight + ' ' + size + 'px ' + colors.display + ',sans-serif';
  function text(value, left, y, size, color = ink, width = 460, weight = 800) {
    x.font = font(size, weight);
    x.fillStyle = color;
    x.fillText(value, left, y, width);
  }
  fill(foil, 0, 0, 540, 720);
  x.save();
  x.beginPath();
  x.roundRect(6, 6, 528, 708, 23);
  x.clip();
  fill(bg, 0, 0, 540, 720);
  fill(
    gradient(
      [0, 0, 540, 500],
      [
        [0, hi],
        [0.5, mid],
        [1, lo],
      ],
    ),
    0,
    0,
    540,
    540,
  );
  if (pic) {
    const size = Math.min(pic.naturalWidth, pic.naturalHeight);
    x.save();
    x.filter = 'grayscale(100%) contrast(108%)';
    x.globalCompositeOperation = 'multiply';
    x.drawImage(pic, (pic.naturalWidth - size) / 2, (pic.naturalHeight - size) / 2, size, size, 0, 0, 540, 540);
    x.restore();
    x.globalAlpha = 0.35;
    x.drawImage(pic, (pic.naturalWidth - size) / 2, (pic.naturalHeight - size) / 2, size, size, 0, 0, 540, 540);
    x.globalAlpha = 1;
  } else {
    x.textAlign = 'center';
    text(
      a.title
        .trim()
        .split(/\s+/)
        .slice(0, 2)
        .map((s) => Array.from(s)[0])
        .join('')
        .toUpperCase(),
      270,
      332,
      184,
      bg,
      410,
    );
    x.textAlign = 'left';
  }
  fill(
    gradient(
      [0, 0, 0, 545],
      [
        [0, bg + 'ec'],
        [0.25, bg + '00'],
        [0.53, bg + '00'],
        [0.86, bg + 'df'],
        [1, bg],
      ],
    ),
    0,
    0,
    540,
    546,
  );
  const halo = document.createElement('canvas');
  halo.width = 1080;
  halo.height = 1080;
  const g = halo.getContext('2d');
  g.scale(2, 2);
  editionFor(d.year).drawSignal(g, w, colors, 270, 265, 299);
  g.globalCompositeOperation = 'destination-in';
  g.fillStyle = gradient(
    [0, 0, 540, 0],
    [
      [0, bg],
      [0.09, bg],
      [0.26, bg + '00'],
      [0.74, bg + '00'],
      [0.91, bg],
      [1, bg],
    ],
  );
  g.fillRect(0, 0, 540, 540);
  g.fillStyle = gradient(
    [0, 0, 0, 540],
    [
      [0, bg + '00'],
      [0.23, bg],
      [0.68, bg],
      [0.86, bg + '00'],
    ],
  );
  g.fillRect(0, 0, 540, 540);
  x.drawImage(halo, 0, 0, 540, 540);
  if (logo) x.drawImage(logo, 29, 30, 215, (215 * logo.naturalHeight) / logo.naturalWidth);
  else text('Playtrail Rewind', 28, 53, 24);
  x.textAlign = 'right';
  x.font = `800 32px ${colors.year},${colors.display},sans-serif`;
  x.fillStyle = hi;
  x.fillText(String(d.year), 508, 54);
  x.textAlign = 'left';
  text('#' + (rank + 1), 28, 454, 76, foil);
  const name = a.title.trim();
  let size = 88,
    lines;
  const split = () => {
    x.font = font(size);
    const rows = [''];
    const tokens = name.split(/(\s+)/u);
    for (const word of tokens) {
      if (x.measureText(rows.at(-1) + word).width > 472 && rows.at(-1).trim()) rows.push('');
      for (const ch of Array.from(word)) {
        if (x.measureText(rows.at(-1) + ch).width > 472) rows.push('');
        if (ch.trim() || rows.at(-1)) rows[rows.length - 1] += ch;
      }
    }
    return rows.map((t) => t.trim()).filter(Boolean);
  };
  do {
    lines = split();
    if (lines.length * size <= 114 || size <= 28) break;
    size -= 2;
  } while (true);
  if (lines.length > 4) lines = [...lines.slice(0, 3), lines[3] + '…'];
  const first = 515 - (lines.length - 1) * size * 0.48 + size * 0.24;
  lines.forEach((v, i) => text(v, 29, first + i * size * 0.96, size, ink, 476));
  fill(foil, 30, 587, 480, 2);
  stats.forEach(([k, v], i) => {
    const left = 30 + i * 167;
    text(k, left, 628, 22, hi, 154, 650);
    text(v, left, 678, 43, ink, 151);
  });
  x.restore();
}

export function mountDeck(slide, d, w, reduce, pause, initial, remember) {
  const root = slide.querySelector('.rc-deck'),
    face = root.querySelector('.rc-face'),
    turn = root.querySelector('.rc-turn');
  const buttons = [...root.querySelectorAll('[data-rank]')],
    save = root.querySelector('.rc-save');
  const canvas = face.querySelector('canvas'),
    read = root.querySelector('.rc-read');
  const logo = new Image(),
    colors = palette(slide);
  logo.src = '/icons/rewind.svg';
  const ready = Promise.all([document.fonts.ready, document.fonts.load(`800 32px ${colors.year}`).catch(() => {}), logo.decode().catch(() => {})]);
  let selected = initial,
    version = 0,
    flight,
    down;
  function show(index, user = false) {
    if (user) pause();
    const id = ++version;
    const dir = index < selected ? -1 : 1;
    selected = index;
    remember(index);
    const a = d.artists[index],
      stats = cardData(a, w);
    const label = index + 1 + '. ' + a.title + '. ' + stats.map((pair) => pair.join(' ')).join('. ');
    buttons.forEach((btn, i) => btn.setAttribute('aria-pressed', String(i === index)));
    save.disabled = true;
    const img = buttons[index].querySelector('img');
    flight?.cancel();
    const paint = (photo) => draw(canvas, d, w, index, colors, photo, logo.naturalWidth ? logo : null, stats);
    paint(img?.naturalWidth ? img : null);
    canvas.setAttribute('aria-label', label);
    if (user) read.textContent = label;
    if (!reduce)
      flight = turn.animate(
        [
          { transform: 'translateZ(-155px) rotateY(' + dir * 88 + 'deg) rotateZ(-6deg)', opacity: 0 },
          { transform: 'translateZ(12px) rotateY(' + dir * -8 + 'deg) rotateZ(1deg)', opacity: 1, offset: 0.71 },
          { transform: 'none', opacity: 1 },
        ],
        { duration: user ? 470 : 1100, easing: 'cubic-bezier(.23,1,.32,1)' },
      );
    Promise.all([ready, img?.decode().catch(() => {})]).then(() => {
      if (id !== version || !slide.isConnected || slide.inert) return;
      paint(img?.naturalWidth ? img : null);
      save.disabled = false;
    });
  }
  buttons.forEach((button, i) => (button.onclick = () => show(i, true)));
  const space = root.querySelector('.rc-space');
  space.onpointerdown = (e) => {
    e.stopPropagation();
    if (!e.isPrimary) return;
    pause();
    space.setPointerCapture(e.pointerId);
    down = e.clientX;
  };
  space.onpointermove = (e) => {
    if (reduce || !e.isPrimary) return;
    const r = space.getBoundingClientRect();
    const u = (e.clientX - r.left) / r.width - 0.5,
      v = (e.clientY - r.top) / r.height - 0.5;
    face.style.transform = 'rotateY(' + u * 22 + 'deg) rotateX(' + -v * 18 + 'deg)';
    face.style.setProperty('--tilt', u * 95 + '%');
  };
  const reset = () => {
    face.style.transform = '';
    face.style.removeProperty('--tilt');
    down = null;
  };
  space.onpointerleave = space.onpointercancel = reset;
  space.onpointerup = (e) => {
    if (down != null && Math.abs(e.clientX - down) > 32)
      show((selected + (e.clientX < down ? 1 : -1) + buttons.length) % buttons.length, true);
    reset();
  };
  save.onclick = () => {
    pause();
    const name = 'playtrail-rewind-' + d.year + '-' + (selected + 1) + '.png';
    canvas.toBlob((blob) => {
      if (!blob) {
        announce(tr('Sharing failed'));
        return;
      }
      const url = URL.createObjectURL(blob);
      Object.assign(document.createElement('a'), { href: url, download: name }).click();
      setTimeout(() => URL.revokeObjectURL(url), 30000);
      announce(tr('Picture saved'));
    }, 'image/png');
  };
  show(initial);
}
