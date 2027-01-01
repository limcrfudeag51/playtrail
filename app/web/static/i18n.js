// Language: English, Dutch, French or Traditional Chinese (Taiwan). The English text is the key; nl.js, fr.js and zh-TW.js hold the translations.
// Chosen in Settings → Language and format; a switch reloads the page, so lists built at load time follow too.
// boot.js loads just that one file, ahead of app.js: together they are a fifth of all the code. An import() with await in here would do the same,
// but Safari may then start a module that needs this one before it is ready.
const KEY = 'playtrail-lang';
const saved = (() => { try { return localStorage.getItem(KEY); } catch { return null; } })(); // storage blocked: English
export const LANGS = [['en', 'English'], ['nl', 'Nederlands'], ['fr', 'Français'], ['zh-TW', '繁體中文（台灣）']];
const DICT = globalThis.playtrailWords || {};
export const LANG = globalThis.playtrailWords && LANGS.some(([k]) => k === saved) ? saved : 'en'; // English unless another language was picked in Settings
export const LOC = { nl: 'nl-NL', fr: 'fr-FR', 'zh-TW': 'zh-TW' }[LANG] || 'en-GB';
document.documentElement.lang = LANG;

// Display choices read once at start; switching one reloads the page, like the language.
const pref = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
export const WEEK = pref('playtrail-week') === 'sun' ? 'sun' : 'mon'; // which day a week grid starts with
export const CALENDAR = pref('playtrail-periods') === 'calendar'; // Week and Month: the calendar ones, or the last 7 and 30 days
export const CLOCK = pref('playtrail-clock') === '12' ? '12' : '24';
export const TIME = CLOCK === '12' ? { hour: 'numeric', minute: '2-digit', hour12: true } : { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' };
const NUM_MAP = { dot: 'dot', comma: 'comma', space: 'space', none: 'none' };
const savedNum = pref('playtrail-nums');
export const NUMS = (savedNum && Object.hasOwn(NUM_MAP, savedNum) ? NUM_MAP[savedNum] : '') || ({ nl: 'dot', fr: 'space' }[LANG] || 'comma'); // 1.044, 1,044, 1 044 or 1044
export const NUMLOC = { dot: 'nl-NL', space: 'fr-FR' }[NUMS] || 'en-GB';
export const NUMOPT = { useGrouping: NUMS !== 'none' };

/** A reload without a hard cut: the page fades out, boot.js keeps the new one hidden while it is built, and softIn() (app.js) fades it in at
 * the same scroll position. Only Settings reloads like this. Card by card, because a faded parent would switch off the blur inside it. */
const SOFT = '.top>*,.tabbar>*,#foot,.sset .ttl,.sset .snav,.sset .sback,.sset .grp,.sset .card';
const fadeAll = (opts, ...frames) => {
  if (matchMedia('(prefers-reduced-motion:reduce)').matches) return;
  document.querySelectorAll(SOFT).forEach((el) => el.animate(frames.map((opacity) => ({ opacity })), opts));
};
let leaving = false;
function softReload() {
  if (leaving) return; // a second choice while fading: it is saved, the reload that is coming shows both
  leaving = true;
  const keep = { y: Math.round(scrollY), mist: document.getElementById('mist')?.outerHTML || '', away: Boolean(document.querySelector('.top.away')) };
  try { sessionStorage.setItem('playtrail-soft', JSON.stringify(keep)); } catch { /* storage blocked: a plain reload */ }
  fadeAll({ duration: 170, delay: 150, easing: 'ease-out', fill: 'forwards' }, 1, 0); // first the pill slides to the choice
  setTimeout(() => location.reload(), 330);
}
export function softIn() {
  const root = document.documentElement;
  if (!root.classList.contains('soft')) return;
  root.classList.remove('soft');
  fadeAll({ duration: 280, easing: 'ease-out', fill: 'backwards' }, 0, 1);
}
export function setPref(k, v) {
  try { localStorage.setItem(k, v); } catch { /* storage blocked: only this page */ }
  softReload();
}

/** tr("Hi {who}", { who }) → the text in the chosen language, with the {placeholders} filled in. */
export const tr = (s, vars) => {
  const out = (Object.hasOwn(DICT, s) ? DICT[s] : '') || s;
  return vars ? out.replace(/\{(\w+)\}/g, (m, k) => (Object.hasOwn(vars, k) ? vars[k] : m)) : out;
};

const rules = new Intl.PluralRules(LOC);
/** Whether a count takes the singular: only 1 in English and Dutch, 0 as well in French. */
export const single = (n) => rules.select(Number(n || 0)) === 'one';

export function setLang(l) {
  try { localStorage.setItem(KEY, l); } catch { /* storage blocked: only this page */ }
  softReload();
}

/** The fixed text in index.html (labels, buttons): translated once at start. */
export function translateStatic(root) {
  if (LANG === 'en') return;
  root.querySelectorAll('[aria-label],[placeholder],[title]').forEach((el) => ['aria-label', 'placeholder', 'title'].forEach((a) => { const v = el.getAttribute(a); if (v && Object.hasOwn(DICT, v)) el.setAttribute(a, DICT[v]); }));
  const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let n = w.nextNode(); n; n = w.nextNode()) { const v = n.nodeValue.trim(); if (v && Object.hasOwn(DICT, v)) n.nodeValue = n.nodeValue.replace(v, DICT[v]); }
}
