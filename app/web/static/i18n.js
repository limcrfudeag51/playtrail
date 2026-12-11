// Language: English or Dutch. The English text is the key; nl.js holds the Dutch for it.
// Chosen in Settings → Display; a switch reloads the page, so lists built at load time follow too.
import NL from './nl.js';

const KEY = 'playtrail-lang';
const saved = (() => { try { return localStorage.getItem(KEY); } catch { return null; } })(); // storage blocked: English
export const LANGS = [['en', 'English'], ['nl', 'Nederlands']];
export const LANG = saved === 'nl' ? 'nl' : 'en'; // English unless Dutch was picked in Settings
export const LOC = LANG === 'nl' ? 'nl-NL' : 'en-GB';
document.documentElement.lang = LANG;

// Display choices read once at start; switching one reloads the page, like the language.
const pref = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
export const WEEK = pref('playtrail-week') === 'sun' ? 'sun' : 'mon'; // which day a week grid starts with
export const CLOCK = pref('playtrail-clock') === '12' ? '12' : '24';
export const TIME = CLOCK === '12' ? { hour: 'numeric', minute: '2-digit', hour12: true } : { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' };
export const NUMS = { dot: 'dot', comma: 'comma', none: 'none' }[pref('playtrail-nums')] || (LANG === 'nl' ? 'dot' : 'comma'); // 1.044, 1,044 or 1044
export const NUMLOC = NUMS === 'dot' ? 'nl-NL' : 'en-GB';
export const NUMOPT = { useGrouping: NUMS !== 'none' };
export function setPref(k, v) {
  try { localStorage.setItem(k, v); } catch { /* storage blocked: only this page */ }
  location.reload();
}

/** tr("Hi {who}", { who }) → the text in the chosen language, with the {placeholders} filled in. */
export const tr = (s, vars) => {
  const out = (LANG === 'nl' && NL[s]) || s;
  return vars ? out.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m)) : out;
};

export function setLang(l) {
  try { localStorage.setItem(KEY, l); } catch { /* storage blocked: only this page */ }
  location.reload();
}

/** The fixed text in index.html (labels, buttons): translated once at start. */
export function translateStatic(root) {
  if (LANG === 'en') return;
  root.querySelectorAll('[aria-label],[placeholder],[title]').forEach((el) => ['aria-label', 'placeholder', 'title'].forEach((a) => { const v = el.getAttribute(a); if (v && NL[v]) el.setAttribute(a, NL[v]); }));
  const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let n = w.nextNode(); n; n = w.nextNode()) { const v = n.nodeValue.trim(); if (v && NL[v]) n.nodeValue = n.nodeValue.replace(v, NL[v]); }
}
