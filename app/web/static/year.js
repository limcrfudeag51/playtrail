import { html, raw, get, warm, fmtNum, plural, fmtDate, sleeve, avatar, imgTag, hours, AuthError } from './lib.js';
import { seg, bounce } from './seg.js';
import { spring, still } from './spring.js';
import { appTag, mergeApps } from './apps.js';
import { tr, LOC, WEEK } from './i18n.js';
import { editionOf } from './wrapedition.js';
import { $, MONTHS, ic, state, empty, by, topList, albumRail, heatLevel, heatmap, filterMenu, bindFilterMenu } from './ui.js';
import { heart } from './loved.js';

/** The Rewind button in the look of its year: the logo, and for an edition from 2026 on the wave on hover. */
const rewindInner = (ed) => html`${raw(REWIND_LOGO)}${ed === 'classic' ? '' : html`<span class="ywave" aria-hidden="true"></span>`}`;
/** Home: the same button as on the Year overview, it leads there. */
export function wrapCta(y, { href } = {}) {
  const ed = editionOf(y);
  return html`<a class="yplay ycta" href="${href}" data-edition="${ed}" aria-label="${tr('Playtrail Rewind {y}', { y })}">${rewindInner(ed)}</a>`;
}

/** The banner's background: one soft line that rises and falls with the year, no axis and no numbers.
 *  Through every month as a smooth curve (Catmull-Rom), with a glow that fades down under it. */
function trail(months) {
  const lo = Math.min(...months), span = Math.max(...months) - lo || 1, W = 1200, H = 300; // the year's own range: a calm year still moves
  const p = months.map((n, i) => [i / Math.max(months.length - 1, 1) * W, H - 40 - (n - lo) / span * (H - 110)]);
  let d = `M${p[0][0]},${p[0][1].toFixed(1)}`;
  for (let i = 0; i < p.length - 1; i++) {
    const [a, b, c, e] = [p[i - 1] || p[i], p[i], p[i + 1], p[i + 2] || p[i + 1]];
    d += `C${(b[0] + (c[0] - a[0]) / 6).toFixed(1)},${(b[1] + (c[1] - a[1]) / 6).toFixed(1)} ${(c[0] - (e[0] - b[0]) / 6).toFixed(1)},${(c[1] - (e[1] - b[1]) / 6).toFixed(1)} ${c[0]},${c[1].toFixed(1)}`;
  }
  return html`<svg class="ytrail" aria-hidden="true" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
    <defs><linearGradient id="ytrail-l" x1="0" x2="1"><stop offset="0"/><stop offset=".55"/><stop offset="1"/></linearGradient>
    <linearGradient id="ytrail-f" x1="0" x2="0" y1="0" y2="1"><stop offset="0"/><stop offset="1"/></linearGradient></defs>
    <path class="ytf" d="${d}L${W},${H}L0,${H}Z" fill="url(#ytrail-f)"/>
    <path class="ytl" d="${d}" fill="none" stroke="url(#ytrail-l)" pathLength="1" vector-effect="non-scaling-stroke"/></svg>`;
}

/* ---- the small drawings on the records: each one shows the very days, months or plays its number counts ---- */
/** Bars with one that stands out, each with its name in it and, where there is room, its number. */
const rbars = (counts, hi, name, number = false) => { const max = Math.max(...counts, 1); return html`<span class="rbars">${counts.map((n, i) => html`<i class="${i === hi ? 'hi' : ''}" style="height:${Math.max(4, Math.round(100 * n / max))}%"><em>${number && n ? html`<b>${fmtNum(n)}</b>` : ''}${name(i)}</em></i>`)}</span>`; };
/** One square per day, brighter when more was played, over the full width and as tall as a third of it. The first row may start late, like a calendar. */
function rstreak(days, dates) {
  const n = days.length, max = Math.max(...days, 1), least = Math.max(8, Math.ceil(Math.sqrt(n * 3)));
  const cols = n < 8 ? 8 : [0, 1, 2, 3, 4].map((i) => least + i).sort((a, b) => Math.ceil(n / a) * a - Math.ceil(n / b) * b || a - b)[0]; // the fullest first row
  const rows = Math.ceil(n / cols), late = rows > 1 ? rows * cols - n : 0;
  return raw(`<svg viewBox="0 0 ${cols * 10 - 1} ${rows * 10 - 1}">${days.map((v, i) => { const x = (i + late) % cols * 10, y = Math.floor((i + late) / cols) * 10, o = .35 + .65 * v / max; return `<rect x="${x}" y="${y}" width="9" height="9" rx="2.2" opacity="${o.toFixed(2)}"/>${cols < 17 ? `<text class="${o < .72 ? 'dim' : ''}" x="${x + 4.5}" y="${y + 5.7}">${dates(i)}</text>` : ''}`; }).join('')}</svg>`);
}
/** One ring per time it was played. */
const rrings = (n) => raw(`<svg class="rrings" viewBox="0 0 100 100"><circle cx="50" cy="50" r="5"/>${Array.from({ length: Math.min(n, 9) }, (_, i) => `<circle class="ln" cx="50" cy="50" r="${(12 + i * 36 / Math.max(Math.min(n, 9) - 1, 1)).toFixed(1)}" opacity="${(1 - i * .75 / Math.min(n, 9)).toFixed(2)}"/>`).join('')}</svg>`);
/** Tally marks, as you would keep count on paper. */
function rtally(n, wide) {
  const groups = Math.ceil(n / 5), per = wide ? 8 : groups > 8 ? 5 : Math.max(2, Math.ceil(groups / 2)), w = Math.min(groups, per) * 30 - 6, h = Math.ceil(groups / per) * 28 - 4;
  return n > 80 ? '' : raw(`<svg class="rtally" viewBox="-2 -2 ${w + 4} ${h + 4}" preserveAspectRatio="xMinYMax meet">${Array.from({ length: n }, (_, i) => { const g = Math.floor(i / 5), x = g % per * 30, y = Math.floor(g / per) * 28, k = i % 5; return `<path d="${k < 4 ? `M${x + 3 + k * 6},${y}v24` : `M${x - 1},${y + 19}L${x + 25},${y + 5}`}"/>`; }).join('')}</svg>`);
}
const rversus = (rows) => { const max = Math.max(...rows.map((r) => r[1])); return html`<span class="rvs">${rows.map(([y, n]) => html`<span><u style="width:${Math.round(100 * n / max)}%"></u><em>${y}</em><em>${fmtNum(n)}×</em></span>`)}</span>`; };
/** The apps with their part of the year: five at most, the small ones together as the last. */
function appParts(apps) {
  const sum = apps.reduce((t, a) => t + a.count, 0), shown = apps.slice(0, apps.length > 5 ? 4 : 5), rest = sum - shown.reduce((t, a) => t + a.count, 0);
  return [...shown.map((a) => [appTag(a.name, 'both'), a.count / sum, appTag(a.name, 'icon')]), ...(rest ? [[tr('Other'), rest / sum]] : [])];
}
const rshare = (parts) => html`<span class="rshare">${parts.map(([, p, logo]) => html`<i style="flex-grow:${p.toFixed(3)}">${logo || ''}<em>${Math.round(100 * p)}%</em></i>`)}</span>`;
/** The same parts with their names, behind a click on the tile. */
const rsplit = (parts) => html`<ul class="rsplit">${parts.map(([name, p]) => html`<li><span>${name}</span><i aria-hidden="true"><u style="width:${(100 * p).toFixed(1)}%"></u></i><b>${p < .005 ? '<1' : Math.round(100 * p)}%</b></li>`)}</ul>`;
/** Where a year of release stands between the fifties and now. */
const rline = (y, now) => { const from = Math.min(1950, y); return raw(`<span class="rline">${from}<i><u style="left:${Math.round(100 * (y - from) / Math.max(now - from, 1))}%"></u></i>${now}</span>`); };

