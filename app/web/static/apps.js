// The app a listen came from (Tidal, Arpeggi, ...) as an icon, a name or both; chosen in Settings → Display.
// Simple drawings of our own, no official logos.
import { html, raw } from './lib.js';
import { tr } from './i18n.js';

export const ICONS = {
  spotify: '<circle cx="12" cy="12" r="9.5"/><path d="M6.8 9.6c3.5-1 7.4-.7 10.6 1M7.3 12.6c3-.8 6.2-.5 9 1M8 15.4c2.4-.6 4.8-.4 7 .7"/>',
  tidal: '<path d="m2 8 3.5-3.5L9 8l-3.5 3.5zM9 8l3.5-3.5L16 8l-3.5 3.5zM16 8l3.5-3.5L23 8M9 15l3.5-3.5L16 15l-3.5 3.5z" transform="translate(-.5 1)"/>',
  arpeggi: '<circle cx="6" cy="18" r="2"/><circle cx="12" cy="14" r="2"/><circle cx="18" cy="10" r="2"/><path d="M8 18V8M14 14V5M20 10V3"/>',
  sonora: '<path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3"/>',
  navidrome: '<circle cx="12" cy="12" r="9.5"/><path d="M9 16V8l6 8V8"/>',
  'apple music': '<rect x="3" y="3" width="18" height="18" rx="5"/><path d="M10 16.5V8l6-1.5V15"/><circle cx="8.5" cy="16.5" r="1.5"/><circle cx="14.5" cy="15" r="1.5"/>',
  deezer: '<path d="M3 18h3.5M8 18h3.5M13 18h3.5M18 18h3M13 14h3.5M18 14h3M18 10h3M18 6h3"/>',
  youtube: '<rect x="2.5" y="5.5" width="19" height="13" rx="4"/><path d="m10 9.5 5 2.5-5 2.5z"/>',
  'youtube music': '<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="5.5"/><path d="m10.5 10 3.5 2-3.5 2z"/>',
  soundcloud: '<path d="M7 17h11a3.5 3.5 0 0 0 .6-6.95A5.5 5.5 0 0 0 8.2 9.4M5 17v-5M3 17v-3"/>',
  bandcamp: '<path d="M2.5 17 8 7h13.5L16 17z"/>',
  'last.fm': '<circle cx="12" cy="12" r="9.5"/><path d="M7 14.5c1.4 1.6 3.2 1.4 4-.5l1.6-4c.8-1.9 2.6-2.1 4-.5"/>',
};
const OTHER = '<path d="M9 18V5.5l11-2V16"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>';

export const MODES = [['both', tr('Icon and name')], ['icon', tr('Icon only')], ['name', tr('Name only')]];
const KEY = 'playtrail-apps';
export function appMode() {
  try { const m = localStorage.getItem(KEY); if (MODES.some(([k]) => k === m)) return m; } catch { /* storage blocked */ }
  return 'both';
}
export function setAppMode(m) { try { localStorage.setItem(KEY, m); } catch { /* storage blocked: only this page */ } }

/** The app label for a listen; empty client stays empty. The name stays readable for screen readers in icon mode. */
export function appTag(client, mode = appMode()) {
  if (!client) return '';
  const svg = `<svg class="i ap" aria-hidden="true" viewBox="0 0 24 24">${ICONS[client.toLowerCase()] || OTHER}</svg>`;
  if (mode === 'name') return html`${client}`;
  return html`<span class="app">${raw(svg)}${mode === 'icon' ? html`<span class="sr-only">${client}</span>` : html`<span>${client}</span>`}</span>`;
}
