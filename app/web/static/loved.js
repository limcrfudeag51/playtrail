// Loved songs: the heart on every song, and what happens when you press it.
import { html, raw, api, toast, AuthError } from './lib.js';
import { tr } from './i18n.js';
import { state, reduced } from './ui.js';

// Phosphor heart, https://phosphoricons.com (MIT)
const LINE = 'M178,40c-20.65,0-38.73,8.88-50,23.89C116.73,48.88,98.65,40,78,40a62.07,62.07,0,0,0-62,62c0,70,103.79,126.66,108.21,129a8,8,0,0,0,7.58,0C136.21,228.66,240,172,240,102A62.07,62.07,0,0,0,178,40ZM128,214.8C109.74,204.16,32,155.69,32,102A46.06,46.06,0,0,1,78,56c19.45,0,35.78,10.36,42.6,27a8,8,0,0,0,14.8,0c6.82-16.67,23.15-27,42.6-27a46.06,46.06,0,0,1,46,46C224,155.61,146.24,204.15,128,214.8Z';
const FULL = 'M240,102c0,70-103.79,126.66-108.21,129a8,8,0,0,1-7.58,0C119.79,228.66,16,172,16,102A62.07,62.07,0,0,1,78,40c20.65,0,38.73,8.88,50,23.89C139.27,48.88,157.35,40,178,40A62.07,62.07,0,0,1,240,102Z';
const icon = (full) => raw(`<svg class="hrt" viewBox="0 0 256 256" aria-hidden="true"><path d="${full ? FULL : LINE}"/></svg>`);

/** The heart between the cover and the title of a row: a button for you, for visitors only a sign on the songs you love. */
export const heart = (id, loved) => state.me?.authed && id
  ? html`<button class="love${loved ? ' on' : ''}" type="button" data-love="${id}" aria-pressed="${String(Boolean(loved))}" aria-label="${tr('Love this song')}">${icon(false)}${icon(true)}</button>`
  : html`<span class="love${loved ? ' on' : ''}" ${raw(loved ? `role="img" aria-label="${tr('Loved')}"` : 'aria-hidden="true"')}>${loved ? icon(true) : ''}</span>`;
/** A small heart in front of the title, where the whole row is one link. */
export const loveMark = (loved, id = '') => html`<span class="lovemark${loved ? ' on' : ''}" data-mark="${id}" ${raw(loved ? `role="img" aria-label="${tr('Loved')}"` : 'aria-hidden="true"')}>${loved || state.me?.authed ? icon(loved) : ''}</span>`;
/** The songs on an artist or album page: which ones you love is for you, visitors see it in the lists of what you played. */
export const ownLoved = (tracks) => (state.me?.authed ? tracks : tracks.map((t) => ({ ...t, loved: false })));

const DOTS = [ // two rings of confetti: first angle, distance, radius, colours
  [-0.3, 209, 14, ['#ff8ac5', '#66c8f5', '#f5c542', '#71d4c2', '#cc8ef5']],
  [0.08, 252, 9, ['#9b8af5', '#7ed9c3', '#f59ec5', '#66c8f5', '#ffb347']],
];
const BURST = `<svg class="burst" viewBox="0 0 256 256" aria-hidden="true"><circle class="ring" cx="128" cy="136" r="123"/>${DOTS.map(([from, far, r, colours], w) => `<g class="w${w}">${colours.map((c, i) => {
  const a = from + (i * 2 * Math.PI) / colours.length;
  return `<circle cx="${(128 + Math.cos(a) * far).toFixed(1)}" cy="${(136 + Math.sin(a) * far).toFixed(1)}" r="${r}" fill="${c}"/>`;
}).join('')}</g>`).join('')}</svg>`;

function show(id, on) {
  document.querySelectorAll(`[data-love="${id}"]`).forEach((b) => { b.classList.toggle('on', on); b.setAttribute('aria-pressed', String(on)); });
  document.querySelectorAll(`[data-mark="${id}"]`).forEach((m) => { m.outerHTML = loveMark(on, id).__raw; });
  if (state.now?.trackId === +id) state.now.loved = on;
}

let seen = null, presses = 0;
/** Hearts that changed elsewhere, on Last.fm or in another window, change on this page too. ver is "hearts" in the answer of /now. */
export async function syncHearts(ver) {
  await last;
  const before = seen, pressed = presses;
  if (before !== null && ver <= before) return;
  seen = ver;
  if (before === null || !state.me?.authed) return; // the page has only just opened
  if (location.pathname === '/loved') {
    if (document.activeElement?.id === 'filter') seen = before; // later, not while typing
    else document.dispatchEvent(new Event('playtrail:refresh'));
    return;
  }
  const ids = [...new Set([...document.querySelectorAll('[data-love],[data-mark]')].map((el) => +(el.dataset.love || el.dataset.mark)))].filter(Boolean);
  if (!ids.length) return;
  const loved = await api('loved/of', { method: 'POST', body: { ids } }).then((r) => new Set(r.loved), () => null);
  if (!loved || pressed !== presses) { seen = before; return; } // the next round
  ids.forEach((id) => show(id, loved.has(id)));
}
/** Pages with a heart on them hear of changes. */
export const hasHearts = () => Boolean(document.querySelector('.love,.lovemark')) || location.pathname === '/loved';

let last = Promise.resolve(); // one after the other, so a quick second press never overtakes the first
export function toggleLove(btn) {
  const id = btn.dataset.love, on = btn.getAttribute('aria-pressed') !== 'true';
  presses++;
  show(id, on); // answers the press at once
  btn.querySelector('.burst')?.remove();
  if (on && !reduced()) {
    btn.insertAdjacentHTML('beforeend', BURST);
    const burst = btn.lastElementChild;
    setTimeout(() => burst.remove(), 1000);
  }
  last = last.then(() => api(`tracks/${id}/love`, { method: 'POST', body: { love: on } })).then((r) => { seen = Math.max(seen, r.hearts); }).catch((e) => {
    show(id, !on);
    if (!(e instanceof AuthError)) toast(tr(e.message));
  });
}