/** The number in a value big, the words and signs around it small: 40 days, 16 June, 27×. */
const bigNumber = (v) => html`${String(v).split(/([+\-−]?\d(?:[\u00a0\u202f]?[\d.,])*)/).filter((x) => x.trim()).map((x, i) => /\d/.test(x) ? x : html`<em class="${!/\p{L}/u.test(x) ? 'sign' : i ? '' : 'pre'}">${x.trim()}</em>`)}`;
/** How many of the four columns each tile of a run takes, so that every row is full. */
const spans = (n) => n > 4 ? [2, 1, 1, ...spans(n - 3)] : [[], [4], [2, 2], [2, 1, 1], [1, 1, 1, 1]][n];

function records(d, w, prev) {
  const best = peak(d.months), apps = mergeApps(w?.apps || []), app = apps[0], parts = appParts(apps);
  // go: where a click leads, an address, { month } or { to } for a part of this page; its hit area is the whole tile
  const link = (go, label, value) => {
    const name = `${label}: ${value.__raw ? app.name : value}`;
    if (!value.__raw && /\d/.test(value)) value = bigNumber(value);
    return !go ? value : typeof go === 'string' ? html`<a class="rgo" href="${go}" aria-label="${name}">${value}</a>` : html`<button class="rgo" type="button" ${raw(go.list ? 'data-split aria-expanded="false"' : go.to ? `data-to="${go.to}"` : `data-month="${go.month}"`)} aria-label="${name}">${value}</button>`;
  };
  const tile = (label, value, sub, icon, art, go = null) => (cls) => html`<div class="r-${icon} ${cls}"><dt>${ic(icon)}${label}${go ? html`<span class="rarrow">${ic(go.to || go.list ? 'down' : 'next')}</span>` : ''}</dt><dd><b class="${/\d/.test(value.__raw ? '' : value) ? 'big' : ''}">${link(go, label, value)}</b><small>${sub}</small><span class="rart" aria-hidden="true">${art}</span>${go?.list || ''}</dd></div>`;
  const at = (date) => new Date(date + 'T12:00'), nth = (date) => Math.round((at(date) - new Date(d.year, 0, 1, 12)) / 864e5); // day of the year, from 0
  const dayMonth = new Intl.DateTimeFormat(LOC, { day: 'numeric', month: 'long' });
  const dayAt = (n) => new Date(d.year, 0, 1 + n).getDate();
  const age = w?.ageYear && w.ageShare >= 50;
  const growth = prev ? Math.round((d.total-prev) * 100 / prev) : 0;
  const from = w?.busiestCount ? Math.max(0, Math.min(nth(w.busiestDay) - 7, w.calendar.length - 15)) : 0;
  // the longest streak leads: two rows tall, with the peak month and two small ones beside it; the rest goes under them
  const lead = w?.longestStreak && tile(tr('Longest streak'), plural(w.longestStreak,'day','days'), dayMonth.formatRange(at(w.streakStart), at(w.streakEnd)), 'flame', rstreak(w.calendar.slice(nth(w.streakStart), nth(w.streakEnd) + 1), (i) => dayAt(nth(w.streakStart) + i)), '/history/' + w.streakStart);
  const month = tile(tr('Peak month'), capital(monthName(best)), fmtNum(d.months[best]) + '×', 'trophy', rbars(d.months, best, (i) => MONTHS[i], true), { month: best });
  const beside = [
    w?.busiestCount && tile(tr('Busiest day'), dayMonth.format(at(w.busiestDay)), fmtNum(w.busiestCount) + '×', 'annual', rbars(w.calendar.slice(from, from + 15), nth(w.busiestDay) - from, (i) => dayAt(from + i)), '/history/' + w.busiestDay),
    w?.repeat && w.repeatCount > 1 && tile(tr('On repeat'), w.repeatCount + '×', html`<span class="rt">${w.repeat.title}</span>${w.repeatDay ? html`<span>${dayMonth.format(at(w.repeatDay))}</span>` : ''}`, 'refresh', rrings(w.repeatCount), '/album/' + w.repeat.albumId),
  ].filter(Boolean);
  const under = [
    app && tile(tr('Favourite app'), appTag(app.name, 'both'), fmtNum(app.count) + '×', 'plug', rshare(parts), parts.length > 1 ? { list: rsplit(parts) } : null),
    prev && tile(capital(tr('compared to {y}',{y:d.year-1})), (growth>0?'+':'') + growth + '%', (d.total > prev ? '+' : '') + fmtNum(d.total - prev) + '×', 'chart', rversus([[d.year - 1, prev], [d.year, d.total]]), '/year/' + (d.year - 1)),
    tile(capital(tr('per active day')), fmtNum(Math.round(d.total / d.activeDays)) + '×', plural(d.activeDays, 'active day', 'active days'), 'ear', rtally(Math.round(d.total / d.activeDays), !prev && !age), d.days?.length ? { to: '.yheat' } : null),
    age && tile(capital(tr('average release year')), w.ageYear, '', 'disc', rline(w.ageYear, d.year)),
  ].filter(Boolean);
  const run = (tiles) => tiles.map((t, i) => t('w' + spans(tiles.length)[i]));
  return html`<dl class="yrecords">${lead
    ? [lead('w2 rlead'), month(beside.length ? 'w2' : 'w2 tall'), ...beside.map((t) => t(beside.length > 1 ? 'w1' : 'w2')), ...run(under)]
    : run([month, ...beside, ...under])}</dl>`;
}

