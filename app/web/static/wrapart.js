import { esc, raw } from './lib.js';
export function drawScene(svg, key, w, stamp) {
  const A = 'var(--accent)',
    B = 'var(--wave)',
    C = 'var(--ink)',
    D = 'var(--bg)',
    G = 'url(#duo)';
  const repeat = (n, fn) => Array.from({ length: n }, (_, i) => fn(i)).join('');
  const group = (shape, move, delay = 0, time = 650) =>
    '<g data-move="' + move + '" data-delay="' + delay + '" data-time="' + time + '">' + shape + '</g>';
  const circle = (x, y, r, f) => '<circle cx="' + x + '" cy="' + y + '" r="' + r + '" fill="' + f + '"/>';
  const rect = (x, y, w, h, r, f) => '<rect x="' + x + '" y="' + y + '" width="' + w + '" height="' + h + '" rx="' + r + '" fill="' + f + '"/>';
  const label = (x, y, text, size, color) =>
    '<text text-anchor="middle" x="' +
    x +
    '" y="' +
    y +
    '" style="font-family:var(--ed-year),var(--display)" font-weight="800" font-size="' +
    size +
    '" fill="' +
    color +
    '">' +
    esc(text) +
    '</text>';
  const turn = (angle, shape) => '<g transform="rotate(' + angle + ' 195 140)">' + shape + '</g>';
  const flare = (x, y, r, f) =>
    '<path transform="translate(' + x + ' ' + y + ') scale(' + r + ')" d="M0 -33Q3 -3 25 0Q3 3 0 33Q-3 3 -25 0Q-3 -3 0 -33" fill="' + f + '"/>';
  const ring = (r, f, w) => '<circle cx="195" cy="140" r="' + r + '" fill="none" stroke="' + f + '" stroke-width="' + w + '"/>';
  let art = '';
  switch (key) {
    case 'halfway':
    case 'daylight':
      art = repeat(20, (i) => group(turn(i * 18, rect(189, 10, 12, 33, 6, B)), 'sun', i * 25)) + group(circle(195, 140, 82, G), 'rise');
      break;
    case 0:
      art =
        repeat(27, (i) => group(circle((i * 73 + 19) % 389, (i * 41 + 13) % 265, 1 + (i % 3), i % 2 ? C : B), 'spark', i * 25)) +
        group('<path d="M226 24A118 118 0 1 0 309 182A101 101 0 0 1 226 24" fill="' + G + '"/>', 'moon', 40, 1100) +
        [
          [252, 94, 1.35],
          [324, 50, 0.6],
          [58, 192, 0.65],
          [299, 232, 0.5],
        ]
          .map(([x, y, r], i) => group(flare(x, y, r, A), 'spark', 350 + i * 110))
          .join('');
      break;
    case 2: {
      // The entire streak, grouped into at most 90 equal-width intervals.
      const offset = Math.round((Date.parse(w.streakStart) - Date.parse(w.streakStart?.slice(0,4) + '-01-01')) / 86400000);
      const days = w.calendar?.slice(offset, offset + w.longestStreak) || [];
      const count = Math.min(days.length, 90);
      const levels = Array.from({length: count}, (_, i) => {
        const part = days.slice(Math.floor(i*days.length/count), Math.floor((i+1)*days.length/count));
        return part.reduce((a,b) => a+b, 0) / part.length;
      });
      const peak = Math.max(1, ...levels);
      const step = Math.min(42, 374 / count);
      art = repeat(count * 3, i => {
        const col = i % count, row = Math.floor(i / count);
        const h = 68 * levels[col] / peak;
        return group(rect(195 + (col - count / 2 + .12) * step, 62 + row * 78 - h / 2, step * .76, h, 5, row === 1 ? A : G), 'grow', i * 13, 380);
      });
      break;
    }
    case 3:
      art =
        repeat(11, (i) => group(ring(30 + i * 12, i === 4 ? A : B, i === 4 ? 4 : 1.6), 'echo', (10 - i) * 60, 1100)) +
        group(circle(195, 140, 60, D) + rect(169, 108, 19, 64, 5, A) + rect(202, 108, 19, 64, 5, A), 'flip', 410);
      break;
    case 4:
      if (!w.calendar?.length) return;
      const diagonals = Array(39).fill('');
      w.calendar.forEach((n, i) => {
        const x = i % 25,
          y = Math.floor(i / 25);
        diagonals[x + y] += rect(4 + x * 15.4, 26 + y * 15.4, 12, 12, 2.4, n ? (n > 4 ? A : B) : 'var(--line)');
      });
      art = diagonals.map((shape, i) => group(shape, 'flip', i * 25, 480)).join('');
      break;
    case 5: {
      const hourly = w.busiestHours || [];
      const peak = Math.max(1, ...hourly);
      art = repeat(hourly.length, i => {
        const h = Math.max(2, 214 * hourly[i] / peak);
        return group(rect(29 + i * 13.9, 134 - h / 2, 11, h, 5, hourly[i] === peak ? C : hourly[i] ? G : B), 'grow', Math.abs(15 - i) * 38, 650);
      }) + [0,6,12,18,23].map(h => label(35 + h * 13.9, 268, String(h).padStart(2, '0'), 16, C)).join('');
      break;
    }
    case 6:
      art =
        repeat(24, (i) => group(turn(i * 15, rect(185, 8, 20, i % 3 ? 58 : 81, 10, i % 3 ? G : A)), 'spin', i * 32, 850)) +
        group(circle(195, 140, 42, A) + label(195, 151, '24h', 31, D), 'pop', 610);
      break;
    case 9:
      art =
        repeat(63, (i) => {
          const x = i % 9,
            y = Math.floor(i / 9);
          return group(rect(x * 46 - 12, 9 + y * 38, 46, 38, 0, (x + y) % 2 ? B : D), 'check', x * 48 + y * 19, 480);
        }) + group(turn(-10, rect(36, 85, 318, 107, 9, A) + label(195, 172, stamp, 80, D)), 'stamp', 390, 600);
      break;
    case 10:
      art =
        repeat(7, (i) =>
          group(
            '<path d="M-50 ' +
              (48 + i * 17) +
              ' C90 ' +
              (-80 + i * 20) +
              ' 232 ' +
              (348 + i * 8) +
              ' 445 ' +
              (131 + i * 16) +
              '" stroke="' +
              (i === 3 ? C : G) +
              '" stroke-width="12" fill="none"/>',
            'flow',
            i * 65,
            920,
          ),
        ) + group(circle(195, 140, 37, D) + circle(195, 140, 28, A) + '<path d="M188 124L211 140L188 156Z" fill="' + D + '"/>', 'ride', 180, 1100);
      break;
    case 12: {
      const wedge = fraction => {
        const a = fraction * 36 * Math.PI / 180;
        return '<path d="M195 18A122 122 0 0 1 ' + (195 + 122 * Math.sin(a)) + ' ' + (140 - 122 * Math.cos(a)) +
          'L' + (195 + 68 * Math.sin(a)) + ' ' + (140 - 68 * Math.cos(a)) +
          'A68 68 0 0 0 195 72Z" fill="' + A + '"/>';
      };
      art = repeat(10, i => {
        const fraction = Math.max(0, Math.min(1, stamp / 10 - i));
        const track = wedge(1).replace(A, 'var(--line)');
        return group(turn(i * 36, track + (fraction ? wedge(fraction) : '') +
          '<path d="M195 18V72" stroke="var(--bg)" stroke-width="4"/>'), 'pop', i * 90, 530);
      }) + group(label(195, 154, stamp + '%', 40, C), 'spin', 620);
      break;
    }
    case 13:
      art =
        group(circle(195, 140, 110, G) + label(195, 178, '1×', 106, D), 'sock', 0, 950) +
        group(flare(58, 80, 1, A) + flare(327, 186, 0.8, C), 'spark', 500);
      break;
    case 14:
      art =
        repeat(24, (i) => group(turn(i * 15, rect(189, 8, 12, 30, 6, i % 2 ? B : A)), 'sun', i * 26)) +
        group(circle(195, 140, 89, G) + circle(195, 140, 76, D) + label(195, 151, stamp, 38, A), 'rise', 90, 1100);
      break;
  }
  svg.setAttribute('preserveAspectRatio', 'xMidYMid meet');
  svg.innerHTML =
    '<defs><linearGradient id="duo" x1="20%" y1="0%" x2="80%" y2="100%"><stop stop-color="' +
    A +
    '"/><stop offset="1" stop-color="' +
    B +
    '"/></linearGradient></defs>' +
    art;
}
export function animateArt(root) {
  const $ = (s) => root.querySelector(s);

  function loop(el, frames, ms, offset = 0) {
    if (!el) return;
    el.animate(frames, { duration: ms, iterations: Infinity, direction: 'alternate', easing: 'ease-in-out', delay: -offset });
  }
  root.querySelectorAll('.wr-picture > span').forEach((el, i) => {
    loop(el, [{ translate: '0 -4px' }, { translate: '0 5px' }], 2100 + i * 120, i * 950);
  });
  loop($('.wr-orbits'), [{ transform: 'rotate(-9deg) scale(.96)' }, { transform: 'rotate(14deg) scale(1.05)' }], 4600);
  loop(
    $('.wr-hero'),
    [
      { translate: '0 -6px', rotate: '-3deg' },
      { translate: '0 7px', rotate: '3deg' },
    ],
    2600,
  );
  root.querySelectorAll('.wr-eq u').forEach((el, i) => loop(el, [{ scale: '1 .28' }, { scale: '1 1.25' }], 230 + 87 * i, i * 90));
  root.querySelectorAll('[data-move]').forEach((el) => {
    const transform =
      {
        flip: 'perspective(400px) rotateY(90deg)',
        grow: 'scaleY(.04)',
        moon: 'rotate(-35deg)',
        check: 'scaleX(.05)',
        stamp: 'scale(1.7)',
        sock: 'translateY(-90px) rotate(-30deg)',
        flow: 'translateX(-45%)',
      }[el.dataset.move] || 'scale(.75)';
    el.animate([{ transform }, { transform: 'none' }], {
      duration: +el.dataset.time,
      delay: +el.dataset.delay,
      fill: 'backwards',
      easing: 'cubic-bezier(.16,1,.3,1)',
    });
  });
  const moves = {
    moon: [{ rotate: '-5deg' }, { rotate: '7deg' }],
    spin: [{ rotate: '-12deg' }, { rotate: '16deg' }],
    ride: [{ translate: '-37px -25px' }, { translate: '37px 25px' }],
    sock: [
      { rotate: '-12deg', translate: '0 -6px' },
      { rotate: '12deg', translate: '0 7px' },
    ],
    sun: [{ rotate: '-14deg' }, { rotate: '14deg' }],
  };
  const speeds = { spin: 3100, sun: 3000 };
  root.querySelectorAll('.wr-art [data-move]').forEach((el, i) => {
    const m = el.dataset.move;
    if (!moves[m]) return;
    loop(el, moves[m], speeds[m] || 2250, i * (m === 'spin' || m === 'sun' ? 0 : 125));
  });
}
export function yearCard(value, signal = false) {
  const loops = Array.from(
    { length: 16 },
    (_, i) =>
      '<ellipse cx="300" cy="210" rx="' +
      (166 + 8 * i) +
      '" ry="' +
      (95 + 6 * i) +
      '" transform="rotate(' +
      (i - 8) * 2.1 +
      ' 300 210)" stroke="url(#spectrum)" stroke-width="' +
      (i % 4 === 0 ? 5 : 1.9) +
      '" opacity="' +
      (1 - i * 0.035) +
      '" fill="none"/>',
  ).join('');
  const stars = [
    [139, 115, 1],
    [453, 311, 1.3],
    [418, 69, 0.65],
    [88, 245, 0.5],
    [325, 352, 0.52],
  ]
    .map(
      ([x, y, r]) =>
        '<path transform="translate(' +
        x +
        ' ' +
        y +
        ') scale(' +
        r +
        ')" d="M0 -28 Q3 -3 20 0 Q3 3 0 28 Q-3 3 -20 0 Q-3 -3 0 -28" fill="var(--ink)"/>',
    )
    .join('');
  return raw(
    '<div class="wr-year' + (signal ? ' wr-signal' : '') + '">' +
      (signal ? '<canvas width="1080" height="1080" aria-hidden="true"></canvas>' : '') + '<svg aria-hidden="true" class="wr-orbits" viewBox="0 0 600 420"><defs><linearGradient id="spectrum" x1="0%" y1="0%" x2="95%" y2="80%"><stop style="stop-color:var(--ed-1)"/><stop offset=".31" style="stop-color:var(--ed-soft)"/><stop offset=".56" style="stop-color:var(--ed-3)"/><stop offset=".79" style="stop-color:var(--ed-2)"/><stop offset="1" style="stop-color:var(--ed-1)"/></linearGradient></defs>' +
      loops +
      stars +
      '</svg><h2>' +
      esc(value) +
      '</h2></div>',
  );
}

