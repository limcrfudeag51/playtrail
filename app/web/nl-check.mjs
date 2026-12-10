//   node app/web/nl-check.mjs
// Lists every tr('…') key in static/*.js that nl.js does not translate.
import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
const dir = fileURLToPath(new URL('static', import.meta.url)), NL = (await import(dir + '/nl.js')).default, keys = new Set();
for (const f of readdirSync(dir).filter((f) => f.endsWith('.js') && f !== 'nl.js'))
  for (const m of readFileSync(`${dir}/${f}`, 'utf8').matchAll(/tr\((?:[^'()]*\? )?'((?:\\'|[^'])+)'(?: : '((?:\\'|[^'])+)')?/g)) [m[1], m[2]].filter(Boolean).forEach((k) => keys.add(k.replace(/\\'/g, "'")));
const miss = [...keys].filter((k) => !NL[k]);
console.log(keys.size, 'texts,', miss.length, 'without Dutch'); miss.forEach((k) => console.log(JSON.stringify(k))); process.exitCode = miss.length ? 1 : 0;