function yearNav(d, onYear) {
  $('#view').querySelector('[data-year]')?.parentElement.addEventListener('click', (e) => {
    const b = e.target.closest('[data-year]'); if (!b || Number(b.dataset.year) === d.year) return;
    e.stopPropagation();
    onYear(Number(b.dataset.year), d.year);
  });
}

/** The Rewind and last year are extras: the page works without them, but a lost login still goes to the login screen. */
const soft = (e) => { if (e instanceof AuthError) throw e; return null; };

const monthName = m => new Date(2000, m, 1).toLocaleDateString(LOC, { month: 'long' });
const capital = text => text[0].toLocaleUpperCase(LOC) + text.slice(1);
const peak = counts => counts.indexOf(Math.max(...counts));

function calendar(year, month, days) {
  const offset = (new Date(year, month, 1).getDay() + (WEEK === 'sun' ? 0 : 6)) % 7;
  const labels = Array.from({ length: 7 }, (_, i) => new Date(2023, 0, (WEEK === 'sun' ? 1 : 2) + i).toLocaleDateString(LOC, { weekday: 'short' }).replace('.', ''));
  const best = peak(days);
  const local = i => new Date(year, month, i + 1).toLocaleDateString(LOC, { day: 'numeric', month: 'long' });
  return html`<section class="ycal"><h2>${tr('Listening days')}</h2>
    <div class="ydays" style="--start:${offset + 1}">${labels.map(l => html`<span>${l}</span>`)}
      ${days.map((n, i) => {
        const iso = [year, String(month + 1).padStart(2, '0'), String(i + 1).padStart(2, '0')].join('-');
        const label = local(i) + ' · ' + plural(n, 'listen', 'listens');
        return n ? html`<a href="/history/${iso}" data-tip="${label}" aria-label="${label}" data-level="${heatLevel(n, days[best])}"></a>` : html`<i data-tip="${label}"></i>`;
      })}
    </div><p class="muted">${tr('Busiest day')} · ${local(best)} · <b>${fmtNum(days[best])}×</b></p></section>`;
}

/** The poster with the top artists next to it, the albums, and the tracks with `side` next to them: a month and the whole year look the same.
 *  `months` is only there for the year and comes right under the poster. */
function story(z, small, lead, share, side, months = '') {
  const artist = z.artists[0];
  if (!artist) return empty('ear','Nothing in this period yet','As soon as you listen to something, it shows up here.');
  const heading = (kind, list) => tr(kind, { n: list.length });
  return html`<div class="ymain">
    <a class="yposter" href="/artist/${artist.id}">
      ${avatar(artist.id, artist.title, artist.image, 640)}
      <div><small>${small}</small>
      <h2>${lead}<span>${artist.title}</span></h2>
      <p>${plural(artist.count, 'listen', 'listens')} · ${share(artist.count)}</p></div>
    </a>
    <section><h2>${heading('Top {n} artists', z.artists)}</h2>${topList(z.artists,'artist')}</section>
  </div>
  ${months}
  ${z.albums.length ? html`<h2>${heading('Top {n} albums',z.albums)}</h2>${albumRail(z.albums, true)}` : ''}
  <div class="ymain"><section><h2>${heading('Top {n} tracks',z.tracks)}</h2>${topList(z.tracks,'track')}</section>
    ${side}</div>`;
}

function monthStory(d, m, z) {
  const total = z.days.reduce((a,b) => a+b, 0);
  return story(z, html`${monthName(m)} · ${plural(total, 'listen', 'listens')}`, tr('{month} belonged to', { month: capital(monthName(m)) }),
    (n) => tr('{n}% of your month', { n: Math.round(100 * n / total) }), total ? calendar(d.year,m,z.days) : '');
}

