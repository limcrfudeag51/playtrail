// "Your year": the year as a full-screen story of slides, ending in a picture to share.
import { html, raw, api, fmtNum, plural, sleeve, avatar, announce, toast } from './lib.js';
import { appTag } from './apps.js';
import { shareCard } from './wrapcard.js';

const DUR = 6500; // ms per slide
const MONTH = (m) => new Date(2000, m, 1).toLocaleDateString('en-GB', { month: 'long' });
const DAY = (s) => new Date(s + 'T12:00').toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' });
const pct = (n, of) => (of ? Math.round((n / of) * 100) : 0);
const svg = (p) => raw(`<svg class="i" aria-hidden="true" viewBox="0 0 24 24">${p}</svg>`);
const I = { close: '<path d="m6 6 12 12M18 6 6 18"/>', prev: '<path d="m15 5-7 7 7 7"/>', next: '<path d="m9 5 7 7-7 7"/>', pause: '<path d="M8 5v14M16 5v14"/>', play: '<path d="m7 4.5 13 7.5-13 7.5z"/>' };

/** Morning person, night owl...: the part of the day with the most listens. */
export function persona(h) {
  const sum = (a, b) => h.slice(a, b).reduce((x, y) => x + y, 0);
  const parts = [['Night owl', sum(0, 5)], ['Early bird', sum(5, 12)], ['Afternoon listener', sum(12, 18)], ['Evening listener', sum(18, 24)]];
  return parts.reduce((a, b) => (b[1] > a[1] ? b : a))[0];
}
const WHY = { 'Night owl': 'You listen most between midnight and 5 am.', 'Early bird': 'You listen most before noon.', 'Afternoon listener': 'You listen most between noon and 6 pm.', 'Evening listener': 'You listen most after 6 pm.' };

const list = (items, kind) => html`<ol class="wr-list">${items.map((it, i) => html`<li style="--i:${i}"><span class="n num">${i + 1}</span>${kind === 'artist' ? avatar(it.id, it.title, it.image, 128) : sleeve(it.albumId || it.id, it.title, it.image, 128)}<span class="m"><b>${it.title}</b>${it.sub ? html`<small>${it.sub}</small>` : ''}</span><span class="c num">${fmtNum(it.count)}×</span></li>`)}</ol>`;
const hero = (it, kind) => html`<div class="wr-hero">${kind === 'artist' ? avatar(it.id, it.title, it.image, 600) : sleeve(it.albumId || it.id, it.title, it.image, 600)}</div>`;
const cols = (vals, label, hi) => { const top = Math.max(...vals, 1); return html`<div class="wr-cols" role="img" aria-label="${label}">${vals.map((v, i) => html`<span class="${i === hi ? 'hi' : ''}" style="--i:${i};height:${Math.max((v / top) * 100, 2)}%"></span>`)}</div>`; };

