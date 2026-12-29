// Light/dark and the colour theme (themes.css). boot.js applies them before the first paint; this switches them afterwards.
import { activate, place, segs } from './seg.js';
import { tr } from './i18n.js';

export const SCHEMES = [['system', tr('System')], ['light', tr('Light')], ['dark', tr('Dark')]];
export const PALETTES = [['std', 'Default'], ['catppuccin', 'Catppuccin'], ['tokyo', 'Tokyo Night'], ['rosepine', 'Rosé Pine'], ['nord', 'Nord'], ['neon', 'Neon'], ['vinyl', 'Vinyl'], ['mono', 'Mono']];
/** The look: letters, shapes and layout. Loose from the colours above, so every theme works in every style. */
export const STYLES = [['std', 'Playtrail'], ['shelf', tr('Record shelf')]];
const KEY = 'playtrail-theme', PKEY = 'playtrail-palette', SKEY = 'playtrail-style';
const root = document.documentElement, mq = matchMedia('(prefers-color-scheme: dark)');

const read = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
const save = (k, v) => { try { if (v) localStorage.setItem(k, v); else localStorage.removeItem(k); } catch { /* storage blocked: only this page */ } };

export const scheme = () => { const t = read(KEY); return t === 'light' || t === 'dark' ? t : 'system'; };
export const palette = () => (PALETTES.some(([k]) => k === root.dataset.palette) ? root.dataset.palette : 'std');

/** The picture banner on album and artist pages; off hides it with CSS, so no page has to be rebuilt. */
const BKEY = 'playtrail-banner';
export const banner = () => (read(BKEY) === 'off' ? 'off' : 'on');
export function setBanner(v) { save(BKEY, v === 'off' ? 'off' : ''); if (v === 'off') root.dataset.banner = 'off'; else delete root.dataset.banner; }
if (banner() === 'off') root.dataset.banner = 'off';
/** The arrows on Home that show how far an artist or track moved; off hides them with CSS, the charts keep theirs. */
const MKEY = 'playtrail-home-moves';
export const homeMoves = () => (read(MKEY) === 'off' ? 'off' : 'on');
export function setHomeMoves(v) { save(MKEY, v === 'off' ? 'off' : ''); if (v === 'off') root.dataset.homeMoves = 'off'; else delete root.dataset.homeMoves; }
if (homeMoves() === 'off') root.dataset.homeMoves = 'off';
/** The squares of the days on Home and in the Year overview, in the default theme: grey, or its red. boot.js applies it before the first paint. */
const HKEY = 'playtrail-heat';
export const HEATS = [['grey', tr('Grey')], ['color', tr('Theme colour')]];
export const heatColor = () => (read(HKEY) === 'color' ? 'color' : 'grey');
export function setHeatColor(v) { save(HKEY, v === 'color' ? 'color' : ''); if (v === 'color') root.dataset.heat = 'color'; else delete root.dataset.heat; }
/** When each track on an album page was last played, and every time after a click; off keeps the plain list. */
const TKEY = 'playtrail-track-times';
export const trackTimes = () => (read(TKEY) === 'off' ? 'off' : 'on');
export const setTrackTimes = (v) => save(TKEY, v === 'off' ? 'off' : '');
/** The clear glass of glass.css; off brings back the even frost. boot.js applies it before the first paint. */
const GKEY = 'playtrail-glass';
export const clearGlass = () => (read(GKEY) === 'off' ? 'off' : 'on');
export function setClearGlass(v) { save(GKEY, v === 'off' ? 'off' : ''); if (v === 'off') root.dataset.glass = 'off'; else delete root.dataset.glass; }
/** Every blur in the app (glass.css); off makes the surfaces solid. boot.js applies it before the first paint. */
const BLKEY = 'playtrail-blur';
export const blur = () => (read(BLKEY) === 'off' ? 'off' : 'on');
export function setBlur(v) { save(BLKEY, v === 'off' ? 'off' : ''); if (v === 'off') root.dataset.blur = 'off'; else delete root.dataset.blur; }

/** The letters: Mattone and Ronzino, or Bricolage Grotesque and Inter as before (fontclassic.css). boot.js applies it before the first paint. */
const FKEY = 'playtrail-font';
export const FONTS = [['new', tr('New')], ['classic', tr('Classic')]];
export const font = () => (read(FKEY) === 'classic' ? 'classic' : 'new');
let fontAsked = 0;
export async function setFont(v) {
  const classic = v === 'classic', ask = ++fontAsked;
  save(FKEY, classic ? 'classic' : '');
  // the files first, so no other font flashes in between; a slow line does not keep you waiting for ever
  const files = classic ? ['700 20px "Bricolage Grotesque"', '500 16px Inter'] : ['700 20px Mattone', '400 16px Ronzino', '500 16px Ronzino', '700 16px Ronzino'];
  await Promise.race([Promise.all(files.map((f) => document.fonts.load(f).catch(() => {}))), new Promise((r) => setTimeout(r, 1500))]);
  if (ask !== fontAsked) return; // chosen again meanwhile
  if (classic) root.dataset.font = 'classic'; else delete root.dataset.font;
  dispatchEvent(new Event('resize')); // words got another width: the pills find their place again
}

/** The browser bar takes the page colour. Read from the token: the html background itself may still be fading. */
export function syncMeta() {
  const c = getComputedStyle(root).getPropertyValue('--bg').trim();
  if (c) document.querySelectorAll('meta[name=theme-color]').forEach((m) => m.setAttribute('content', c));
}
const resolve = () => { const s = scheme(); root.dataset.theme = s === 'system' ? (mq.matches ? 'dark' : 'light') : s; };
/** Applies a change with a cross-fade, then tells the page (the sun/moon icon) it happened. kind: the class on the page meanwhile, which picks the animation in app.css. */
let switching;
function swap(f, kind = 'theme-swap') {
  const g = () => { f(); resolve(); syncMeta(); document.dispatchEvent(new Event('playtrail:scheme')); };
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return g();
  if (!document.startViewTransition) {
    root.classList.add('theme-fallback');
    g();
    clearTimeout(switching);
    switching = setTimeout(() => root.classList.remove('theme-fallback'), 340);
    return;
  }
  switching?.skipTransition();
  root.classList.remove('theme-swap', 'style-swap'); root.classList.add(kind);
  const current = switching = document.startViewTransition(g);
  current.ready.catch(() => {}); // skipped by the next click
  current.finished.finally(() => {
    if (switching !== current) return;
    switching = null;
    root.classList.remove(kind);
  });
}

export function setScheme(s) {
  swap(() => save(KEY, s === 'system' ? '' : s));
  const b = document.querySelector(`[data-scheme="${s}"]`); // the switch in Settings follows the sun/moon button in the top bar
  if (b && !b.classList.contains('on')) activate(b.closest('.seg'), b);
}
export function setPalette(p) {
  swap(() => { if (p === 'std') delete root.dataset.palette; else root.dataset.palette = p; save(PKEY, p === 'std' ? '' : p); });
}
export const style = () => root.dataset.style || 'std';
export function setStyle(s) {
  swap(() => { if (s === 'std') delete root.dataset.style; else root.dataset.style = s; save(SKEY, s === 'std' ? '' : s);
    segs(document).forEach((g) => place(g, g)); document.dispatchEvent(new Event('playtrail:style')); }, 'style-swap'); // the buttons are wider or narrower in another style: the lines and pills follow
}

mq.addEventListener('change', () => { if (scheme() === 'system') swap(() => {}); });
