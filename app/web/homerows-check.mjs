//   node app/web/homerows-check.mjs
// Dragging the parts of Home may never lose one, and must be able to make every layout, with the mouse and with the keyboard.
import { rowsOf, toSaved, reshape, placeOf, dropAt, tidy, stepTo, withHidden } from './static/homerows.js';
const ALL = ['artist', 'track', 'album', 'recent'], START = [['artist', 'track'], ['album'], ['recent']];
let bad = 0, checked = 0;
const fail = (...what) => { bad++; console.error(...what.map((x) => JSON.stringify(x))); };
const same = (got, want, what) => { checked++; if (JSON.stringify(got) !== JSON.stringify(want)) fail(what, 'got', got, 'want', want); };
const whole = (rows, what) => { checked++; if (rows.flat().sort().join() !== [...ALL].sort().join() || rows.some((r) => r.length > 2)) fail(what, rows); };

/** Every layout you can reach from the start, one move at a time. */
function reach(moves) {
  const seen = new Map([[JSON.stringify(START), START]]);
  for (const rows of seen.values()) for (const next of moves(rows)) if (next) { whole(next, rows); seen.set(JSON.stringify(next), next); }
  return seen.size;
}
const LAYOUTS = 24 * 5; // 24 orders, over 1·1·1·1, 2·1·1, 1·2·1, 1·1·2 and 2·2
same(reach((rows) => ALL.flatMap((k) => rows.flatMap((_, r) => [0, 1, 2].map((z) => tidy(dropAt(rows, k, r, z)))).concat([tidy(dropAt(rows, k, rows.length, 1))]))), LAYOUTS, 'layouts by dragging');
same(reach((rows) => ALL.flatMap((k) => ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].map((key) => stepTo(rows, k, key)))), LAYOUTS, 'layouts by keyboard');

same(rowsOf({ order: ALL, side: ['track', 'recent'] }), [['artist', 'track'], ['album', 'recent']], 'two by two');
same(toSaved([['artist', 'track'], ['album', 'recent']]), { order: ALL, side: ['track', 'recent'] }, 'saved');
same(tidy(dropAt(START, 'recent', 1, 2)), [['artist', 'track'], ['album', 'recent']], 'next to a single one');
same(dropAt(START, 'recent', 1, 2).length, 3, 'the empty row stays while you drag');
same(dropAt(START, 'recent', 0, 2), [['artist', 'recent'], ['album'], ['track']], 'on a full row the two change places');
same(dropAt(START, 'track', 0, 0), [['track', 'artist'], ['album'], ['recent']], 'left and right change places');
same(dropAt(START, 'track', 0, 1), [['track'], ['artist'], ['album'], ['recent']], 'out of a pair');
same(dropAt(START, 'recent', 0, 1), [['recent'], ['artist', 'track'], ['album']], 'to the top');
same(placeOf(START, 'track'), [0, 2], 'place');
same(reshape([['artist', 'track'], ['album', 'recent']], ['recent', 'artist', 'track', 'album']), [['recent', 'artist'], ['track', 'album']], 'a phone keeps the blocks');
same(withHidden([['recent'], ['artist'], ['album']], START), [['recent'], ['artist', 'track'], ['album']], 'hidden tracks stay with the artists');
same(withHidden([['artist', 'album'], ['recent']], START), [['track'], ['artist', 'album'], ['recent']], 'hidden tracks whose place was taken');
console.log(checked, 'layouts,', bad, 'wrong'); process.exitCode = bad ? 1 : 0;
