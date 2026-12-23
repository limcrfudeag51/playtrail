// The app a listen came from (Tidal, Arpeggi, ...) as an icon, a name or both; chosen in Settings → Display.
// The logo files are listed in logos.js; Settings → Display → Logos picks one colour or the app's own colours.
import { html, raw } from './lib.js';
import { tr } from './i18n.js';
import { LOGO, logoFiles, spell } from './logos.js';
export { spell };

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
/** An app's logo: one colour (follows the text), or with real the app's own colours; a note for unknown apps. */
export function logo(name, cls = 'i ap', real = false) {
  const f = logoFiles(name);
  if (!f) return `<svg class="${cls}" aria-hidden="true" viewBox="0 0 24 24">${OTHER}</svg>`;
  if (real) return `<img class="${cls} real" src="${f.real}" alt="" width="18" height="18" decoding="async">`;
  return `<i class="${cls} mono" aria-hidden="true" style="--u:url(${f.mono})"></i>`;
}

/** How each app is spelled when we know it: the names offered in Settings → Library. */
export const KNOWN = Object.keys(LOGO);
const NKEY = 'playtrail-app-names';
/** Settings → Library: show an app under another name (lower-case name -> shown name). Only the look changes. */
let names = (() => {
  const out = Object.create(null);
  try {
    const m = JSON.parse(localStorage.getItem(NKEY) || '{}');
    if (m && typeof m === 'object') for (const [k, v] of Object.entries(m)) if (typeof v === 'string' && v) out[k] = v;
  } catch { /* storage blocked or corrupt */ }
  return out;
})();
export const shownApp = (c) => {
  if (!c) return c;
  const k = c.toLowerCase();
  return Object.hasOwn(names, k) ? names[k] : spell(c);
};
export function setAppName(from, to) {
  const k = from.toLowerCase();
  const next = Object.create(null);
  for (const [x, v] of Object.entries(names)) if (x !== k) next[x] = v;
  if (to && to.toLowerCase() !== k) next[k] = to;
  names = next;
  try { if (Object.keys(names).length) localStorage.setItem(NKEY, JSON.stringify(names)); else localStorage.removeItem(NKEY); } catch { /* storage blocked: only this page */ }
}
/** An apps list with one line per app: "navidrome" and "Navidrome" are the same one, also for the name you give it. */
export function oneEach(apps) {
  const by = new Map();
  for (const a of apps) { const k = a.name.toLowerCase(), had = by.get(k); by.set(k, { name: had?.name || a.name, count: (had?.count || 0) + a.count }); }
  return [...by.values()].sort((a, b) => b.count - a.count);
}
/** An apps list ({name, count}, most used first) with renamed apps added together. */
export function mergeApps(apps) {
  const by = new Map();
  for (const a of apps) { const n = shownApp(a.name), k = n.toLowerCase(); by.set(k, { name: by.get(k)?.name || n, count: (by.get(k)?.count || 0) + a.count }); }
  return [...by.values()].sort((a, b) => b.count - a.count);
}

/** The app label for a listen; empty client stays empty. The name stays readable for screen readers in icon mode. */
export function appTag(client, mode = appMode(), real = logoMode() === 'real') {
  if (!client) return '';
  client = shownApp(client);
  const svg = logo(client, 'i ap', real);
  if (mode === 'name') return html`${client}`;
  return html`<span class="app">${raw(svg)}${mode === 'icon' ? html`<span class="sr-only">${client}</span>` : html`<span>${client}</span>`}</span>`;
}
