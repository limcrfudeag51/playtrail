// Loads blocking in <head>, before the first paint: your light/dark choice and colour theme, so nothing flashes in the wrong colours.
// data-theme always holds the resolved light or dark, also when following the system (theme.js keeps it up to date).
(() => {
  const d = document.documentElement;
  let t = null, p = null;
  try { t = localStorage.getItem('playtrail-theme'); p = localStorage.getItem('playtrail-palette'); } catch { /* storage blocked: system colours */ }
  d.dataset.theme = t === 'light' || t === 'dark' ? t : matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  if (p) d.dataset.palette = p;
})();