/** The slides, leaving out the ones without data. Each: background picture and body. */
function slides(d, w) {
  const S = [], add = (img, body, label) => S.push({ img, body, label });
  const [ar, tr, al] = [d.artists[0], d.tracks[0], d.albums[0]];
  const mins = Math.round(d.seconds / 60), days = d.seconds / 86400;
  const who = persona(w.hours), topApp = w.apps[0];
  add(al?.image, html`<p class="k">Playtrail</p><h2 class="big">Your ${d.year}</h2><p class="sub">A year of music, in a few taps.</p><p class="hint">Tap right for next, left for back</p>`, 'Intro');
  add(ar?.image, html`<p class="k">You listened to</p><h2 class="big num"><span data-to="${mins}">${fmtNum(mins)}</span></h2><p class="sub">minutes of music${days >= 1 ? html`. That is <b>${fmtNum(Math.floor(days))} ${Math.floor(days) === 1 ? 'day' : 'days'}</b> non-stop.` : '.'}</p><p class="fine">${plural(d.total, 'listen', 'listens')} on ${plural(d.activeDays, 'day', 'days')}</p>`, 'Listening time');
  if (ar) add(ar.image, html`<p class="k">Your artist of the year</p>${hero(ar, 'artist')}<h2 class="name">${ar.title}</h2><p class="sub">${plural(ar.count, 'play', 'plays')}, ${pct(ar.count, d.total)}% of everything you heard</p>`, 'Artist of the year');
  if (d.artists.length > 1) add(d.artists[1].image, html`<p class="k">Your top 5 artists</p>${list(d.artists, 'artist')}`, 'Top 5 artists');
  if (tr) add(tr.image, html`<p class="k">Your track of the year</p>${hero(tr, 'track')}<h2 class="name">${tr.title}</h2><p class="sub">${tr.sub}</p><p class="fine">${plural(tr.count, 'play', 'plays')}${w.topTrackMonth >= 0 ? `, mostly in ${MONTH(w.topTrackMonth)}` : ''}</p>`, 'Track of the year');
  if (d.tracks.length > 1) add(d.tracks[1].image, html`<p class="k">Your top 5 tracks</p>${list(d.tracks, 'track')}`, 'Top 5 tracks');
  if (al) add(al.image, html`<p class="k">Your album of the year</p>${hero(al, 'album')}<h2 class="name">${al.title}</h2><p class="sub">${al.sub}</p><p class="fine">${plural(al.count, 'play', 'plays')}</p>`, 'Album of the year');
  const best = d.months.indexOf(Math.max(...d.months)), peak = w.hours.indexOf(Math.max(...w.hours));
  add(tr?.image, html`<p class="k">Your rhythm</p><h2 class="name">You’re ${/^[aeiou]/i.test(who) ? 'an' : 'a'} ${who.toLowerCase()}</h2><p class="sub">${WHY[who]} Peak hour: ${peak}:00.</p>${cols(w.hours, 'Listens per hour of the day', peak)}<div class="wr-ax"><span>0:00</span><span>12:00</span><span>23:00</span></div><p class="fine">Busiest month: ${MONTH(best)} (${fmtNum(d.months[best])}×)</p>${cols(d.months, 'Listens per month', best)}<div class="wr-ax"><span>Jan</span><span>Jun</span><span>Dec</span></div>`, 'Rhythm');
  if (w.listenAge) {
    const then = w.listenAge - (d.year - w.ageYear), now = d.year === new Date().getFullYear() ? `is ${w.listenAge} now` : `was ${w.listenAge} in ${d.year}`;
    add(d.albums[1]?.image || al?.image, html`<p class="k">Your listening age</p><h2 class="big num"><span data-to="${w.listenAge}">${w.listenAge}</span></h2><p class="sub">On average, what you heard came out in ${w.ageYear}. Someone who was ${then} then ${now}.</p><p class="fine">Based on the release year of ${w.ageShare}% of what you heard</p>`, 'Listening age');
  } else if (d.year === new Date().getFullYear()) { // the release years are still being looked up
    add(d.albums[1]?.image || al?.image, html`<p class="k">Your listening age</p><h2 class="name">Still looking it up</h2><p class="sub">Playtrail is looking up the release years of your music. The year is known for ${w.ageShare || 0}% of what you heard this year.</p><p class="fine">Check back in a while</p>`, 'Listening age');
  }
  if (topApp) {
    const all = w.apps.reduce((a, b) => a + b.count, 0);
    add(al?.image, html`<p class="k">Where you listened</p><h2 class="name">Mostly on ${topApp.name}</h2><ul class="wr-apps">${w.apps.slice(0, 5).map((a, i) => html`<li style="--i:${i}"><span class="l">${appTag(a.name, 'both')}</span><span class="pc num">${pct(a.count, all)}%</span><span class="bar" style="--w:${pct(a.count, all)}%"></span></li>`)}</ul>`, 'Apps');
  }
  const sum = d.summer?.[0];
  if (sum) add(sum.image, html`<p class="k">Your summer hit</p>${hero(sum, 'track')}<h2 class="name">${sum.title}</h2><p class="sub">${sum.sub}</p><p class="fine">${plural(sum.count, 'play', 'plays')} in June, July and August</p>`, 'Summer hit');
  if (d.discoveries?.length) add(d.discoveries[0].image, html`<p class="k">Newly discovered</p><h2 class="big num">${fmtNum(d.discoveryCount)}</h2><p class="sub">${d.discoveryCount === 1 ? 'new artist' : 'new artists'} this year. These stuck with you:</p>${list(d.discoveries.slice(0, 3), 'artist')}`, 'Discoveries');
  const rec = [];
  if (w.longestStreak > 1) rec.push(html`<li><b class="num">${w.longestStreak}</b><span>days of music in a row</span></li>`);
  if (w.busiestCount) rec.push(html`<li><b class="num">${fmtNum(w.busiestCount)}</b><span>tracks on your busiest day: ${DAY(w.busiestDay)}</span></li>`);
  if (w.repeat) rec.push(html`<li><b class="num">${w.repeatCount}×</b><span>${w.repeat.title} by ${w.repeat.sub} in one day (${DAY(w.repeatDay)})</span></li>`);
  if (rec.length) add(w.repeat?.image || ar?.image, html`<p class="k">Your records</p><ul class="wr-rec">${rec}</ul>`, 'Records');
  const alt = `Your ${d.year}. Top artists: ${d.artists.map((a) => a.title).join(', ')}. Top tracks: ${d.tracks.map((t) => t.title).join(', ')}. ${fmtNum(mins)} minutes listened.${w.listenAge ? ` Listening age: ${w.listenAge}.` : ''} Type: ${who}.`;
  add(ar?.image, html`<img class="wr-card" alt="${alt}">
    <div class="wr-act"><button class="btn" type="button" data-wr="share">Share your year</button><button class="btn ghost" type="button" data-wr="again">Again</button></div>`, 'Summary');
  return S;
}

