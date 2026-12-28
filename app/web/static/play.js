// The play button: opens a track, album or artist on Spotify. It shows on the cover under the pointer, in the menu of
// a right-click or long press, and as a button on artist and album pages.
import { html, raw, api, toast } from './lib.js';
import { tr } from './i18n.js';
import { ls, state } from './ui.js';

const KEY = 'playtrail-spotify', LINK = 'a[href^="/album/"],a[href^="/artist/"]';
export const PLAYS = [['app', 'App'], ['web', 'Website'], ['off', 'Off']];
/** Where it opens on this device: your own Spotify app, and for visitors the website, which everyone has. */
export const playMode = () => ls.get(KEY) || (state.me?.authed ? 'app' : 'web');
export const setPlayMode = (v) => { ls.set(KEY, v); clear(); };

const icon = raw('<svg aria-hidden="true" viewBox="0 0 24 24"><path d="M8.5 5.6v12.8a.8.8 0 0 0 1.2.7l10.2-6.4a.8.8 0 0 0 0-1.4L9.7 4.9a.8.8 0 0 0-1.2.7Z"/></svg>');
/** "track/12", "album/3" or "artist/4": what a link or its row plays. */
export const playKey = (el) => {
  const track = el.closest('[data-track]')?.dataset.track;
  return track ? 'track/' + track : LINKED.exec(el.closest(LINK)?.getAttribute('href') || '')?.[1];
};
const LINKED = /^\/((?:album|artist)\/\d+)$/;

export const heroPlay = (key) => (playMode() === 'off' ? '' : html`<button class="btn ghost" type="button" data-play="${key}">${icon}${tr('Play on Spotify')}</button>`);
/** The number of a track on an album turns into the button under the pointer. */
export const rowPlay = (id, title) => (playMode() === 'off' ? '' : html`<button class="rowplay" type="button" data-play="track/${id}" aria-label="${tr('Play {title} on Spotify', { title })}">${icon}</button>`);

export async function play(key) {
  const app = playMode() !== 'web', tab = app ? null : open('about:blank', '_blank'); // now: after the answer the browser would block it
  if (tab) tab.opener = null;
  try {
    const to = await api('spotify/' + key);
    if (app) location.href = to.app; else if (tab) tab.location.replace(to.web); else location.href = to.web;
  } catch { tab?.close(); toast(tr('Could not open Spotify')); }
}

let shown = null;
const clear = () => { shown?.remove(); shown = null; };
export function initPlay() {
  document.addEventListener('pointerover', (e) => {
    if (e.pointerType === 'touch') return;
    const link = e.target.closest?.(LINK), cover = link?.querySelector('.sl,.av');
    if (cover && shown?.parentElement === cover) return;
    clear();
    const key = cover && !link.closest('.wr,.pal') && playMode() !== 'off' && playKey(link);
    if (!key) return;
    shown = document.createElement('span');
    shown.className = 'playon'; shown.dataset.play = key; shown.title = tr('Play on Spotify');
    shown.innerHTML = icon.__raw;
    cover.append(shown);
  }, { passive: true });
  document.addEventListener('click', (e) => { // before the link around it
    const b = e.target.closest?.('[data-play]'); if (!b) return;
    e.preventDefault(); e.stopPropagation(); play(b.dataset.play);
  }, true);
}
