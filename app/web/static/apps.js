// The app a listen came from (Tidal, Arpeggi, ...) as an icon, a name or both; chosen in Settings → Display.
// Our own line drawings of each logo, or (Settings → Display → Logos) the real ones from logos.js.
import { html, raw } from './lib.js';
import { tr } from './i18n.js';
import { REAL } from './logos.js';

export const ICONS = {
  spotify: '<circle cx="12" cy="12" r="9.5"/><path d="M6.6 9.8Q12 8 17.6 10.7M7.4 12.9Q11.9 11.6 16.4 13.7M8.2 15.8Q11.7 14.9 15.1 16.4"/>',
  tidal: '<path d="M6 6.3 8.7 9 6 11.7 3.3 9zM12 6.3 14.7 9 12 11.7 9.3 9zM18 6.3 20.7 9 18 11.7 15.3 9zM12 12.3 14.7 15 12 17.7 9.3 15z"/>',
  arpeggi: '<circle cx="6" cy="18" r="2"/><circle cx="12" cy="14" r="2"/><circle cx="18" cy="10" r="2"/><path d="M8 18V8M14 14V5M20 10V3"/>',
  sonora: '<path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3"/>',
  navidrome: '<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="1.6"/><path d="M12 5.5a6.5 6.5 0 0 1 6.5 6.5M12 8.6a3.4 3.4 0 0 1 3.4 3.4M5.5 12a6.5 6.5 0 0 0 6.5 6.5"/>',
  'apple music': '<rect x="3" y="3" width="18" height="18" rx="5"/><path d="M10.2 15.8V8l6-1.4v7.6"/><circle cx="8.6" cy="15.8" r="1.6"/><circle cx="14.6" cy="14.2" r="1.6"/>',
  deezer: '<path d="M4 9v3.5M6.7 6.5V15M9.3 6v11.5M12 8.5V20M14.7 6v11.5M17.3 6.5V15M20 9v3.5"/>',
  youtube: '<rect x="2.5" y="5.5" width="19" height="13" rx="4"/><path d="m10 9.5 5 2.5-5 2.5z"/>',
  'youtube music': '<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="5.5"/><path d="m10.6 9.8 3.6 2.2-3.6 2.2z"/>',
  soundcloud: '<path d="M2.5 14v2.5M5 12v4.5M7.5 10.5v6M10 9v7.5"/><path d="M12.5 16.5V8.2a5 5 0 0 1 6.2 3 2.8 2.8 0 1 1 .1 5.3z"/>',
  bandcamp: '<path d="M2 17.5 8.5 6.5H22l-6.5 11z"/>',
  'last.fm': '<path d="M11 15.4A4.4 4.4 0 0 1 6.6 18 4.6 4.6 0 0 1 2 13.4a4.6 4.6 0 0 1 4.6-4.6c2.6 0 3.6 1.8 4.5 4.2l1 2.6c.9 2.4 1.9 3 3.9 3s3.3-1 3.3-2.6c0-1.7-1.1-2.3-3-2.7-2-.4-3.3-1.1-3.3-3 0-1.7 1.3-2.8 3.2-2.8 1.5 0 2.5.6 3 1.7"/>',
  listenbrainz: '<path d="M12 2.5 20.5 7.3v9.4L12 21.5l-8.5-4.8V7.3zM12 2.5v19"/>',
};
const OTHER = '<path d="M9 18V5.5l11-2V16"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/>';

export const MODES = [['both', tr('Icon and name')], ['icon', tr('Icon only')], ['name', tr('Name only')]];
const KEY = 'playtrail-apps';
export function appMode() {
  try { const m = localStorage.getItem(KEY); if (MODES.some(([k]) => k === m)) return m; } catch { /* storage blocked */ }
  return 'both';
}
export function setAppMode(m) { try { localStorage.setItem(KEY, m); } catch { /* storage blocked: only this page */ } }

export const LOGOS = [['drawn', tr('Drawn')], ['real', tr('Original')]];
const LKEY = 'playtrail-logos';
export function logoMode() { try { return localStorage.getItem(LKEY) === 'real' ? 'real' : 'drawn'; } catch { return 'drawn'; } }
export function setLogoMode(m) { try { if (m === 'real') localStorage.setItem(LKEY, m); else localStorage.removeItem(LKEY); } catch { /* storage blocked */ } }
/** An app's logo: our drawing (a note for unknown apps), or with real the app's own file when we have one. */
export function logo(name, cls = 'i ap', real = false) {
  const k = (name || '').toLowerCase();
  if (real && REAL[k]) return `<img class="${cls} real" src="/logos/${REAL[k]}" alt="" decoding="async">`;
  return `<svg class="${cls}" aria-hidden="true" viewBox="0 0 24 24">${ICONS[k] || OTHER}</svg>`;
}

/** The app label for a listen; empty client stays empty. The name stays readable for screen readers in icon mode. */
export function appTag(client, mode = appMode(), real = logoMode() === 'real') {
  if (!client) return '';
  const svg = logo(client, 'i ap', real); // the real logos are a choice for the history only
  if (mode === 'name') return html`${client}`;
  return html`<span class="app">${raw(svg)}${mode === 'icon' ? html`<span class="sr-only">${client}</span>` : html`<span>${client}</span>`}</span>`;
}