/** Who every month belonged to; a click opens that month. Months in a row with the same artist share one wide poster,
 *  cut after six so the rows stay full. One month alone is no story yet. */
function monthPosters(d) {
  const runs = [];
  let n = 0;
  (d.monthArtists || []).forEach((a, i) => {
    if (!a) return;
    const run = runs.at(-1);
    if (n++ % 6 && run.a.id === a.id && run.months.at(-1).i === i - 1) run.months.push({ i, count: a.count });
    else runs.push({ a, months: [{ i, count: a.count }] });
  });
  const poster = ({ a, months }) => {
    const wide = months.length > 1, first = months[0].i;
    const inner = html`${avatar(a.id, a.title, a.image, 640)}<span class="ymot"><small>${capital(monthName(first))}${wide ? ' – ' + monthName(months.at(-1).i) : ''}</small><b>${a.title}</b><i>${fmtNum(months.reduce((t, m) => t + m.count, 0))}×</i></span>`;
    return wide ? html`<div class="ymo wide" style="--n:${months.length}">${inner}<span class="ymoglow" aria-hidden="true">${raw(imgTag(a.image, 128))}</span>${months.map((m) => html`<button type="button" data-month="${m.i}" aria-label="${capital(monthName(m.i))}: ${a.title}, ${fmtNum(m.count)}×"><span>${capital(MONTHS[m.i])}</span> ${fmtNum(m.count)}×</button>`)}</div>`
      : html`<button class="ymo" type="button" data-month="${first}">${inner}</button>`;
  };
  return n > 1 ? html`<section class="ymos"><h2>${tr('Your year, month by month')}</h2><div class="ymogrid">${runs.map(poster)}</div></section>` : '';
}
/** Every poster stands in its artist's own colour, dark enough for white text. */
function posterTones() {
  document.querySelectorAll('.ymo').forEach((el) => {
    const img = el.querySelector('.av img');
    const go = () => { try { const t = tone(img); if (t) el.style.setProperty('--mc', `oklch(.33 ${Math.min(t.c * 1.8, .1).toFixed(3)} ${Math.round(t.h)})`); } catch { /* no colour: the dark one stays */ } };
    if (img?.complete && img.naturalWidth) go(); else img?.addEventListener('load', go, { once: true });
  });
}

/** Every day of the year; days still to come keep their place, so the squares never change size. */
const yearHeat = (d) => d.days?.length ? html`<section class="yheat"><h2>${tr('Listening days')}</h2><div class="yheatx">${heatmap({ from: d.year + '-01-01', counts: d.days, ahead: (new Date(d.year, 1, 29).getDate() === 29 ? 366 : 365) - d.days.length })}</div></section>` : '';

/** The whole year: what it was about, its records and discoveries; only the charts are folded away. */
function yearStory(d, w, p) {
  const play = (x) => x ? html`<div class="row"><a class="rl" href="/album/${x.albumId}">${sleeve(x.albumId, x.title, x.image, 128)}<div class="meta"><div class="t">${x.title}</div><div class="s">${by(x)}</div></div><div class="r">${fmtDate(x.ts)}</div></a>${heart(x.trackId, x.loved)}</div>` : '';
  const summer = d.summer[0] ? html`<h2>${tr('Summer hit')}</h2>${topList(d.summer, 'track')}` : '';
  const ends = html`<h2>${tr('First and last listen')}</h2><div class="list">${play(d.firstPlay?.[0])}${d.lastPlay?.[0] && d.lastPlay[0].ts !== d.firstPlay?.[0]?.ts ? play(d.lastPlay[0]) : ''}</div>`;
  const found = d.discoveries.length && d.years.at(-1) !== d.year; // in the first year with listens every artist is new: the top five again
  return html`${story(d, tr('Artist of the year'), tr('{year} belonged to', { year: d.year }), (n) => tr('{p}% of everything you heard', { p: Math.round(100 * n / d.total) }),
    found ? html`<section><h2>${tr('Discovered in {y}', { y: d.year })}</h2><p class="sub muted small">${plural(d.discoveryCount, 'new artist', 'new artists')}</p>${topList(d.discoveries, 'artist')}</section>` : html`<section>${summer}${ends}</section>`, monthPosters(d))}
    <div class="yfoot"><h2>${tr('Records of {y}',{y:d.year})}</h2>
    ${records(d,w,d.prevSoFar ?? p?.total)}
    ${found ? html`<div class="ymain">${summer ? html`<section>${summer}</section>` : ''}<section>${ends}</section></div>` : ''}
    </div>
    ${yearHeat(d)}`;
}

