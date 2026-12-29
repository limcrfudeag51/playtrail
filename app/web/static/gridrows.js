// How many pictures go in which row of a grid on Home (homegrids.js). Any amount fills whole rows, so a grid never ends in a hole.
// A row is { cols, n, lead }: n pictures over cols columns; with a lead the first picture is four times as large, on the left or right.
const row = (n, cols = n, lead = '') => ({ cols, n, lead });
const leadSize = (cols) => 1 + 2 * (cols - 2); // two rows high: the large picture and what fits beside it

const few = (n, cols) => n > 0 && n < Math.ceil(cols / 2); // a last row of so few would be far larger than the rest

/** Rows as equal as they get, the ones with fewer and so larger pictures first. */
function even(n, cols) {
  if (n <= 0) return [];
  if (n === 1) return [row(1, 3)]; // a single picture does not grow to the whole width
  const full = Math.ceil(n / cols), rows = full > 1 && n < full * 2 ? full - 1 : full, small = Math.floor(n / rows), more = n % rows;
  return Array.from({ length: rows }, (_, i) => row(small + (i >= rows - more ? 1 : 0)));
}
function lead(n, cols) {
  for (let c = cols; c > 2; c--) {
    const left = n - leadSize(c);
    if (left >= 0 && !few(left, c)) return [row(leadSize(c), c, 'left'), ...even(left, c)];
  }
  return even(n, cols);
}
/** Every row has one picture more than the row above, up to twice as many as the first. */
function steps(n, cols) {
  const out = [];
  let left = n;
  for (let size = cols; left >= size; left -= size, size = Math.min(size + 1, cols * 2)) out.push(size);
  if (n > cols && out.length < 2) { const top = Math.floor((n - 1) / 2); return top < 2 ? even(n, cols) : [row(top), row(n - top)]; } // too few for a second row of that size
  if (!out.length) return even(n, cols);
  for (let i = out.length - 1; left; left--, i = (i || out.length) - 1) out[i]++;
  return out.map((size) => row(size));
}
/** A large picture on the left, a plain row, a large one on the right, a plain row, and so on. */
function mix(n, cols) {
  const size = leadSize(cols), out = [];
  if (cols < 3) return even(n, cols);
  let left = n;
  for (let i = 0; left >= size; i++) {
    out.push(row(size, cols, i % 2 ? 'right' : 'left')); left -= size;
    if (left >= cols) { out.push(row(cols)); left -= cols; }
  }
  while (out.length && few(left, cols)) left += out.pop().n;
  return out.length ? [...out, ...even(left, cols)] : lead(n, cols);
}
const LAYOUTS = { even, lead, steps, mix };

/** narrow: a phone, where fewer pictures fit next to each other. */
export function gridRows(n, cols, layout, narrow = false) {
  if (narrow) cols = layout === 'lead' || layout === 'mix' || (layout === 'even' && cols > 4) ? 3 : 2;
  return (LAYOUTS[layout] || even)(n, cols);
}
