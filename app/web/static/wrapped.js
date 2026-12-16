// Playtrail Rewind: the year as a full-screen story of slides, ending in a picture to share.
import { html, raw, api, fmtNum, plural, sleeve, avatar, announce, toast, hours, hourLabel } from './lib.js';
import { mergeApps } from './apps.js';
import { editionFor, palette } from './wrapedition.js';
import { shareCard } from './wrapcard.js';
import { tr, LOC } from './i18n.js';
import { spring, project, rubberband } from './spring.js';

import { collection, mountDeck } from './wrapdeck.js';
import { cinema, atmosphere, clock } from './wrapcinema.js';
import { transition, signalPlayer } from './wrapmotion.js';
import { drawScene, animateArt, yearCard, rewindPlayer } from './wrapart.js';
const MONTH = (m) => new Date(2000, m, 1).toLocaleDateString(LOC, { month: 'long' });
const DAY = (s) => new Date(s + 'T12:00').toLocaleDateString(LOC, { weekday: 'long', day: 'numeric', month: 'long' });
const pct = (n, of) => (of ? Math.round((n / of) * 100) : 0);
function pctList(items, total) {
  if (!total) return items.map(() => 0);
  const rawPcts = items.map((it) => (it.count / total) * 100);
  const floored = rawPcts.map(Math.floor);
  const sum = items.reduce((a, it) => a + it.count, 0);
  const target = sum === total ? 100 : Math.round((sum / total) * 100);
  let rem = Math.max(0, target - floored.reduce((a, b) => a + b, 0));
  rawPcts
    .map((v, idx) => [v - floored[idx], idx])
    .sort((a, b) => b[0] - a[0])
    .slice(0, rem)
    .forEach(([, idx]) => floored[idx]++);
  return floored;
}
const svg = (p) => raw(`<svg class="i" aria-hidden="true" viewBox="0 0 24 24">${p}</svg>`);
const I = {
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  prev: '<path d="m15 5-7 7 7 7"/>',
  next: '<path d="m9 5 7 7-7 7"/>',
  pause: '<path d="M8 5v14M16 5v14"/>',
  play: '<path d="m7 4.5 13 7.5-13 7.5z"/>',
};

/** Morning person, night owl...: the part of the day with the most listens. */
export function persona(h) {
  const sum = (a, b) => h.slice(a, b).reduce((x, y) => x + y, 0);
  const parts = [
    ['Night owl', sum(0, 5)],
    ['Early bird', sum(5, 12)],
    ['Afternoon listener', sum(12, 18)],
    ['Evening listener', sum(18, 24)],
  ];
  return parts.reduce((a, b) => (b[1] > a[1] ? b : a))[0];
}
const equalizer = html`<em class="wr-eq" aria-hidden="true"><u></u><u></u><u></u></em>`;
const date = (s) => new Date(s + 'T12:00').toLocaleDateString(LOC, { day: 'numeric', month: 'short' });
const art = (it, kind, size) => (kind === 'artist' ? avatar(it.id, it.title, it.image, size) : sleeve(it.albumId || it.id, it.title, it.image, size));
const plays = (n) => plural(n, 'play', 'plays');
const days = (n) => plural(n, 'day', 'days');
const best = (counts) => counts.indexOf(Math.max(...counts));
const weekday = (i, style = 'long') => new Date(2023, 0, 1 + i).toLocaleDateString(LOC, { weekday: style });