/** The Playtrail Rewind logo (icons/rewind.svg), inline so its letters take the theme's text colour. */
const REWIND_LOGO = '<svg class="yrw" aria-hidden="true" viewBox="0 0 859 102"><defs><linearGradient id="yrw-trail" x1="0%" y1="0%" x2="100%" y2="15%"><stop stop-color="#e61942"/><stop offset="1" stop-color="#ff5c7c"/></linearGradient></defs><g transform="translate(1 1) scale(.5)"><path d="M140 22L19 92L103 141C121 151 140 141 140 120V113C140 96 148 87 163 79L261 22V162L201 127" fill="none" stroke="url(#yrw-trail)" stroke-width="33" stroke-linecap="round" stroke-linejoin="round"/></g><g transform="translate(1 4)"><path transform="translate(155.7 74) scale(.1)" fill="currentColor" d="M146.16 -194.67V-311.83H278.17Q346.33 -311.83 380.5 -338.75Q414.67 -365.67 414.67 -427.33Q414.67 -485.67 383.33 -514.25Q352.0 -542.83 288.17 -542.83H146.16V-660.0H297.67Q354.33 -660.0 402.75 -646.42Q451.17 -632.83 487.17 -604.17Q523.17 -575.5 543.25 -532.08Q563.33 -488.67 563.33 -428.17Q563.33 -351.5 528.83 -299.42Q494.33 -247.33 428.25 -221.0Q362.17 -194.67 265.17 -194.67ZM43.0 0.0V-660.0H187.5V0.0ZM587.67 0.0V-695.0H732.0V0.0ZM916.5 13.83Q876.33 13.83 840.75 -0.33Q805.17 -14.5 782.75 -45.92Q760.33 -77.33 760.33 -129.5Q760.33 -177.5 778.83 -207.58Q797.33 -237.67 828.92 -256.08Q860.5 -274.5 898.83 -284.17Q937.17 -293.83 976.0 -300.83Q1029.17 -310.67 1055.5 -316.58Q1081.83 -322.5 1091.08 -330.75Q1100.33 -339.0 1100.33 -353.67Q1100.33 -387.67 1076.08 -405.5Q1051.83 -423.33 1013.5 -423.33Q989.67 -423.33 966.0 -414.5Q942.33 -405.67 926.92 -383.92Q911.5 -362.17 911.5 -323.0L782.33 -333.5Q781.83 -393.67 802.58 -433.58Q823.33 -473.5 858.42 -496.42Q893.5 -519.33 935.17 -529.17Q976.83 -539.0 1018.17 -539.0Q1092.17 -539.0 1141.75 -511.33Q1191.33 -483.67 1216.25 -430.75Q1241.17 -377.83 1241.17 -301.17V-206.17Q1241.33 -172.0 1241.42 -137.33Q1241.5 -102.67 1241.58 -68.42Q1241.67 -34.17 1241.67 0.0H1115.33Q1116.17 -38.33 1116.83 -76.92Q1117.5 -115.5 1118.17 -158.17H1111.67Q1106.83 -110.83 1080.92 -71.75Q1055.0 -32.67 1013.08 -9.42Q971.17 13.83 916.5 13.83ZM973.0 -93.5Q993.5 -93.5 1015.58 -101.58Q1037.67 -109.67 1056.83 -127.17Q1076.0 -144.67 1088.0 -173.42Q1100.0 -202.17 1100.33 -242.67L1100.5 -266.33L1127.33 -270.67Q1118.5 -257.0 1098.42 -248.92Q1078.33 -240.83 1053.08 -236.25Q1027.83 -231.67 1002.08 -226.92Q976.33 -222.17 954.33 -213.83Q932.33 -205.5 918.66 -191.33Q905.0 -177.17 905.0 -152.33Q905.0 -124.17 924.25 -108.83Q943.5 -93.5 973.0 -93.5ZM1468.33 154.5Q1436.33 154.5 1400.08 148.67Q1363.83 142.83 1329.0 130.17Q1294.17 117.5 1265.17 98.0L1303.83 -43.0Q1337.83 -8.0 1381.42 6.34Q1425.0 20.67 1462.0 20.67Q1515.0 20.67 1549.33 -1.08Q1583.67 -22.83 1600.25 -63.08Q1616.83 -103.33 1616.83 -158.83L1619.33 -258.0H1610.5Q1607.17 -185.67 1585.42 -140.17Q1563.67 -94.67 1527.83 -73.5Q1492.0 -52.33 1445.67 -52.33Q1388.0 -52.33 1350.58 -81.67Q1313.17 -111.0 1294.5 -168.5Q1275.83 -226.0 1275.83 -310.17V-525.0H1419.33V-346.0Q1419.33 -259.0 1439.25 -218.58Q1459.17 -178.16 1502.33 -178.16Q1525.33 -178.16 1543.5 -189.75Q1561.67 -201.33 1573.83 -225.0Q1586.0 -248.67 1592.25 -284.33Q1598.5 -320.0 1598.5 -367.17V-525.0H1742.0V-154.0Q1742.0 -105.33 1732.5 -59.67Q1723.0 -14.0 1702.83 24.75Q1682.67 63.5 1650.75 92.75Q1618.83 122.0 1573.58 138.25Q1528.33 154.5 1468.33 154.5ZM1987.0 11.33Q1899.83 11.33 1856.5 -34.08Q1813.17 -79.5 1813.17 -173.5V-411.33H1753.5V-504.83H1762.33Q1817.33 -511.5 1840.58 -541.0Q1863.83 -570.5 1869.0 -630.0L1870.17 -643.5H1955.83V-525.0H2080.67V-408.0H1955.83V-186.0Q1955.83 -147.67 1974.25 -131.0Q1992.66 -114.33 2020.83 -114.33Q2035.67 -114.33 2051.58 -118.67Q2067.5 -123.0 2080.67 -131.0V-3.17Q2052.0 5.5 2028.92 8.42Q2005.83 11.33 1987.0 11.33ZM2113.67 0.0V-276.5L2113.33 -525.0H2239.5L2235.83 -307.5H2244.16Q2250.16 -392.33 2268.08 -442.58Q2286.0 -492.83 2313.67 -514.83Q2341.33 -536.83 2376.17 -536.83Q2393.33 -536.83 2411.92 -532.25Q2430.5 -527.67 2448.67 -517.67L2441.17 -358.5Q2420.67 -370.17 2401.0 -375.75Q2381.33 -381.34 2363.67 -381.34Q2329.67 -381.34 2305.92 -360.33Q2282.17 -339.33 2269.66 -298.67Q2257.16 -258.0 2257.16 -199.83V0.0ZM2606.5 13.83Q2566.33 13.83 2530.75 -0.33Q2495.17 -14.5 2472.75 -45.92Q2450.33 -77.33 2450.33 -129.5Q2450.33 -177.5 2468.83 -207.58Q2487.33 -237.67 2518.92 -256.08Q2550.5 -274.5 2588.83 -284.17Q2627.17 -293.83 2666.0 -300.83Q2719.17 -310.67 2745.5 -316.58Q2771.83 -322.5 2781.08 -330.75Q2790.33 -339.0 2790.33 -353.67Q2790.33 -387.67 2766.08 -405.5Q2741.83 -423.33 2703.5 -423.33Q2679.67 -423.33 2656.0 -414.5Q2632.33 -405.67 2616.92 -383.92Q2601.5 -362.17 2601.5 -323.0L2472.33 -333.5Q2471.83 -393.67 2492.58 -433.58Q2513.33 -473.5 2548.42 -496.42Q2583.5 -519.33 2625.17 -529.17Q2666.83 -539.0 2708.17 -539.0Q2782.17 -539.0 2831.75 -511.33Q2881.33 -483.67 2906.25 -430.75Q2931.17 -377.83 2931.17 -301.17V-206.17Q2931.33 -172.0 2931.42 -137.33Q2931.5 -102.67 2931.58 -68.42Q2931.67 -34.17 2931.67 0.0H2805.33Q2806.17 -38.33 2806.83 -76.92Q2807.5 -115.5 2808.17 -158.17H2801.67Q2796.83 -110.83 2770.92 -71.75Q2745.0 -32.67 2703.08 -9.42Q2661.17 13.83 2606.5 13.83ZM2663.0 -93.5Q2683.5 -93.5 2705.58 -101.58Q2727.67 -109.67 2746.83 -127.17Q2766.0 -144.67 2778.0 -173.42Q2790.0 -202.17 2790.33 -242.67L2790.5 -266.33L2817.33 -270.67Q2808.5 -257.0 2788.42 -248.92Q2768.33 -240.83 2743.08 -236.25Q2717.83 -231.67 2692.08 -226.92Q2666.33 -222.17 2644.33 -213.83Q2622.33 -205.5 2608.66 -191.33Q2595.0 -177.17 2595.0 -152.33Q2595.0 -124.17 2614.25 -108.83Q2633.5 -93.5 2663.0 -93.5ZM2972.67 0.0V-525.0H3117.0V0.0ZM3044.0 -569.67Q3002.17 -569.67 2980.08 -587.5Q2958.0 -605.33 2958.0 -638.87Q2958.0 -673.31 2980.17 -690.99Q3002.34 -708.67 3043.97 -708.67Q3086.5 -708.67 3108.58 -690.58Q3130.66 -672.5 3130.66 -638.67Q3130.66 -605.98 3108.55 -587.82Q3086.43 -569.67 3044.0 -569.67ZM3164.67 0.0V-695.0H3309.0V0.0Z"/></g><g transform="translate(511 7.5) scale(.99 .95)"><g fill="currentColor" fill-rule="evenodd"><path transform="translate(0 0)" d="M0 74V4H34C51 4 61 12 61 27C61 37 56 44 47 47L64 74H43L29 50H18V74ZM18 18V36H32Q43 36 43 27Q43 18 32 18Z"/><path transform="translate(63 0)" d="M55 51H17C18 59 22 63 29 63Q37 63 39 57H55C52 69 43 76 28 76C11 76 0 65 0 48C0 31 11 20 28 20C46 20 56 32 55 51ZM17 41H38Q37 32 28 32Q19 32 17 41Z"/><path transform="translate(117 0)" d="M0 21H18L25 55L34 21H50L59 55L66 21H84L69 74H50L42 43L34 74H15Z"/><path transform="translate(203 0)" d="M0 21H17V74H0ZM-1 8C-1 -3 18 -3 18 8C18 19 -1 19 -1 8Z"/><path transform="translate(226 0)" d="M0 74V21H16V28Q22 20 33 20C46 20 53 28 53 42V74H36V45Q36 34 27 34Q17 34 17 46V74Z"/><path transform="translate(282 0)" d="M40 1H57V74H41V67Q36 76 24 76C10 76 0 65 0 48C0 31 10 20 24 20Q35 20 40 28ZM29 34C22 34 17 39 17 48C17 57 22 62 29 62C36 62 40 57 40 48C40 39 36 34 29 34Z"/></g></g></svg>';
/** Classic banner: one colour from each of the year's top three artists (--c1, --c2, --c3, left to right like their faces),
 *  the colour the photo gives off as a whole: the average in OKLab, coloured pixels counting more than grey ones. A black and
 *  white photo stays silver. All three get one lightness per theme, so the year reads evenly. */
