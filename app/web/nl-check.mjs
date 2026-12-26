//   node app/web/nl-check.mjs [language]
// Lists every tr('…') key in static/*.js that nl.js (or fr.js with fr, zh-TW.js with zh-TW) does not translate.
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
const NAMES = { nl: 'Dutch', fr: 'French', 'zh-TW': 'Traditional Chinese' }, lang = process.argv[2] || 'nl';
if (!Object.hasOwn(NAMES, lang)) { console.error('Unknown language, choose from:', Object.keys(NAMES).join(', ')); process.exit(2); }
const dir = fileURLToPath(new URL('static', import.meta.url)), DICT = (await import(`${dir}/${lang}.js`)).default, keys = new Set();
for (const f of readdirSync(dir).filter((f) => f.endsWith('.js') && !Object.hasOwn(NAMES, f.slice(0, -3))))
  for (const m of readFileSync(`${dir}/${f}`, 'utf8').matchAll(/tr\((?:[^'()]*\? )?'((?:\\'|[^'])+)'(?: : '((?:\\'|[^'])+)')?/g)) [m[1], m[2]].filter(Boolean).forEach((k) => keys.add(k.replace(/\\'/g, "'")));
const miss = [...keys].filter((k) => !DICT[k]);
console.log(keys.size, 'texts,', miss.length, 'without ' + NAMES[lang]); miss.forEach((k) => console.log(JSON.stringify(k))); process.exitCode = miss.length ? 1 : 0;