export function slides(d, w) {
  const S = [],
    who = persona(w.hours),
    mins = Math.round(d.seconds / 60);
  const add = (img, body, label, scene = '', stamp = '', duration = 7600) => S.push({ img, body, label, scene, stamp, duration });
  const fact = (scene, lead, title, sub, stamp = '') => {
    const portraits = scene === 7 || scene === 8;
    const items = ({
      7: d.discoveries,
      8: [{ id: w.loyalId, title: w.loyal, image: w.loyalImage }],
      10: w.sessionCovers,
      11: [w.oldest, w.newest],
      13: [w.once],
      14: [w.habit],
    })[scene];
    const pictures = items?.length && (portraits || scene === 11 || items.some(it => it.image))
      ? html`<div class="wr-pictures" aria-hidden="true">
          ${items.map((it, i) => html`<div class="wr-picture" style="--i:${i}">
            ${art(it, portraits ? 'artist' : 'album', 600)}
            ${scene === 11 ? html`<strong>${it.year}</strong>` : ''}
          </div>`)}
        </div>`
      : html`<svg class="wr-art" viewBox="0 0 390 280" aria-hidden="true"></svg>`;
    const layout = [0, 'daylight', 5, 7, 11, 14].includes(scene) ? 'above' : [2, 4, 9, 12].includes(scene) ? 'middle' : 'below';
    add(
      items?.find(it => it.image)?.image,
      html`<div class="wr-fact ${layout}">
        <div class="wr-copy">
          <p class="k">${lead}</p>
          <h2 class="big ${[2,3,4,5,6,7,10,11,14].includes(scene) ? '' : 'word'}">${title}</h2>
          <p class="sub">${sub}</p>
        </div>
        ${pictures}
      </div>`,
      lead,
      scene,
      stamp,
    );
  };
  const spotlight = (items, kind, lead, detail) => {
    const it = items[0];
    if (!it) return;
    add(
      it.image,
      html`<div class="wr-feature">
        <div class="wr-spot ${kind}">
          <div class="wr-tiles" aria-hidden="true">${Array.from({ length: 21 }, (_, i) => art(items[i % items.length], kind, 128))}</div>
          <div class="wr-hero">${art(it, kind, 600)}</div>
        </div>
        <div class="wr-copy">
          <p class="k">${lead}</p>
          <h2 class="name">${it.title}</h2>
          <p class="sub">${it.sub}</p>
          <p class="fine">${detail}</p>
        </div>
      </div>`,
      lead,
      kind,
    );
  };
  const ranking = (items, kind, title, total) => {
    if (items.length < 2) return;
    const label = tr('Your top {n}', { n: items.length });
    const sharePcts = total ? pctList(items, total) : null;
    add(
      items[0].image,
      html`<div class="wr-ranking">
        <div class="wr-rank-title">
          <p class="k">${label}</p>
          <h2 class="big">${title}</h2>
          ${kind === 'app' ? '' : html`<div class="wr-stack" aria-hidden="true">${items.slice(0, 3).map(it => art(it, kind, 600))}</div>`}
        </div>
        <ol class="wr-list">
          ${items.map(
            (it, i) =>
              html`<li style="--i:${i};--portion:${pct(it.count, items[0].count)}%">
                <span class="n">${i + 1}</span>${kind === 'app' ? '' : art(it, kind, 128)}
                <div class="wr-meta"><b title="${it.title || it.name}">${it.title || it.name}</b>${it.sub ? html`<small>${it.sub}</small>` : ''}</div>
                ${!i ? equalizer : ''}<span class="num">${sharePcts ? sharePcts[i] + '%' : fmtNum(it.count) + '×'}</span>
              </li>`,
          )}
        </ol>
      </div>`,
      label + ' ' + title.toLocaleLowerCase(), // "Your top 5 tracks", like the other story names
      'list',
      null,
      9500,
    );
  };
  const covers = w.rewindCovers?.length ? w.rewindCovers : d.albums;
  const intro = html`<div class="wr-rewind-title">
      <p><svg class="wr-trace-logo" aria-hidden="true" viewBox="0 0 859 102"><g transform="translate(1 1) scale(.5)"><path pathLength="1" d="M140 22L19 92L103 141C121 151 140 141 140 120V113C140 96 148 87 163 79L261 22V162L201 127" stroke="var(--ed-2)" stroke-linecap="round" stroke-linejoin="round" stroke-width="33" fill="none"/></g></svg><img src="/icons/rewind.svg"  width="859" height="102" alt="${tr('Playtrail Rewind')}"></p>
      <h2>${d.year}</h2>
    </div>
    ${covers.length ? html`<div class="wr-reel" aria-hidden="true">
      ${covers.map(it => art(it, 'album', 600))}
    </div>` : ''}
    <div class="wr-rewind-foot">
      ${covers[0]?.day ? html`<div class="wr-rewind-date" aria-hidden="true">
        ${covers.map(it => html`<span>${date(it.day)}</span>`)}
      </div>` : ''}
      <p class="sub">${tr('Tap right for next, left for back')}</p>
    </div>`;
  add(covers[0]?.image, intro, tr('Intro'), 'intro', null, Math.max(4700, covers.length * 570));
  const [tk, ar, al] = [d.tracks[0], d.artists[0], d.albums[0]];
  if (d.seconds > 0)
    fact(6, tr('Minutes listened'), fmtNum(mins), days(d.activeDays) + ' · ' + tr('Only tracks with a known length count.'));
  const peak = best(w.hours);
  fact(who === 'Night owl' ? 0 : 'daylight', tr('Your listening rhythm'), tr(who), tr('Your busiest hour started at {h}.', { h: hourLabel(peak) }));
  if (tk)
    spotlight(
      d.tracks,
      'track',
      tr('One more play couldn’t hurt'),
      plays(tk.count) + (w.topDayCount > 1 ? ' · ' + tr('{n} on {date} alone', { n: fmtNum(w.topDayCount), date: date(w.topDay) }) : ''),
    );
  ranking(d.tracks, 'track', tr('Tracks'));
  if (w.habit)
    fact(
      14,
      tr('Same song. Same hour. A ritual?'),
      days(w.habitDays),
      w.habit.title + ' · ' + w.habit.sub + ' · ' + hourLabel(w.habitHour),
      hourLabel(w.habitHour),
    );
  if (w.once) fact(13, tr('One play. No encore.'), w.once.title, w.once.sub + ' · ' + date(w.onceDay));
  if (w.sessionSeconds) {
    const last = w.sessionLast || '';
    let line = tr('{date} · {plays}, from {first} to {last}. No gap over 30 minutes.', {
      date: date(w.sessionDay),
      plays: plays(w.sessionCount) + (w.sessionArtists ? ' · ' + plural(w.sessionArtists, 'artist', 'artists') : ''),
      first: w.sessionFirst,
      last,
    });
    // a title that ends in a dot ("ELEMENT.") keeps it, and the sentence does not add a second one
    const k = last.endsWith('.') ? line.lastIndexOf(last + '.') : -1;
    if (k >= 0) line = line.slice(0, k + last.length) + line.slice(k + last.length + 1);
    fact(10, tr('Longest listening session'), w.sessionSeconds < 60 ? w.sessionSeconds + ' s' : hours(w.sessionSeconds), line);
  }
  if (al) spotlight(d.albums, 'album', tr('Your most played album'), plays(al.count));
  ranking(d.albums, 'album', tr('Albums'));
  if (w.oldest && w.newest && w.oldest.year < w.newest.year)
    fact(
      11,
      tr('Your release years'),
      w.newest.year - w.oldest.year === 1 ? tr('One year apart') : tr('{n} years apart', { n: w.newest.year - w.oldest.year }),
      w.oldest.title + ' (' + w.oldest.year + ') → ' + w.newest.title + ' (' + w.newest.year + ')',
    );
  fact(4, tr('You made time for music'), days(d.activeDays), plays(d.total) + ' · ' + d.year);
  if (w.longestStreak > 1)
    fact(
      2,
      tr('Your longest run without skipping a day'),
      days(w.longestStreak),
      w.streakStart ? date(w.streakStart) + ' – ' + date(w.streakEnd) : tr('days of music in a row'),
    );
  if (w.silence)
    fact(3, tr('Even your speakers got a break'), days(w.silence), w.silence === 1 ? date(w.silenceStart) : date(w.silenceStart) + ' – ' + date(w.silenceEnd));
  if (w.busiestCount)
    fact(
      5,
      tr('You wore out the play button'),
      plays(w.busiestCount),
      DAY(w.busiestDay) +
        (w.quietCount < w.busiestCount ? ' · ' + tr('Quietest active day: {date} ({n}×)', { date: date(w.quietDay), n: w.quietCount }) : ''),
    );
  if (w.weekdays?.some(Boolean)) {
    const day = best(w.weekdays),
      month = best(d.months);
    fact(
      9,
      tr('Your week peaked on'),
      weekday(day),
      plays(w.weekdays[day]) + ' · ' + tr('Busiest month: {m}', { m: MONTH(month) }) + ' (' + fmtNum(d.months[month]) + '×)',
      weekday(day, 'short').toUpperCase(),
    );
  }
  if (w.calendar?.length && d.total > 1) {
    let cumulative = 0;
    const halfway = w.calendar.findIndex(n => (cumulative += n) >= d.total / 2);
    if (halfway >= 0) {
      const day = new Date(d.year, 0, halfway + 1, 12).toLocaleDateString(LOC, {day:'numeric', month:'long'});
      fact('halfway', tr('Halfway through your plays'), day, tr('Play number {n} took you halfway through your year.', { n: fmtNum(Math.ceil(d.total / 2)) }));
    }
  }
  const apps = mergeApps(w.apps);
  if (apps.length) {
    const share = pctList(apps.slice(0, 5), d.total)[0];
    fact(12, tr('Most of your plays came from'), apps[0].name, tr('{n}% of all plays', { n: share }), share);
    ranking(apps.slice(0, 5), 'app', tr('Apps'), d.total);
  }
  if (d.summer?.length) spotlight(d.summer, 'track', tr('Your summer on repeat'), plays(d.summer[0].count) + ' ' + tr('in June, July and August'));
  if (d.discoveryCount && d.discoveries?.length)
    fact(
      7,
      tr('Newly discovered'),
      fmtNum(d.discoveryCount),
      tr('New to your history, including {artist}.', { artist: d.discoveries[0].title }),
    );
  if (ar) add(ar.image, collection(d.artists), 'Rewind Cards', 'cards', '', 12500);
  ranking(d.artists, 'artist', tr('Artists'));
  if (w.calendar?.some(Boolean)) {
    const key = [['night', tr('Night')], ['morning', tr('Morning')], ['afternoon', tr('Afternoon')], ['evening', tr('Evening')]];
    add(null, html`<div class="wr-signal-head"><p class="k">${tr('Your signal')} · ${d.year}</p>
      <p>${tr('This is what your year sounds like.')}</p></div>
      ${yearCard(fmtNum(d.total), true)}
      <div class="wr-signal-copy">
        <p class="wr-signal-key">${key.map(([part, label]) => html`<span style="--dot:var(--ed-${part})">${label}</span>`)}</p>
        <p class="wr-signal-note">${tr('One line per listening day. Longer means more plays. Colour marks your busiest time of day.')}</p>
        ${w.longestStreak > 1 ? html`<p class="wr-signal-note">${tr('White arc: {n} in a row.', {n: days(w.longestStreak)})}</p>` : ''}
      </div>`, tr('Your signal'), 'outro', null, 9500);
  } else add(
    null,
    html`<p class="wr-lead">${tr('Playtrail Rewind {y}', { y: d.year })}</p>
      ${yearCard(fmtNum(d.total))}
      <p class="sub">${tr('{a} on {b}', { a: plays(d.total), b: days(d.activeDays) })}</p>`,
    tr('Playtrail Rewind'),
    'outro',
    null,
    4500,
  );
  const alt = [
    tr('Playtrail Rewind {y}', { y: d.year }),
    tr('Top artists') + ': ' + d.artists.map(a => a.title).join(', '),
    tr('Top tracks') + ': ' + d.tracks.map(t => t.title).join(', '),
    d.seconds > 0 ? tr('Minutes listened') + ': ' + fmtNum(mins) : '',
    tr('Plays') + ': ' + fmtNum(d.total),
    tr('Days active') + ': ' + fmtNum(d.activeDays),
  ].filter(Boolean).join('. ');
  add(
    ar?.image,
    html`<img class="wr-card" alt="${alt}" />
      <div class="wr-act">
        <button class="btn" type="button" data-wr="share">${tr('Share your Rewind')}</button
        ><button class="btn ghost" type="button" data-wr="again">${tr('Again')}</button>
      </div>`,
    tr('Summary'),
  );
  // Keep the arc short. A sparse year can use secondary stories instead of empty slides.
  const optional = new Set([10,14,13,4,5,9,'halfway','album']);
  const topSong = S.find(s => s.scene === 'track');
  const extras = S.filter(s=>optional.has(s.scene) ||
    (s.scene==='track' && s!==topSong) ||
    (s.scene===12 && apps.length>1));
  const skip = new Set(extras.slice(0,Math.max(0,S.length-15)));
  return S.filter(s=>!skip.has(s));
}

