// Settings → Import and backup → Import: first shows what is in the files, and only then imports them.
import { html, api, AuthError, fmtNum, fmtDate, plural, nudge } from './lib.js';
import { tr } from './i18n.js';

const total = (left) => Object.values(left).reduce((a, b) => a + b, 0);
const line = (name, value, sub = '') => html`<div><dt>${name}</dt><dd>${value}${sub}</dd></div>`;
const WHY = [['short', 'Too short, under 30 seconds'], ['media', 'Videos and podcasts'], ['incomplete', 'No usable artist, title or date']];

function overview(p) {
  const days = [p.first, p.last].map((ts) => (ts ? fmtDate(ts) : '')), left = total(p.left);
  return html`<section class="implook" aria-labelledby="impnew"><h4 id="impnew" tabindex="-1">${p.added ? plural(p.added, 'new listen', 'new listens') : tr('Nothing new to import')}</h4>
    <dl>${p.files > 1 ? line(tr('Files'), fmtNum(p.files)) : ''}
      ${p.added ? line(tr('New in your library'), [plural(p.artists, 'artist', 'artists'), plural(p.tracks, 'track', 'tracks')].join(' · ')) : ''}
      ${line(tr('Already in Playtrail'), fmtNum(p.skipped - p.kept))}
      ${p.kept ? line(tr('Kept for later'), fmtNum(p.kept), html`<ul><li>${tr('Hidden by a merge. They come back if you undo that merge.')}</li></ul>`) : ''}
      ${p.first ? line(tr('Period'), days[0] === days[1] ? days[0] : days.join(' – ')) : ''}
      ${left ? line(tr('Left out'), fmtNum(left), html`<ul>${WHY.filter(([k]) => p.left[k]).map(([k, text]) => html`<li>${tr(text)}: ${fmtNum(p.left[k])}</li>`)}</ul>`) : ''}</dl>
    ${p.examples.length ? html`<p class="note">${tr('The first tracks in the file. Are the artist and title right?')}</p><ul class="impfirst">${p.examples.map((x) => html`<li><b>${x.title}</b><span>${x.artist}${x.album ? ' · ' + x.album : ''}</span><time>${fmtDate(x.ts)}</time></li>`)}</ul>` : ''}
    <div class="inline">${p.added || p.kept ? html`<button class="btn" type="button" data-import>${p.added ? tr('Import {n}', { n: fmtNum(p.added) }) : tr('Keep {n} for later', { n: fmtNum(p.kept) })}</button>` : ''}<button class="btn ghost" type="button" data-importno>${tr(p.added || p.kept ? 'Cancel' : 'Close')}</button></div></section>`;
}

export function wireImport(why) {
  const f = document.querySelector('#imp'), out = document.querySelector('#impout');
  if (!f) return;
  const look = f.querySelector('[type=submit]');
  const lock = (on) => f.querySelectorAll('select,input,button').forEach((x) => (x.disabled = on));
  /** What stands under the buttons. The overview has the main button of the card while it is there. */
  const show = (what) => { if (typeof what === 'string') out.textContent = what; else out.innerHTML = what.__raw; look.classList.toggle('ghost', Boolean(out.querySelector('[data-import]'))); };
  const clear = () => show('');
  const reveal = (el, smooth) => el.scrollIntoView({ block: 'nearest', behavior: smooth && !matchMedia('(prefers-reduced-motion:reduce)').matches ? 'smooth' : 'auto' });
  async function send(preview) {
    const body = new FormData(f), source = f.source.value; // read before lock(): disabled fields are left out of a form
    lock(true);
    show(tr(preview ? 'Reading the files… a long history can take a while.' : 'Importing… keep this page open, this can take a while.'));
    reveal(f); // the overview above it is gone, so the page got shorter
    try {
      return await api(`import/${source}${preview ? '/preview' : ''}`, { method: 'POST', body });
    } catch (err) {
      if (!(err instanceof AuthError)) show(html`<p class="err" role="alert">${err.file ? err.file + ': ' : ''}${why(err)}.${err.added ? ' ' + tr('Added before that: {n}.', { n: plural(err.added, 'listen', 'listens') }) : ''}</p>`);
      return null;
    } finally { lock(false); }
  }
  f.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (![...f.file.files].some((x) => x.size)) { clear(); nudge(look, f.file.files.length ? tr('This file is empty') : tr('Choose a file first')); return; }
    const p = await send(true);
    if (!p) return;
    show(overview(p));
    out.querySelector('h4').focus({ preventScroll: true });
    reveal(out, true);
  });
  f.addEventListener('change', clear, true); // other files or another source: the overview is no longer about them. Dropped files say so without bubbling
  out.addEventListener('click', async (e) => {
    if (e.target.closest('[data-importno]')) { clear(); reveal(f); look.focus({ preventScroll: true }); return; }
    if (!e.target.closest('[data-import]')) return;
    const r = await send(false);
    if (!r) return;
    f.file.value = ''; f.file.dispatchEvent(new Event('change', { bubbles: true }));
    const there = r.skipped - r.kept;
    show(tr(there === 1 ? 'Done: {a} added, 1 already there, {c} left out.' : 'Done: {a} added, {b} already there, {c} left out.', { a: fmtNum(r.added), b: fmtNum(there), c: fmtNum(total(r.left)) }) + (r.kept ? ' ' + tr('{n} kept for later.', { n: fmtNum(r.kept) }) : ''));
    reveal(f);
    look.focus({ preventScroll: true });
  });
}