const reduced = () => matchMedia('(prefers-reduced-motion:reduce)').matches;
function countUp(el) {
  const to = Number(el.dataset.to); if (reduced() || !to) return;
  const t0 = performance.now(), step = (t) => { const p = Math.min((t - t0) / 1400, 1); el.textContent = fmtNum(Math.round(to * (1 - (1 - p) ** 3))); if (p < 1) requestAnimationFrame(step); };
  requestAnimationFrame(step);
}

/** Opens the story for year y. */
export async function openWrap(y) {
  if (document.querySelector('.wr')) return;
  let css = Promise.resolve();
  if (!document.querySelector('link[href="/wrapped.css"]')) { const l = Object.assign(document.createElement('link'), { rel: 'stylesheet', href: '/wrapped.css' }); css = new Promise((r) => { l.onload = l.onerror = r; }); document.head.append(l); }
  const [d, w] = await Promise.all([api('year?y=' + y), api('wrapped?y=' + y), css]); // never shown without its styling
  if (!d.total) { toast(`Nothing played in ${y} yet`); return; }
  const S = slides(d, w), back = document.activeElement, app = document.querySelector('#app');
  const el = document.createElement('div');
  el.className = 'wr'; el.setAttribute('role', 'dialog'); el.setAttribute('aria-modal', 'true'); el.setAttribute('aria-label', `Your year ${d.year}`);
  el.innerHTML = html`<button class="wr-nav prev" type="button" data-wr="prev" aria-label="Previous">${svg(I.prev)}</button><div class="wr-frame"><div class="wr-bg"><img alt=""><img alt=""></div><div class="wr-top"><div class="wr-bars">${S.map(() => html`<span><i></i></span>`)}</div>
    <button class="wr-ib" type="button" data-wr="pause" aria-label="Pause">${svg(I.pause)}</button><button class="wr-ib" type="button" data-wr="close" aria-label="Close your year">${svg(I.close)}</button></div>
    <section class="wr-stage" aria-live="polite"></section></div><button class="wr-nav next" type="button" data-wr="next" aria-label="Next">${svg(I.next)}</button>`.__raw;
  document.body.append(el); app.inert = true; document.documentElement.classList.add('wr-on');
  const stage = el.querySelector('.wr-stage'), bgs = [...el.querySelectorAll('.wr-bg img')], fills = [...el.querySelectorAll('.wr-bars i')], pauseBtn = el.querySelector('[data-wr=pause]');
  let i = 0, t = 0, last = 0, paused = false, held = false, raf = 0, cur = 0, closing = false;
  const prevBtn = el.querySelector('[data-wr=prev]'), nextBtn = el.querySelector('[data-wr=next]'), frame = el.querySelector('.wr-frame');
  /** Two pictures take turns, so the background cross-fades instead of switching at once. */
  const setBg = (src) => {
    const old = bgs[cur];
    if ((old.getAttribute('src') || '') === src) return;
    const nx = bgs[cur ^= 1];
    if (!src) { nx.removeAttribute('src'); nx.classList.remove('on'); old.classList.remove('on'); return; }
    nx.classList.remove('on');
    nx.onload = () => { if (bgs[cur] === nx) { nx.classList.add('on'); old.classList.remove('on'); } };
    if (nx.getAttribute('src') === src && nx.complete) nx.onload(); else nx.src = src;
  };
  const card = new Promise((r) => setTimeout(r, 600)).then(() => shareCard(d, w, persona(w.hours))); // drawing is heavy, so after the opening animation; ready before the last slide, so sharing starts straight from the tap
  card.catch(() => {});
  const setPaused = (p) => { paused = p; pauseBtn.innerHTML = svg(p ? I.play : I.pause).__raw; pauseBtn.setAttribute('aria-label', p ? 'Resume' : 'Pause'); run(); };
  const show = (n) => {
    i = Math.max(0, Math.min(S.length - 1, n)); t = 0;
    fills.forEach((f, k) => f.style.setProperty('--p', k < i ? 1 : 0));
    const s = S[i], src = s.img ? `/img/${encodeURIComponent(s.img)}/600` : '';
    setBg(src); prevBtn.disabled = i === 0; nextBtn.disabled = i === S.length - 1;
    stage.innerHTML = `<div class="wr-slide">${s.body.__raw}</div>`;
    stage.setAttribute('aria-label', `${i + 1} of ${S.length}: ${s.label}`);
    stage.querySelectorAll('[data-to]').forEach(countUp);
    if (i === S.length - 1) { setPaused(true); fills[i].style.setProperty('--p', 1); card.then((c) => { const im = stage.querySelector('.wr-card'); if (im) im.src = c.url; }, () => {}); stage.querySelector('[data-wr=share]')?.focus(); }
    run();
  };
  const tick = (now) => {
    raf = 0;
    if (!runs()) return;
    if (last) t += Math.min(now - last, 100);
    last = now; fills[i].style.setProperty('--p', Math.min(t / DUR, 1));
    if (t >= DUR) show(i + 1);
    if (!raf && runs()) raf = requestAnimationFrame(tick);
  };
  const runs = () => !closing && !paused && !held && i < S.length - 1;
  /** Starts the clock; it stops by itself when paused, held or on the last slide. */
  function run() { if (!raf && runs()) { last = 0; raf = requestAnimationFrame(tick); } }
  const close = () => {
    if (closing) return; closing = true;
    cancelAnimationFrame(raf); card.then((c) => URL.revokeObjectURL(c.url), () => {}); removeEventListener('keydown', key, true);
    const done = () => { el.remove(); app.inert = false; document.documentElement.classList.remove('wr-on'); back?.focus?.({ preventScroll: true }); };
    if (reduced()) done(); else el.animate([{ opacity: 1 }, { opacity: 0, transform: 'scale(.97)' }], { duration: 220, easing: 'cubic-bezier(.4,0,1,1)' }).finished.then(done, done);
  };
  const go = (n) => { if (n < 0 || n >= S.length || n === i) return; if (i === S.length - 1) setPaused(false); show(n); }; // at either end nothing replays
  const key = (e) => {
    if (e.key === 'Escape') { e.preventDefault(); close(); } else if (e.key === 'ArrowRight') go(i + 1); else if (e.key === 'ArrowLeft') go(i - 1);
    else if (e.key === 'Tab') { // keep focus inside the story
      const f = [...el.querySelectorAll('button')].filter((b) => b.offsetParent), a = f.indexOf(document.activeElement);
      e.preventDefault(); f[(a + (e.shiftKey ? -1 : 1) + f.length) % f.length].focus();
    } else return;
    e.stopPropagation();
  };
  addEventListener('keydown', key, true);
  el.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-wr]'); if (!b) return;
    const a = b.dataset.wr;
    if (a === 'close') close(); else if (a === 'pause') { if (paused && i === S.length - 1) go(0); else setPaused(!paused); } // play on the last slide starts over
    else if (a === 'again') go(0); else if (a === 'prev') go(i - 1); else if (a === 'next') go(i + 1);
    else if (a === 'share') { b.disabled = true; try { announce(await (await card).share()); } catch { announce('Sharing failed'); } finally { b.disabled = false; } }
  });
  // tap left/right to step, hold to pause, swipe down to close
  let down = null;
  stage.addEventListener('pointerdown', (e) => { if (e.target.closest('button, a')) return; down = { x: e.clientX, y: e.clientY, t: performance.now() }; held = true; });
  const settle = () => { if (!closing && frame.style.transform) { frame.animate([{ transform: frame.style.transform, opacity: frame.style.opacity }, { transform: 'none', opacity: 1 }], { duration: 250, easing: 'cubic-bezier(.2,.8,.2,1)' }); frame.style.transform = frame.style.opacity = ''; } };
  stage.addEventListener('pointermove', (e) => { // swiping down: the story follows the finger
    if (!down || reduced()) return;
    const dy = e.clientY - down.y;
    if (dy > 10 && dy > Math.abs(e.clientX - down.x)) { frame.style.transform = `translateY(${dy * 0.6}px) scale(${1 - Math.min(dy / 2000, 0.06)})`; frame.style.opacity = String(1 - Math.min(dy / 600, 0.4)); }
  });
  stage.addEventListener('pointercancel', () => { down = null; held = false; run(); settle(); });
  stage.addEventListener('pointerup', (e) => {
    held = false; run(); if (!down) return;
    const dx = e.clientX - down.x, dy = e.clientY - down.y, quick = performance.now() - down.t < 300; down = null;
    if (dy > 90 && Math.abs(dy) > Math.abs(dx)) { close(); return; }
    settle();
    if (Math.abs(dx) > 50) go(i + (dx < 0 ? 1 : -1));
    else if (quick) { const r = stage.getBoundingClientRect(); go(i + (e.clientX < r.left + r.width / 3 ? -1 : 1)); }
  });
  show(0); if (reduced()) setPaused(true); // with reduced motion you tap on yourself
  el.querySelector('[data-wr=close]').focus({ preventScroll: true });
}
