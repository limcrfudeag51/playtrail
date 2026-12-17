import { html, raw, api, fmtNum, plural, fmtDate, sleeve, avatar, hours, hourLabel, persona, AuthError } from './lib.js';
import { seg, bounce } from './seg.js';
import { spring } from './spring.js';
import { appTag, mergeApps } from './apps.js';
import { tr, LOC, WEEK } from './i18n.js';
import { editionOf } from './wrapedition.js';
import { $, MONTHS, ic, state, empty, bars, by, topList, albumRail, heatLevel, filterMenu, bindFilterMenu } from './ui.js';

/** The Rewind button in the look of its year: the logo, and for an edition from 2026 on the wave on hover. */
const rewindInner = (ed) => html`${raw(REWIND_LOGO)}${ed === 'classic' ? '' : html`<span class="ywave" aria-hidden="true"></span>`}`;
/** Home: the same button as on the Year overview, it leads there. */
export function wrapCta(y, _artists, { href } = {}) {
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

function records(d, w, prev) {
  const best = peak(d.months), app = mergeApps(w?.apps || [])[0];
  const row = (label, value, icon) => html`<div class="r-${icon}"><dt>${ic(icon)}${label}</dt><dd>${value}</dd></div>`;
  const day = date => new Date(date + 'T12:00').toLocaleDateString(LOC,{day:'numeric', month:'long'});
  const growth = prev ? Math.round((d.total-prev) * 100 / prev) : 0;
  return html`<dl class="yrecords">
    ${w?.longestStreak ? row(tr('Longest streak'), plural(w.longestStreak,'day','days'), 'flame') : ''}
    ${row(tr('Peak month'), capital(monthName(best)) + ' · ' + fmtNum(d.months[best]) + '×', 'trophy')}
    ${w?.busiestCount ? row(tr('Busiest day'), day(w.busiestDay) + ' · ' + fmtNum(w.busiestCount) + '×', 'annual') : ''}
    ${w?.repeat && w.repeatCount > 1 ? row(tr('On repeat'), w.repeat.title + ' · ' + w.repeatCount + '×', 'refresh') : ''}
    ${app ? row(tr('Favourite app'), html`${appTag(app.name, 'both')} · ${fmtNum(app.count)}×`, 'plug') : ''}
    ${prev ? row(capital(tr('compared to {y}',{y:d.year-1})), (growth>0?'+':'') + growth + '%', 'chart') : ''}
    ${row(capital(tr('per active day')), fmtNum(Math.round(d.total / d.activeDays)) + '×', 'ear')}
    ${w?.ageYear && w.ageShare >= 50 ? row(capital(tr('average release year')),w.ageYear, 'disc') : ''}
  </dl>`;
}

/** When in the day you listen, in words. */
function dayPart(hrs) {
  const say = { 'Night owl': tr('Mostly in the night'), 'Early bird': tr('Mostly in the morning'), 'Afternoon listener': tr('Mostly in the afternoon'), 'Evening listener': tr('Mostly in the evening') };
  return say[persona(hrs)]; // the same hours as the Rewind
}

/** Which apps played the year, with their share. */
function yearApps(apps) {
  const sum = apps.reduce((a, x) => a + x.count, 0) || 1;
  return html`<div class="list">${apps.slice(0, 5).map((a) => { const pct = Math.round(a.count * 100 / sum); return html`<div class="row yapp"><div class="meta">${appTag(a.name, 'both', false)}<div class="yapp-bar"><i style="width:${pct}%"></i></div></div><div class="r num">${pct}%</div></div>`; })}</div>`;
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

function monthStory(d, m, z) {
  const artist = z.artists[0], total = z.days.reduce((a,b) => a+b, 0);
  if (!artist || !total) return empty('ear','Nothing in this period yet','As soon as you listen to something, it shows up here.');
  const heading = (kind, list) => tr(kind, { n: list.length });
  return html`<div class="ymain">
    <a class="yposter" href="/artist/${artist.id}">
      ${avatar(artist.id, artist.title, artist.image, 640)}
      <div><small>${monthName(m)} · ${plural(total, 'listen', 'listens')}</small>
      <h2>${tr('{month} belonged to', { month: capital(monthName(m)) })}<span>${artist.title}</span></h2>
      <p>${plural(artist.count, 'listen', 'listens')} · ${tr('{n}% of your month', { n: Math.round(100 * artist.count / total) })}</p></div>
    </a>
    <section><h2>${heading('Top {n} artists', z.artists)}</h2>${topList(z.artists,'artist')}</section>
  </div>
  ${z.albums.length ? html`<h2>${heading('Top {n} albums',z.albums)}</h2>${albumRail(z.albums, true)}` : ''}
  <div class="ymain"><section><h2>${heading('Top {n} tracks',z.tracks)}</h2>${topList(z.tracks,'track')}</section>
    ${calendar(d.year,m,z.days)}</div>`;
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
      const light = document.documentElement.dataset.theme === 'light'; // darker on a light page, so the year stays readable
      tones.slice(0, 3).forEach((t, k) => { const c = Math.min(t.c * 2.2, light ? .17 : .16), L = light ? .34 + Math.min(c / .12, 1) * .16 : .82; banner.style.setProperty('--c' + (k + 1), `oklch(${L.toFixed(3)} ${c.toFixed(3)} ${Math.round(t.h)})`); }); // on a light page a grey photo reads as charcoal, not as mud
    } catch { /* no colour: the accent gradient stays */ }
  };
  let left = imgs.length;
  const one = () => { if (--left === 0) go(); };
  imgs.forEach((i) => (i.complete ? one() : (i.addEventListener('load', one, { once: true }), i.addEventListener('error', one, { once: true }))));
}
let pill = null; // where the red month pill was before a month switch, so it can bounce over to the new one
let extras = {}; // the Rewind numbers and last year, kept while you click through the months
export async function yearPage(y, onYear, refresh) {
  const d = await api('year' + (y ? '?y=' + y : ''));
  const title = tr('Year overview');
  const header = html`<div class="yearhead"><h1 class="ttl">${title}</h1>
    ${d.years.length > 4 ? filterMenu(d.years.map(x => [String(x), String(x)]), String(d.year))
    : d.years.length ? seg(d.years.map(x => [String(x),String(x)]), String(d.year), {attr:'data-year',label:tr('Year')}) : ''}</div>`;
  function bindYear() {
    yearNav(d,onYear);
    if ($('#sortmenu')) bindFilterMenu((y) => { if (Number(y) !== d.year) onYear(Number(y), d.year); }); // the same menu as sorting the library
  }
  if (!d.total) return { title, body: html`${header}${empty('ear', tr('Nothing played in {y} yet', { y: d.year }), 'Choose another year, or come back later.')}`, after: bindYear };
  const best = peak(d.months);
  const requested = history.state?.yearMonth;
  const now = new Date(), thisMonth = d.year === now.getFullYear() && d.months[now.getMonth()] ? now.getMonth() : best;
  const m = d.months[requested] ? requested : thisMonth; // this year opens on the month you are in; a past year on its busiest
  const key = d.year + ':' + d.total; // new listens make a new key, so nothing stale stays
  if (extras.key !== key) extras = { key, load: Promise.all([
    api('wrapped?y=' + d.year).catch(soft),
    d.years.includes(d.year-1) ? api('year?y=' + (d.year-1)).catch(soft) : null,
  ]) };
  extras.load.catch(() => { extras = {}; }); // a lost login must not stay cached
  const [z,[w,p]] = await Promise.all([api('year/month?y=' + d.year + '&m=' + (m+1)), extras.load]);
  const play = (p) => p ? html`<a class="row" href="/album/${p.albumId}">${sleeve(p.albumId, p.title, p.image, 128)}<div class="meta"><div class="t">${p.title}</div><div class="s">${by(p)}</div></div><div class="r">${fmtDate(p.ts)}</div></a>` : '';
  return {title: title+' '+d.year, tint:d.albums[0]?.image, body:html`
    <section class="ybanner" data-edition="${editionOf(d.year)}">
    ${editionOf(d.year) === 'classic' && d.artists.slice(0, 3).some((a) => a.image) ? html`<div class="ybbg" aria-hidden="true">${d.artists.slice(0, 3).filter((a) => a.image).map((a) => avatar(a.id, '', a.image, 640))}</div>` : ''}
    ${trail(d.months)}
    ${header}
    <div class="ybmid"><div class="ybyear" aria-hidden="true">${d.year}</div>
      <div class="ybfaces">${d.artists.slice(0, 3).map((a, i) => html`<a href="/artist/${a.id}" style="--i:${i}" data-tip="${a.title}" aria-label="${a.title}">${avatar(a.id, a.title, a.image, 256)}</a>`)}</div></div>
    <div class="yannual"><div class="ystats">
      <div><b>${fmtNum(d.total)}</b>${tr(d.total===1?'listen':'listens')}</div>
      ${d.seconds ? html`<div><b>${hours(d.seconds)}</b>${tr('Listening time')}</div>` : ''}
      <div><b>${fmtNum(d.activeDays)}</b>${tr(d.activeDays===1?'active day':'active days')}</div>
    </div><button class="yplay" data-wrap="${d.year}" data-edition="${editionOf(d.year)}" aria-label="Playtrail Rewind">${rewindInner(editionOf(d.year))}</button></div>
    </section>
    <div class="ystrip" role="group" aria-label="${tr('Month')}"><i class="ythumb" aria-hidden="true"></i>${d.months.map((n,i)=>html`<button data-month="${i}" aria-pressed="${String(i===m)}" ${n?'':'disabled'}><i class="yg" aria-hidden="true"></i><span>${capital(MONTHS[i])}</span><b>${fmtNum(n)}×</b></button>`)}</div>
    ${monthStory(d,m,z)}
    <div class="yfoot"><h2>${tr('Records of {y}',{y:d.year})}</h2>
    ${records(d,w,d.prevSoFar ?? p?.total)}
    <h2>${tr('Top albums of {y}',{y:d.year})}</h2>${albumRail(d.albums)}
    </div>
    <details class="ymore"><summary>${tr('More about {y}',{y:d.year})}${ic('down')}</summary>    <div class="own"><h2>${tr('Per month')}</h2>${bars(d.months, (i) => MONTHS[i], { wide: true, lastLabel: MONTHS[11], hi: best })}
    ${w?.hours?.some(Boolean) ? html`<h2>${tr('Time of day')}</h2><p class="sub muted small">${dayPart(w.hours)}</p>${bars(w.hours, hourLabel, { hi: w.hours.indexOf(Math.max(...w.hours)) })}` : ''}</div>
    <div class="cols"><div><h2>${tr('Top artists')}</h2>${topList(d.artists, 'artist')}</div><div><h2>${tr('Top tracks')}</h2>${topList(d.tracks, 'track')}</div></div>

    ${w?.apps?.length ? html`<h2>${tr('Where you listened')}</h2>${yearApps(mergeApps(w.apps))}` : ''}
    ${d.summer[0] ? html`<h2>${tr('Summer hit')}</h2>${topList(d.summer, 'track')}` : ''}
    ${d.discoveries.length ? html`<h2>${tr('Discovered in {y}', { y: d.year })}</h2><p class="sub muted small">${plural(d.discoveryCount, 'new artist', 'new artists')}</p>${topList(d.discoveries, 'artist')}` : ''}
    <h2>${tr('First and last listen')}</h2><div class="list">${play(d.firstPlay?.[0])}${d.lastPlay?.[0] && d.lastPlay[0].ts !== d.firstPlay?.[0]?.ts ? play(d.lastPlay[0]) : ''}</div></details>`,
    after(){
      bindYear();
      artistTones($('.ybanner'));
      if (state.rewindHint) { state.rewindHint = false; $('.yplay')?.classList.add('hint'); } // came from the Rewind card on Home: here it is
      const more = $('.ymore');
      more.open = Boolean(history.state?.yearMore);
      more.ontoggle = () => {
        if (more.isConnected) history.replaceState({...history.state,yearMore:more.open}, '');
      };
      const strip = $('.ystrip'), active = strip.querySelector('[aria-pressed=true]');
      const centre = active.offsetLeft - (strip.clientWidth-active.offsetWidth)/2, was = history.state?.stripLeft;
      if (was == null) strip.scrollLeft = centre;
      else { strip.scrollLeft = was; strip.scrollTo({ left: centre, behavior: 'smooth' }); const { stripLeft, ...rest } = history.state; history.replaceState(rest, ''); } // the bar stays put and glides to the new month
      const thumb = strip.querySelector('.ythumb'), put = (l) => { thumb.style.transform = `translateX(${l}px)`; };
      thumb.style.width = `${active.offsetWidth}px`;
      if (pill != null /* 0 is January */ && !matchMedia('(prefers-reduced-motion:reduce)').matches) { const from = pill; put(from); spring({ ...bounce(active.offsetLeft - from), from, to: active.offsetLeft, onUpdate: put }); } // the same bounce as the top bar and Day/Week/Month
      else put(active.offsetLeft);
      pill = null;
      strip.onpointermove = (e) => { // one light that runs on from month to month, each button shows its part of it
        if (e.pointerType !== 'mouse') return;
        for (const b of strip.children) { const r = b.getBoundingClientRect(); b.style.setProperty('--x', `${e.clientX - r.left}px`); b.style.setProperty('--y', `${e.clientY - r.top}px`); }
        strip.classList.add('lit');
      };
      strip.onpointerleave = () => strip.classList.remove('lit');
      strip.onclick = e => {
        const btn = e.target.closest('[data-month]');
        if (!btn || btn.disabled || +btn.dataset.month === (history.state?.yearMonth ?? m)) return;
        pill = active.offsetLeft;
        const dir = +btn.dataset.month > (history.state?.yearMonth ?? m) ? 1 : -1;
        history.replaceState({...history.state,yearMonth:+btn.dataset.month,railPositions:[],stripLeft:strip.scrollLeft},'');
        const keyboard = e.detail===0;
        refresh(dir).then(()=>{if(keyboard) $('.ystrip [aria-pressed=true]')?.focus({preventScroll:true});});
      };
    }
  };
}