const reduced = () => matchMedia('(prefers-reduced-motion:reduce)').matches;
/** Opens the story for year y. */
export async function openWrap(y) {
  if (document.querySelector('.wr')) return;
  let css = Promise.resolve();
  if (!document.querySelector('link[href="/wrapped.css"]')) {
    const l = Object.assign(document.createElement('link'), { rel: 'stylesheet', href: '/wrapped.css' });
    css = new Promise((r) => {
      l.onload = l.onerror = r;
    });
    document.head.append(l);
  }
  const [d, w] = await Promise.all([api('year?y=' + y), api('wrapped?y=' + y), css]); // never shown without its styling
  if (document.querySelector('.wr')) return;
  if (!d.total) {
    toast(tr('Nothing played in {y} yet', { y }));
    return;
  }
  const S = slides(d, w),
    back = document.activeElement,
    app = document.querySelector('#app');
  const el = document.createElement('div');
  el.className = 'wr';
  el.dataset.edition = editionFor(d.year).id;
  el.setAttribute('role', 'dialog');
  el.setAttribute('aria-modal', 'true');
  el.setAttribute('aria-label', tr('Playtrail Rewind {y}', { y: d.year }));
  el.innerHTML = html`<div class="wr-frame">
      <div class="wr-bg" aria-hidden="true"><div class="wr-grain"></div></div>
      <div class="wr-top">
        <div class="wr-bars" aria-hidden="true">${S.map(() => html`<span><i></i></span>`)}</div>
        <button class="wr-ib" type="button" data-wr="pause" aria-label="${tr('Pause')}">${svg(I.pause)}</button
        ><button class="wr-ib" type="button" data-wr="close" aria-label="${tr('Close Rewind')}">${svg(I.close)}</button>
      </div>
      <section class="wr-stage" aria-live="polite"></section>
      <div class="wr-controls">
        <button class="wr-ib" data-wr="index" aria-label="${tr('Stories')}">
          ${svg('<path d="M8 6h13M8 12h13M8 18h13M3 6h.2M3 12h.2M3 18h.2"/>')}
        </button>
        <button class="wr-ib" data-wr="prev" aria-label="${tr('Previous')}">${svg(I.prev)}</button>
        <button class="wr-ib" data-wr="next" aria-label="${tr('Next')}">${svg(I.next)}</button>
        <button class="wr-ib" data-wr="share" aria-label="${tr('Share your Rewind')}">
          ${svg('<path d="M12 15V3m-5 5 5-5 5 5M5 12H3v9h18v-9h-2"/>')}
        </button>
      </div>
      <dialog class="wr-index" aria-label="${tr('Stories')}">
        <div class="wr-index-head">
          <h2>${tr('Stories')}</h2>
          <button class="wr-ib" data-wr="dismiss" aria-label="${tr('Close')}">${svg(I.close)}</button>
        </div>
        ${S.map((s, k) => html`<button data-wr="jump" data-index="${k}">${k + 1} · ${s.label}</button>`)}
      </dialog>
    </div>`.__raw;
  document.body.append(el);
  app.inert = true;
  document.documentElement.classList.add('wr-on');
  const stage = el.querySelector('.wr-stage'),
    background = el.querySelector('.wr-bg'),
    fills = [...el.querySelectorAll('.wr-bars i')],
    pauseBtn = el.querySelector('[data-wr=pause]');
  let i = 0,
    t = 0,
    last = 0,
    paused = false,
    held = false,
    raf = 0,
    backgroundVersion = 0,
    closing = false;
  const frame = el.querySelector('.wr-frame');
  // Never reuse a visible image for a new cover, even when skipping several stories.
  const setBg = async (src) => {
    const version = ++backgroundVersion;
    const previous = background.querySelector('.on');
    if (previous && previous.getAttribute('src') === src) return;
    let next;
    if (src) {
      next = new Image();
      next.alt = '';
      next.src = src;
      try {
        await next.decode();
      } catch {
        next = null;
      }
    }
    if (closing || version !== backgroundVersion) return;
    if (next) {
      background.append(next);
      next.className = 'on';
      if (!reduced() && !paused) next.animate([{ opacity: 0 }, { opacity: 0.21 }], { duration: 950, easing: 'ease-in-out' });
    }
    if (!previous) return;
    const opacity = getComputedStyle(previous).opacity;
    previous.classList.remove('on');
    if (reduced() || paused) previous.remove();
    else {
      const fade = previous.animate([{ opacity }, { opacity: 0 }], { duration: 950, easing: 'ease-in-out', fill: 'forwards' });
      fade.onfinish = () => previous.remove();
    }
  };
  const card = shareCard(d, w, el);
  card.catch(() => {});
  const setPaused = (p) => {
    paused = p;
    pauseBtn.innerHTML = svg(p ? I.play : I.pause).__raw;
    pauseBtn.setAttribute('aria-label', tr(p ? 'Resume' : 'Pause'));
    run();
  };
  const menu = el.querySelector('dialog');
  let resumeAfterMenu = false;
  const restorePlayback = () => {
    if (!resumeAfterMenu) return;
    resumeAfterMenu = false;
    if (!closing && !media.matches && i < S.length - 1) setPaused(false);
  };
  menu.onclose = restorePlayback;
  // Measure the final text, not the animated entrance or the decorative overflow.
  function fitSlide(slide) {
    const body = slide.querySelector('.wr-ranking,.wr-feature,.wr-fact');
    const title = slide.querySelector('.big,.name,.wr-year h2');
    slide.classList.remove('compact', 'scrollable', 'at-end');
    if (title) {
      title.style.fontSize = '';
      const year = title.closest('.wr-year');
      const limit = stage.clientHeight * 0.32;
      const tooLarge = () => year ? title.scrollWidth > title.clientWidth + 1
        : title.offsetHeight > limit || title.scrollWidth > title.clientWidth + 1;
      let size = parseFloat(getComputedStyle(title).fontSize);
      while (size > 22 && tooLarge()) {
        size = Math.max(22, size - Math.max(2, Math.floor(size / 10)));
        title.style.fontSize = size + 'px';
      }
    }
    if (!body) return;
    if (body.offsetHeight > stage.clientHeight) slide.classList.add('compact');
    slide.classList.toggle('scrollable', body.offsetHeight > stage.clientHeight);
  }
  const resize = new ResizeObserver(() => {
    const slide = stage.lastElementChild;
    if (slide) fitSlide(slide);
  });
  resize.observe(stage);
  stage.addEventListener('scroll', (e) => {
    if (e.target.matches('.scrollable')) {
      const row = e.target;
      row.classList.toggle('at-end', row.scrollHeight - row.clientHeight - row.scrollTop < 3);
      if (!paused && !closing) setPaused(true);
    }
  }, true);
  let rewind, paintSignal, playScene, selectedRank=0, resumeDeck=false;
  const lights = atmosphere(background);
  const show = (n) => {
    if (resumeDeck && n!==i) {
      resumeDeck=false;
      if(!media.matches)setPaused(false);
    }
    const direction = n < i ? -1 : 1;
    frame.querySelector('.wr-flight')?.remove();
    paintSignal?.(Infinity);
    paintSignal = null;
    stage.querySelector('.leaving')?.remove();
    const old = stage.firstElementChild;
    if (old) {
      old.inert = true;
      old.classList.add('leaving');
      old.setAttribute('aria-hidden', 'true');
    }

    i = Math.max(0, Math.min(S.length - 1, n));
    t = 0;
    fills.forEach((f, k) => f.style.setProperty('--p', k < i ? 1 : 0));
    const s = S[i],
      src = s.img ? `/img/${encodeURIComponent(s.img)}/120` : '';
    el.classList.toggle('wr-last', i === S.length - 1);
    background.classList.toggle('dim', s.scene === 'outro' || s.scene === 3);
    setBg(src);
    const slide = document.createElement('div');
    slide.className = 'wr-slide';
    slide.dataset.scene = s.scene;
    slide.dataset.index = i;
    slide.innerHTML = s.body.__raw;
    stage.append(slide);
    playScene = null;
    if (s.scene === 'cards') mountDeck(slide,d,w,reduced(),()=>{
      if (!paused) {resumeDeck=true; setPaused(true)}
    },selectedRank,n=>selectedRank=n);
    rewind = s.scene === 'intro' ? rewindPlayer(slide) : null;
    const signal = slide.querySelector('.wr-signal canvas');
    if (signal) {
      editionFor(d.year).drawSignal(signal.getContext('2d'), w, palette(el), 540, 540, 530);
      const label = document.createElement('span');
      label.className = 'wr-signal-label';
      label.textContent = tr('Plays');
      signal.parentElement.append(label);
    }
    const graphic = slide.querySelector('.wr-art');
    if (graphic) (editionFor(d.year).drawScene || drawScene)(graphic, s.scene, w, s.stamp);
    slide.querySelectorAll('.wr-tiles>*').forEach((item, k) => item.style.setProperty('--i', k));
    fitSlide(slide);
    if (s.scene === 0 || s.scene === 'daylight') clock(slide,w,palette(el),!reduced() && !paused);
    el.querySelectorAll('[data-wr=prev]').forEach((b) => (b.disabled = i === 0));
    el.querySelectorAll('[data-wr=next]').forEach((b) => (b.disabled = i === S.length - 1));
    if (!reduced()) {
      animateArt(slide);
      transition(frame, old, slide, direction > 0);
      if (!paused) playScene = cinema(slide,d,w,palette(el));
      if (signal && !paused) {
        paintSignal = signalPlayer(slide, editionFor(d.year).drawSignal, w, palette(el));
        paintSignal(0);
      }
    } else old?.remove();
    stage.setAttribute('aria-label', tr('{i} of {n}: {label}', { i: i + 1, n: S.length, label: s.label }));

    if (i === S.length - 1) {
      setPaused(true);
      fills[i].style.setProperty('--p', 1);
      card.then(
        (c) => {
          const im = slide.querySelector('.wr-card');
          if (im) im.src = c.url;
        },
        () => {},
      );
      if (document.activeElement?.dataset?.wr === 'next') slide.querySelector('[data-wr=share]')?.focus();
    }
    run();
  };
  const tick = (now) => {
    raf = 0;
    if (!runs()) return;
    if (last) t += Math.min(now - last, 100);
    const DUR = S[i].duration;
    last = now;
    fills[i].style.setProperty('--p', Math.min(t / DUR, 1));
    if (rewind && !media.matches) rewind(Math.min(t / DUR, 1));
    if (!media.matches) lights?.paint(now);
    playScene?.(t);
    paintSignal?.(t);
    if (t >= DUR) show(i + 1);
    if (!raf && runs()) raf = requestAnimationFrame(tick);
  };
  const runs = () => !closing && !document.hidden && !paused && !held && i < S.length - 1;
  /** Starts the clock; it stops by itself when paused, held or on the last slide. */
  function run() {
    if (paused) {paintSignal?.(Infinity); playScene?.(Infinity)}
    for (const a of frame.getAnimations({ subtree: true })) {
      if (a.effect.getTiming().iterations !== Infinity) {
        // Settle entrances on pause so the text never freezes halfway into view.
        if (paused && i < S.length - 1 && a.playState === 'running') a.finish();
        continue;
      }
      if (paused || held || document.hidden) a.pause();
      else if (a.playState === 'paused') a.play();
    }
    if (!raf && runs()) {
      last = 0;
      raf = requestAnimationFrame(tick);
    }
  }
  const media = matchMedia('(prefers-reduced-motion:reduce)');
  const motionChange = () => {
    show(i);
    if (media.matches) setPaused(true);
  };
  media.addEventListener('change', motionChange);
  document.addEventListener('visibilitychange', run);
  const close = () => {
    media.removeEventListener('change', motionChange);
    document.removeEventListener('visibilitychange', run);
    if (closing) return;
    closing = true;
    lights?.close();
    pullSpring?.stop();
    resize.disconnect();
    cancelAnimationFrame(raf);
    card.then(
      (c) => URL.revokeObjectURL(c.url),
      () => {},
    );
    removeEventListener('keydown', key, true);
    const done = () => {
      el.remove();
      app.inert = false;
      document.documentElement.classList.remove('wr-on');
      back?.focus?.({ preventScroll: true });
    };
    if (reduced()) done();
    else
      el.animate([{ opacity: 1 }, { opacity: 0, transform: 'scale(.97)' }], { duration: 220, easing: 'cubic-bezier(.4,0,1,1)' }).finished.then(
        done,
        done,
      );
  };
  const go = (n) => {
    if (n < 0 || n >= S.length || n === i) return;
    if (i === S.length - 1) setPaused(false);
    show(n);
  }; // at either end nothing replays
  const key = (e) => {
    if (menu.open) return;
    if (S[i].scene === 'cards' && ['ArrowUp', 'ArrowDown'].includes(e.key)) {
      e.preventDefault();
      e.stopPropagation();
      const choices = stage.lastElementChild.querySelectorAll('[data-rank]');
      const target = choices[(selectedRank + (e.key === 'ArrowDown' ? 1 : -1) + choices.length) % choices.length];
      target.focus({preventScroll:true});
      target.click();
      return;
    }
    if(e.target.closest?.('.rc-tools') && e.code==='Space')return;
    if (e.code === 'Space' && (i < S.length - 1 || e.target === pauseBtn)) {
      e.preventDefault();
      e.stopPropagation();
      if (!e.repeat) pauseBtn.click();
      return;
    }
    const scroll = stage.querySelector('.scrollable:not(.leaving)');
    if (scroll && ['ArrowDown', 'ArrowUp', 'PageUp', 'PageDown', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      const step = e.key.startsWith('Page') ? scroll.clientHeight * 0.85 : 48;
      if (e.key === 'Home' || e.key === 'End') scroll.scrollTop = e.key === 'Home' ? 0 : scroll.scrollHeight;
      else scroll.scrollTop += e.key.endsWith('Down') ? step : -step;
    } else if (e.key === 'Escape') {
      e.preventDefault();
      close();
    } else if (e.key === 'ArrowRight') go(i + 1);
    else if (e.key === 'ArrowLeft') go(i - 1);
    else if (e.key === 'Tab') {
      // keep focus inside the story
      const f = [...el.querySelectorAll('button')].filter((b) => b.offsetParent && !b.disabled && !b.closest('[inert]')),
        a = f.indexOf(document.activeElement);
      e.preventDefault();
      f[a < 0 ? (e.shiftKey ? f.length - 1 : 0) : (a + (e.shiftKey ? -1 : 1) + f.length) % f.length].focus();
    } else return;
    e.stopPropagation();
  };
  addEventListener('keydown', key, true);
  el.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-wr]');
    if (!b) return;
    const a = b.dataset.wr;
    if (a === 'index') {
      resumeAfterMenu = !paused;
      setPaused(true);
      for (const b of menu.querySelectorAll('[data-index]')) b.setAttribute('aria-current', String(+b.dataset.index === i));
      menu.showModal();
      menu.querySelector('[aria-current=true]').scrollIntoView({ block: 'center' });
      return;
    }
    if (a === 'dismiss') {
      menu.close();
      return;
    }
    if (a === 'jump') {
      menu.close();
      // Dialog close events run later. Restore the story clock before mounting
      // the destination so its entrance uses the user's actual pause state.
      restorePlayback();
      go(Number(b.dataset.index));
      return;
    }
    if (a === 'close') close();
    else if (a === 'pause') {
      resumeDeck=false;
      if (paused && i === S.length - 1) go(0);
      else setPaused(!paused);
    } // play on the last slide starts over
    else if (a === 'again') go(0);
    else if (a === 'prev') go(i - 1);
    else if (a === 'next') go(i + 1);
    else if (a === 'share') {
      const resume = !paused;
      setPaused(true);
      b.disabled = true;
      try {
        announce(await (await card).share());
      } catch {
        announce(tr('Sharing failed'));
      } finally {
        b.disabled = false;
        if (resume && !closing) setPaused(false);
      }
    }
  });
  // tap left/right to step, hold to pause, swipe down to close (interruptible via spring.js)
  let down = null, pullY = 0, pullSpring = null, pts = [];
  const applyPull = (y) => {
    pullY = y;
    if (y === 0) {
      frame.style.transform = frame.style.opacity = '';
      return;
    }
    const ty = y > 0 ? y * 0.65 : rubberband(y, 90);
    const sc = y > 0 ? 1 - Math.min(y / 2000, 0.06) : 1;
    frame.style.transform = `translateY(${ty}px) scale(${sc})`;
    frame.style.opacity = y > 0 ? String(1 - Math.min(y / 650, 0.4)) : '1';
  };
  const releasePull = (vy) => {
    pullSpring?.stop();
    if (pullY <= 0.5 && vy <= 0) {
      applyPull(0);
      return;
    }
    pullSpring = spring({
      from: pullY,
      to: 0,
      velocity: vy,
      response: 0.34,
      damping: 0.9,
      onUpdate: applyPull,
      onDone: () => applyPull(0),
    });
  };
  const velocityY = () => {
    const now = performance.now();
    pts = pts.filter((p) => now - p.t < 110);
    if (pts.length < 2) return 0;
    const dt = (pts[pts.length - 1].t - pts[0].t) / 1000;
    return dt > 0.005 ? (pts[pts.length - 1].y - pts[0].y) / dt : 0;
  };
  stage.addEventListener('pointerdown', (e) => {
    if (e.target.closest('button, a')) return;
    stage.setPointerCapture(e.pointerId);
    pullSpring?.stop();
    pts = [{ y: e.clientY, t: performance.now() }];
    down = { scroll: !!e.target.closest('.scrollable'), x: e.clientX, y: e.clientY - pullY, t: performance.now(), drag: pullY > 0 };
    held = true;
    run();
  });
  stage.addEventListener('pointermove', (e) => {
    if (!down || down.scroll || reduced()) return;
    const now = performance.now();
    pts.push({ y: e.clientY, t: now });
    if (pts.length > 8) pts.shift();
    const dx = e.clientX - down.x;
    const dy = e.clientY - down.y;
    if (!down.drag && Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) down.drag = true;
    if (down.drag) applyPull(dy);
  });
  stage.addEventListener('pointercancel', () => {
    down = null;
    held = false;
    run();
    releasePull(0);
  });
  stage.addEventListener('pointerup', (e) => {
    held = false;
    run();
    if (!down) return;
    const dx = e.clientX - down.x,
      dy = e.clientY - down.y,
      quick = performance.now() - down.t < 300,
      wasDrag = down.drag;
    const scrolling = down.scroll && Math.abs(dy) > 8 && Math.abs(dy) > Math.abs(dx);
    down = null;
    if (scrolling) return;
    const vy = velocityY();
    const projected = pullY + project(vy, 0.996);
    if (wasDrag && (projected > 140 || pullY > 110) && vy >= -150) {
      close();
      return;
    }
    if (wasDrag) {
      releasePull(vy);
      return;
    }
    if (Math.abs(dx) > 50) go(i + (dx < 0 ? 1 : -1));
    else if (quick) {
      const r = stage.getBoundingClientRect();
      go(i + (e.clientX < r.left + r.width / 3 ? -1 : 1));
    }
  });
  show(0);
  if (reduced()) setPaused(true); // with reduced motion you tap on yourself
  el.tabIndex = -1;
  el.focus({ preventScroll: true });
}