// Driven by the story clock so a hold, pause or hidden tab freezes the filmstrip too.
export function rewindPlayer(slide) {
  const covers = [...slide.querySelectorAll('.wr-reel .sl')];
  const dates = slide.querySelectorAll('.wr-rewind-date span');
  let current = -1;
  function paint(progress) {
    // Ease into the rewind, accelerate through the middle and land on the first album.
    const position = (covers.length - 1) * (progress - Math.sin(2 * Math.PI * progress) * 0.095);
    const index = Math.round(position);
    if (current !== index && dates.length) {
      dates[current]?.classList.remove('active');
      dates[index].classList.add('active');
      current = index;
    }
    covers.forEach((cover, i) => {
      let delta = i - position;
      // The ends wrap out of view, keeping both sides of the lead cover populated.
      if (covers.length >= 5) delta -= Math.round(delta / covers.length) * covers.length;
      const distance = Math.abs(delta);
      if (distance >= 2.5) {
        if (!cover.hidden) cover.hidden = true;
        return;
      }
      if (cover.hidden) cover.hidden = false;
      const depth = Math.min(1, distance);
      const x = delta * (99 - 17 * depth);
      const scale = 1 - 0.22 * depth + (covers.length === 1 ? 0.06 * progress : 0);
      cover.style.transform = `translateX(${x}%) rotate(${delta * 7}deg) scale(${scale})`;
      cover.style.opacity = Math.min(1 - distance * 0.21, (2.5 - distance) * 1.4);
      cover.style.zIndex = 3 - Math.round(distance);
    });
  }
  paint(0);
  return covers.length ? paint : null;
}
