// A year selects its own art direction. Older recaps keep their original profile.
// Palette and type live on .wr[data-edition] in wrapped.css.
const signal = {
  id: 'signal', drawSignal: radialSignal,
  poster: { yearSize: 166, tilt: -4, badge: [459, 420, 47], signal: [270, 395, 262], gradient: [0, 0, 280, 540] },
};
const editions = new Map([[2026, signal]]);
export const editionFor = year => editions.get(Number(year)) || signal;
// Years before the first edition keep the story they had in v0.4.5 (wrapclassic.js).
export const editionOf = year => (Number(year) < 2026 ? 'classic' : editionFor(year).id);

export function palette(root) {
  const css = getComputedStyle(root);
  const read = key => css.getPropertyValue('--ed-' + key).trim();
  return {
    bg: read('bg'), ink: read('ink'), coral: read('1'), ice: read('2'), violet: read('3'),
    soft: read('soft'), label: read('label'), display: read('display'), year: read('year'), text: read('text'),
    periods: ['night', 'morning', 'afternoon', 'evening'].map(k => read(k)),
  };
}

// Same coordinates on the story and poster. Day zero is at twelve o'clock.
function radialSignal(x, w, colors, cx, cy, radius, poster = false) {
  const days = w.calendar || [], peak = Math.max(1, ...days);
  if (!days.length) return;
  x.save();
  x.translate(cx, cy);
  x.scale(radius / 200, radius / 200);
  const step = 2 * Math.PI / days.length, top = -Math.PI / 2;
  const arc = (r, from, to, width, color, alpha) => {
    x.globalAlpha = alpha;
    x.beginPath();
    x.arc(0, 0, r, from, to);
    x.lineWidth = width;
    x.strokeStyle = color;
    x.stroke();
  };
  x.lineCap = 'round';
  for (const r of [99, 104, 109, 188]) arc(r, 0, 2 * Math.PI, 0.9, poster ? colors.bg : colors.ice, 0.34);
  days.forEach((count, i) => {
    if (!count) return;
    const a = top + i * step;
    const length = 8 + 65 * count / peak;
    const c = colors.periods[w.dayParts?.[i] - 1] || colors.ice;
    const stroke = (r1, r2, color, alpha, width) => {
      x.beginPath();
      x.moveTo(r1 * Math.cos(a), r1 * Math.sin(a));
      x.lineTo(r2 * Math.cos(a), r2 * Math.sin(a));
      x.strokeStyle = color;
      x.lineWidth = width;
      x.globalAlpha = alpha;
      x.stroke();
    };
    if (poster) stroke(114, 114 + length, colors.bg, 0.7, 2.2);
    stroke(114, 114 + length, c, 1, 1.53);
    stroke(109, 109 - length * .14, c, .52, 1.2);
  });
  const start = w.streakStart && (Date.parse(w.streakStart) - Date.parse(w.streakStart.slice(0, 4) + '-01-01')) / 86400000;
  if (Number.isFinite(start) && w.longestStreak > 1) {
    arc(193, top + (start - .5) * step, top + (start + w.longestStreak - .5) * step, 3.2, colors.ink, 1);
  }
  x.restore();
}
