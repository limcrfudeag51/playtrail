//   node app/web/gridrows-check.mjs
// Every amount, width and layout of the grids on Home must place all pictures and leave no hole.
import { gridRows } from './static/gridrows.js';
let bad = 0, checked = 0;
const fail = (...what) => { bad++; console.error(...what); };
for (const layout of ['even', 'lead', 'steps', 'mix']) for (const narrow of [false, true]) for (let cols = 2; cols <= 10; cols++) for (let n = 1; n <= 200; n++) {
  const rows = gridRows(n, cols, layout, narrow), at = [layout, narrow ? 'narrow' : 'wide', `${n} over ${cols}`]; checked++;
  if (rows.reduce((sum, r) => sum + r.n, 0) !== n) fail(...at, 'loses pictures');
  for (const r of rows) {
    const cells = r.n + (r.lead ? 3 : 0); // a large picture covers four places
    if (cells !== r.cols * (r.lead ? 2 : 1) && n > 1) fail(...at, 'leaves a hole', r);
    if (layout === 'steps' && n > cols && n > 3 && !narrow && rows.length < 2) fail(...at, 'is a single row');
    if (rows.length > 1 && r.cols === 1) fail(...at, 'has a picture as wide as the page');
    if (narrow && r.cols > (layout === 'steps' ? 5 : 3)) fail(...at, 'is too small for a phone', r);
  }
}
const sizes = (...args) => gridRows(...args).map((r) => r.lead + r.n).join();
const same = (got, want) => { if (got !== want) fail('got', got, 'want', want); };
same(sizes(8, 4, 'even'), '4,4'); same(sizes(10, 4, 'even'), '3,3,4'); same(sizes(9, 4, 'lead'), 'left5,4');
same(sizes(12, 3, 'steps'), '3,4,5'); same(sizes(6, 4, 'steps'), '2,4'); same(sizes(8, 4, 'steps'), '3,5'); same(sizes(4, 3, 'steps'), '2,2'); same(sizes(4, 4, 'steps'), '4'); same(sizes(18, 4, 'mix'), 'left5,4,right5,4');
console.log(checked, 'grids,', bad, 'wrong'); process.exitCode = bad ? 1 : 0;
