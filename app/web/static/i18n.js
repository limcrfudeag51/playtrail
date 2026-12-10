// Language: English or Dutch. The English text is the key; nl.js holds the Dutch for it.
// Chosen in Settings → Display; a switch reloads the page, so lists built at load time follow too.
import NL from './nl.js';

const KEY = 'playtrail-lang';
const saved = (() => { try { return localStorage.getItem(KEY); } catch { return null; } })(); // storage blocked: follow the browser
export const LANGS = [['en', 'English'], ['nl', 'Nederlands']];
export const LANG = saved === 'en' || saved === 'nl' ? saved : /^nl\b/i.test(navigator.language || '') ? 'nl' : 'en';
export const LOC = LANG === 'nl' ? 'nl-NL' : 'en-GB';
document.documentElement.lang = LANG;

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
