// Loads blocking in <head>, before the first paint: your light/dark choice and colour theme, so nothing flashes in the wrong colours.
// data-theme always holds the resolved light or dark, also when following the system (theme.js keeps it up to date).
(() => {
  const d = document.documentElement;
  let t = null, p = null, g = null, s = null, b = null, f = null, h = null;
  try { t = localStorage.getItem('playtrail-theme'); p = localStorage.getItem('playtrail-palette'); g = localStorage.getItem('playtrail-glass'); s = localStorage.getItem('playtrail-style'); b = localStorage.getItem('playtrail-blur'); f = localStorage.getItem('playtrail-font'); h = localStorage.getItem('playtrail-heat'); } catch { /* storage blocked: system colours */ }
  d.dataset.theme = t === 'light' || t === 'dark' ? t : matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  if (p) d.dataset.palette = p;
  if (s === 'shelf') d.dataset.style = s; // another look altogether (shelf.css)
  if (g === 'off') d.dataset.glass = 'off'; // the even frost instead of the clear glass (glass.css)
  if (b === 'off') d.dataset.blur = 'off'; // no blur anywhere, solid surfaces (glass.css)
  if (f === 'classic') d.dataset.font = f; // the letters of before (fontclassic.css)
  if (h === 'color') d.dataset.heat = h; // the days in the red of the default theme instead of grey (app.css)
  try { // a new language or number format reloads the page: hidden until it is drawn (softIn in i18n.js)
    const keep = JSON.parse(sessionStorage.getItem('playtrail-soft')); sessionStorage.removeItem('playtrail-soft');
    if (keep) {
      d.classList.add('soft'); d.dataset.scroll = keep.y;
      new MutationObserver((_, o) => { // the same background and bar at once, or the screen is black until the scripts are in
        if (keep.mist && document.body) { document.body.insertAdjacentHTML('afterbegin', keep.mist); keep.mist = ''; }
        const bar = document.querySelector('.top');
        if (bar) { bar.classList.toggle('away', keep.away); o.disconnect(); }
      }).observe(d, { childList: true, subtree: true });
    }
  } catch { /* storage blocked: a plain reload */ }
})();
