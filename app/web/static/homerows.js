// How the parts of Home are divided over rows: one over the whole width, or two next to each other. No page needed, so homerows-check.mjs can test it.

/** The saved order as rows. What is in side stands to the right of the part before it. */
export const rowsOf = ({ order, side = [] }) => order.reduce((rows, k) => {
  const last = rows.at(-1);
  if (side.includes(k) && last?.length === 1) last.push(k); else rows.push([k]);
  return rows;
}, []);
/** What a part shows and from which period: fallback steps in when period has fewer than amount, and only when it has more. */
export async function filled(ask, amount, period, fallback) {
  const items = await ask(period);
  if (!fallback || fallback === period || items.length >= amount) return { items, period };
  const more = await ask(fallback);
  return more.length > items.length ? { items: more, period: fallback } : { items, period };
}
/** Runs jobs one after the other, also when one fails: a slower answer to an older change never comes last. */
export function inTurn() {
  let tail = Promise.resolve();
  return (job) => { const run = tail.then(job); tail = run.catch(() => {}); return run; };
}
/** Saves values that show before they are saved. Tells whether this was the newest one, and what the server has for sure: that is what to go back to. */
export function keeper(save) {
  let sure, busy = 0, last = 0;
  return async (was, next) => {
    const mine = ++last;
    if (!busy++) sure = was;
    let err;
    try { await save(next); sure = next; } catch (e) { err = e; }
    busy--;
    return { err, sure, newest: mine === last };
  };
}
export const toSaved = (rows) => ({ order: rows.flat(), side: rows.filter((r) => r[1]).map((r) => r[1]) });

/** The same rows of one and two, filled in another order: on a phone everything stands below each other, and moving something there keeps the blocks of a wide screen. */
export const reshape = (rows, flat) => { const left = [...flat]; return rows.map((r) => left.splice(0, r.length)); };

/** Where kind stands: [row, 0 left · 1 whole width · 2 right]. */
export const placeOf = (rows, kind) => { const r = rows.findIndex((x) => x.includes(kind)); return [r, rows[r].length < 2 ? 1 : rows[r].indexOf(kind) * 2]; };

/** The rows once kind is dropped on row r, on the left (0), over the whole width (1) or on the right (2). r counts in the rows as they were,
 *  and a row that ends up empty stays in as [], so nothing on the screen shifts under the pointer; tidy() takes it out. */
export function dropAt(rows, kind, r, z) {
  const [from] = placeOf(rows, kind), alone = rows[from].length < 2, row = rows[r], side = z / 2;
  const without = rows.map((x) => x.filter((k) => k !== kind));
  if (z === 1 || !row || (r === from && alone)) { // a row of its own; the others make room
    const out = without.filter((x) => x.length);
    out.splice(Math.max(0, Math.min(r, out.length)), 0, [kind]);
    return out;
  }
  const beside = (other) => (side ? [other, kind] : [kind, other]);
  if (r === from) return rows.map((x, i) => (i === r ? beside(without[r][0]) : x));
  if (row.length < 2) return without.map((x, i) => (i === r ? beside(row[0]) : x));
  const other = row[side]; // that row is full: the two change places
  return rows.map((x) => x.map((k) => (k === kind ? other : k === other ? kind : k)));
}
export const tidy = (rows) => rows.filter((x) => x.length);

/** One step with the arrow keys; null when there is nowhere to go. */
export function stepTo(rows, kind, key) {
  const [r, z] = placeOf(rows, kind), dy = { ArrowUp: -1, ArrowDown: 1 }[key];
  if (dy) return (z === 1 ? r + dy < 0 || r + dy >= rows.length : false) ? null : tidy(dropAt(rows, kind, r + dy, z));
  const to = key === 'ArrowLeft' ? 0 : 2;
  if (z !== 1) return tidy(dropAt(rows, kind, r, z === to ? 1 : to));
  const near = [r - 1, r + 1].find((i) => rows[i]?.length === 1);
  return near === undefined ? null : tidy(dropAt(rows, kind, near, to));
}

/** What you see in its new rows, with what is hidden on Home put back: next to the part it belonged to, or else at its old height. */
export function withHidden(rows, saved) {
  const seen = rows.flat(), out = rows.map((r) => [...r]);
  saved.forEach((row, i) => {
    const hidden = row.filter((k) => !seen.includes(k)); if (!hidden.length) return;
    const other = row.find((k) => seen.includes(k)), at = other ? out.findIndex((r) => r.length === 1 && r[0] === other) : -1;
    if (at >= 0) out[at] = [...row]; else out.splice(Math.min(i, out.length), 0, hidden);
  });
  return out;
}
