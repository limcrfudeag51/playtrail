// node demo/test.mjs: do the demo's numbers agree with each other?
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
const read = (f) => readFileSync(new URL(f, import.meta.url), 'utf8');
const makeDemo = new Function(read('demo.js') + '; return makeDemo;')();
const at = (clock) => { let came = 0; const ask = makeDemo(JSON.parse(read('catalog.json')), () => clock.t, (s) => (came = s || came)); return (p, m) => { const [st, d] = ask(p, m); assert.equal(st, m ? 403 : 200, p); return d; }; };

const clock = { t: Math.floor(new Date(2026, 11, 9, 4, 0).getTime() / 1000) };
const get = at(clock);
const now = get('now');
assert.ok(now.now, 'something plays, also at four in the morning');
const counts = get('counts'), sum = (l) => l.reduce((s, x) => s + x.count, 0);
for (const k of ['artist', 'album', 'track']) assert.equal(sum(get(`top?kind=${k}&period=all&limit=9999`)), counts.listens, k);
const best = get('top?kind=artist&period=all&limit=1')[0];
assert.equal(get('artist/' + best.id).plays, best.count);
const seen = new Set(); // paging through the history: everything once, newest first
for (let page = get('history?limit=200'), prev = Infinity; page.items.length;) {
  for (const p of page.items) { const k = p.ts + '/' + p.trackId; assert.ok(!seen.has(k) && p.ts <= prev, k); seen.add(k); prev = p.ts; }
  const l = page.items.at(-1); page = get(`history?limit=200&ts=${l.ts}&track=${l.trackId}`);
}
assert.equal(seen.size, counts.listens);
const ls = get('history?limit=20000').items.reverse();
const bad = ls.findIndex((p, i) => i && p.ts < ls[i - 1].ts + 14); assert.ok(bad < 0, 'two tracks at the same time: ' + JSON.stringify(ls.slice(bad - 1, bad + 1)));
assert.equal(get('heatmap').counts.length, 182); assert.equal(sum(get('monthly').counts.map((count) => ({ count }))) > 0, true);
for (const y of get('year').years) { const d = get('year?y=' + y); assert.equal(d.months.reduce((a, b) => a + b), d.total); assert.equal(get('wrapped?y=' + y).hours.reduce((a, b) => a + b), d.total); }
clock.t += 600; assert.ok(get('now').ver > now.ver, 'the history grows while you watch');
const old = (g) => g(`history?limit=200&ts=${clock.t - 86400}`).items; assert.deepEqual(old(at({ t: clock.t })), old(get), 'the same past for every visitor');
get('listens/1/2', 'DELETE');
for (let h = 0; h < 24 * 60; h += 7) { const t = { t: clock.t + h * 60 }; assert.ok(at(t)('now').now || at({ t: t.t + 3 })('now').now, 'always something playing'); if (h > 200) h += 60; }
const d = get('year'), w = get('wrapped');
console.log('ok', counts, d.total, Math.round(d.seconds / 3600) + 'h', d.discoveryCount, 'new', d.artists.map((a) => a.title + ' ' + a.count).join(', '), '|', d.tracks.map((a) => a.title + ' ' + a.count).join(', '), '| repeat', w.repeatCount, 'age', w.listenAge, w.hours.join(' '));
// the counter: fresh page loads by one visitor, all evening and past midnight. It never goes down, and one finished track is one listen more
{
  const t0 = Math.floor(new Date(2026, 11, 9, 16, 0).getTime() / 1000); let came = 0, prev = 0, was = null;
  for (let t = t0; t < t0 + 12 * 3600; t += 300) {
    const ask = makeDemo(JSON.parse(read('catalog.json')), () => t, (s) => (came = s || came)), n = ask('counts')[1].listens;
    assert.ok(n >= prev, `went down by ${prev - n} after ${(t - t0) / 60} min`);
    const h = ask('history?limit=200')[1].items;
    if (was) assert.equal(h.filter((p) => p.ts > was).length, n - prev, 'one finished track is one listen');
    assert.equal(ask('home?period=all')[1].total, n); prev = n; was = h[0].ts;
  }
}
// how much per day
{ const n = get('history?limit=99999').items.reduce((m, p) => { const k = new Date(p.ts * 1000).toDateString(); m[k] = (m[k] || 0) + 1; return m; }, {}), v = Object.values(n); console.log('per day', (v.reduce((a, b) => a + b) / v.length).toFixed(1), 'max', Math.max(...v), 'days', v.length); }