const lin = (v) => (v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
function tone(img) {
  const c = document.createElement('canvas'); c.width = c.height = 24;
  const x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(img, 0, 0, 24, 24);
  const d = x.getImageData(0, 0, 24, 24).data;
  let A = 0, B = 0, W = 0;
  for (let i = 0; i < d.length; i += 4) {
    const r = lin(d[i] / 255), g = lin(d[i + 1] / 255), b = lin(d[i + 2] / 255);
    const l = Math.cbrt(.4122214708 * r + .5363325363 * g + .0514459929 * b), m = Math.cbrt(.2119034982 * r + .6806995451 * g + .1073969566 * b), q = Math.cbrt(.0883024619 * r + .2817188376 * g + .6299787005 * b);
    const L = .2104542553 * l + .793617785 * m - .0040720468 * q, a = 1.9779984951 * l - 2.428592205 * m + .4505937099 * q, bb = .0259040371 * l + .7827717662 * m - .808675766 * q;
    if (L < .12) continue; // black says nothing about the colour
    const w = .03 + Math.hypot(a, bb); // coloured pixels count more, grey ones a little
    A += a * w; B += bb * w; W += w;
  }
  if (!W) return null;
  return { c: Math.hypot(A, B) / W, h: (Math.atan2(B, A) * 180 / Math.PI + 360) % 360 };
}
function artistTones(banner) {
  const imgs = [...(banner?.querySelectorAll('.ybbg img') || [])];
  if (!imgs.length) return;
  const go = () => {
    try {
      const tones = imgs.filter((i) => i.complete && i.naturalWidth).map(tone).filter(Boolean);
      if (!tones.length) return;
      while (tones.length < 3) tones.push(tones[tones.length - 1]); // fewer than three photos: the last colour runs on
      tones.slice(0, 3).forEach((t, k) => {
        const of = (L, c) => `oklch(${L.toFixed(3)} ${c.toFixed(3)} ${Math.round(t.h)})`, c = Math.min(t.c * 2.2, .17);
        // both themes at once, so the year follows a switch; darker on a light page, where a grey photo reads as charcoal, not as mud
        banner.style.setProperty('--c' + (k + 1), `light-dark(${of(.34 + Math.min(c / .12, 1) * .16, c)}, ${of(.82, Math.min(c, .16))})`);
      });
    } catch { /* no colour: the accent gradient stays */ }
  };
  let left = imgs.length;
  const one = () => { if (--left === 0) go(); };
  imgs.forEach((i) => (i.complete ? one() : (i.addEventListener('load', one, { once: true }), i.addEventListener('error', one, { once: true }))));
}
let pill = null; // where the red month pill and the bar were before a month switch, so the pill can bounce over to the new one
export const holdStrip = () => { const strip = $('.ystrip'), on = strip?.querySelector('[aria-pressed=true]'); pill = on && { left: on.offsetLeft, width: on.offsetWidth, scroll: strip.scrollLeft }; };
let plate = null; // the banner of the year you leave: it dissolves into the new one, which stays put instead of sliding in as an empty plate
export const holdBanner = (to) => { const el = $('.ybanner'), cs = el && getComputedStyle(el); plate = el && { to, el, own: ['--bg', '--fill', '--text'].map((k) => [k, cs.getPropertyValue(k)]) }; };
function dissolve(banner, year) {
  const was = plate, main = $('#view').classList; plate = null;
  if (was?.to !== year || !main.contains('slide') || main.contains('hold')) return; // left over from a switch that was overtaken
  const old = was.el.cloneNode(false), bg = was.el.querySelector('.ybbg'), now = banner.querySelector('.ybbg');
  old.classList.add('ybwas'); was.own.forEach(([k, v]) => old.style.setProperty(k, v)); // its own colours, not those of the banner it lies in
  if (bg) old.append(bg);
  now ? now.after(old) : banner.prepend(old);
  banner.classList.add('stays');
  const ready = Promise.all([...(now?.querySelectorAll('img') || [])].map((i) => i.decode().catch(() => {})));
  Promise.race([ready, new Promise((r) => setTimeout(r, 400))]).then(() => { old.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 500, easing: 'ease', fill: 'forwards' }).onfinish = () => old.remove(); });
}
const YEAR = -1; // the first button of the bar: the whole year instead of a month
let extras = {}; // the Rewind numbers and last year, kept while you click through the months
export async function yearPage(y, onYear, onMonth) {
  const ask = Number(y) || new Date().getFullYear(); // all at the same time: the answer about the year itself takes a while on a long history
  if (!extras.key?.startsWith(ask + ':')) { warm('wrapped?y=' + ask); warm('year?y=' + (ask - 1)); }
  const d = await get('year' + (y ? '?y=' + y : ''));
  const title = tr('Year overview');
  const header = html`<div class="yearhead"><h1 class="ttl">${title}</h1>
    ${d.years.length > 4 ? filterMenu(d.years.map(x => [String(x), String(x)]), String(d.year))
    : d.years.length ? seg(d.years.map(x => [String(x),String(x)]), String(d.year), {attr:'data-year',label:tr('Year')}) : ''}</div>`;
  function bindYear() {
    yearNav(d,onYear);
    if ($('#sortmenu')) bindFilterMenu((y) => { if (Number(y) !== d.year) onYear(Number(y), d.year); }); // the same menu as sorting the library
  }
  if (!d.total) return { title, body: html`${header}${empty('ear', tr('Nothing played in {y} yet', { y: d.year }), d.years.some((x) => x !== d.year) ? 'Choose another year, or come back later.' : 'As soon as you listen to something, it shows up here.')}`, after: bindYear };
  const requested = history.state?.yearMonth;
  const m = d.months[requested] ? requested : YEAR; // opens on the whole year; a month is something you pick
  const key = d.year + ':' + d.total; // new listens make a new key, so nothing stale stays
  if (extras.key !== key) extras = { key, load: Promise.all([
    get('wrapped?y=' + d.year).catch(soft),
    d.years.includes(d.year-1) ? get('year?y=' + (d.year-1)).catch(soft) : null,
  ]) };
  extras.load.catch(() => { extras = {}; }); // a lost login must not stay cached
  const body = m === YEAR ? yearStory(d, ...await extras.load) : monthStory(d, m, await get('year/month?y=' + d.year + '&m=' + (m+1)));
  const pillBtn = (i, label, n) => html`<button data-month="${i}" aria-pressed="${String(i===m)}" ${n?'':'disabled'}><i class="yg" aria-hidden="true"></i><span>${label}</span><b>${fmtNum(n)}×</b></button>`;
  return {title: title+' '+d.year, tint:d.albums[0]?.image, body:html`
    <section class="ybanner" data-edition="${editionOf(d.year)}">
    ${editionOf(d.year) === 'classic' && d.artists.slice(0, 3).some((a) => a.image) ? html`<div class="ybbg" aria-hidden="true">${d.artists.slice(0, 3).filter((a) => a.image).map((a) => avatar(a.id, '', a.image, 640))}</div>` : ''}
    ${trail(d.months)}
    ${header}
    <div class="ybmid"><div class="ybyear" aria-hidden="true">${d.year}</div>
      <div class="ybfaces">${d.artists.slice(0, 3).map((a, i) => html`<a href="/artist/${a.id}" style="--i:${i}" data-tip="${a.title}" aria-label="${a.title}">${avatar(a.id, a.title, a.image, 256)}</a>`)}</div></div>
    <div class="yannual"><div class="ystats">
      <div><b>${fmtNum(d.total)}</b>${tr(d.total===1?'listen':'listens')}</div>
      ${d.seconds ? html`<div><b>${hours(d.seconds)}</b>${tr('listening time')}</div>` : ''}
      <div><b>${fmtNum(d.activeDays)}</b>${tr(d.activeDays===1?'active day':'active days')}</div>
    </div><button class="yplay" data-wrap="${d.year}" data-edition="${editionOf(d.year)}" aria-label="Playtrail Rewind">${rewindInner(editionOf(d.year))}</button></div>
    </section>
    <div class="ystrip" role="group" aria-label="${tr('Month')}"><i class="ythumb" aria-hidden="true"></i>${pillBtn(YEAR, tr('Whole year'), d.total)}${d.months.map((n,i)=>pillBtn(i, capital(MONTHS[i]), n))}</div>
    ${body}`,
    after(){
      bindYear();
      dissolve($('.ybanner'), d.year);
      artistTones($('.ybanner'));
      posterTones();
      if (state.rewindHint) { state.rewindHint = false; $('.yplay')?.classList.add('hint'); } // came from the Rewind card on Home: here it is
      const strip = $('.ystrip'), active = strip.querySelector('[aria-pressed=true]');
      const centre = active.offsetLeft - (strip.clientWidth-active.offsetWidth)/2, was = pill?.scroll;
      if (was == null) strip.scrollLeft = centre;
      else { strip.scrollLeft = was; strip.scrollTo({ left: centre, behavior: 'smooth' }); } // the bar stays put and glides to the new month
      const thumb = strip.querySelector('.ythumb'), put = (l) => { thumb.style.transform = `translateX(${l}px)`; };
      thumb.style.width = `${active.offsetWidth}px`;
      if (pill && !still()) { const from = pill.left; put(from); spring({ ...bounce(active.offsetLeft - from), from, to: active.offsetLeft, onUpdate: put }); thumb.animate([{ width: pill.width + 'px' }, { width: active.offsetWidth + 'px' }], { duration: 260, easing: 'cubic-bezier(.2,.8,.2,1)' }); } // the same bounce as the top bar and Day/Week/Month
      else put(active.offsetLeft);
      pill = null;
      const light = (box) => { // one light that runs on from month to month or tile to tile, each shows its part of it
        let at = null; // where the pointer is; drawn once per frame, however often the mouse reports
        const draw = () => {
          const spots = [...box.children].map((b) => [b, b.getBoundingClientRect()]); // measure them all before changing one: in turns the browser works out the page again for each
          for (const [b, r] of spots) { b.style.setProperty('--x', `${at.x - r.left}px`); b.style.setProperty('--y', `${at.y - r.top}px`); }
          box.classList.add('lit'); at = null;
        };
        box.onpointermove = (e) => {
          if (e.pointerType !== 'mouse') return;
          if (!at) requestAnimationFrame(() => { if (at) draw(); });
          at = { x: e.clientX, y: e.clientY };
        };
        box.onpointerleave = () => { at = null; box.classList.remove('lit'); };
      };
      light(strip);
      const heat = $('.yheatx');
      if (heat && d.year === new Date().getFullYear()) heat.scrollLeft = heat.scrollWidth * d.days.length / 366 - heat.clientWidth; // narrow screen: start at today
      const pick = (e, scroll) => {
        const btn = e.target.closest('[data-month]');
        if (btn && !btn.disabled && +btn.dataset.month !== (history.state?.yearMonth ?? YEAR)) onMonth(+btn.dataset.month, scroll);
      };
      strip.onclick = (e) => pick(e);
      const recs = $('.yrecords');
      if (recs) {
        light(recs);
        recs.onclick = (e) => {
          pick(e, Math.min(scrollY, strip.getBoundingClientRect().top + scrollY - 88));
          const split = e.target.closest('[data-split]');
          if (split) split.setAttribute('aria-expanded', split.getAttribute('aria-expanded') === 'false');
          const to = e.target.closest('[data-to]') && $(e.target.closest('[data-to]').dataset.to);
          if (!to) return;
          to.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'auto' : 'smooth', block: 'start' });
        };
      }
      const posters = $('.ymogrid');
      if (posters && history.state?.posters) posters.scrollLeft = history.state.posters; // back from a month: the row stands where it was
      if (posters) posters.onclick = (e) => pick(e, Math.min(scrollY, strip.getBoundingClientRect().top + scrollY - 88)); // the month opens at the bar, not halfway down its page
    }
  };
}
