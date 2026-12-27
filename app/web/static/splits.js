// Settings → Library → Split artists: names like "A, B" or "A & B" that look like several artists. Someone picks, then they are split.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal, nudge, avatar, movedPages } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const row = (it, i) => html`<div class="dup"><label class="dupon"><input type="checkbox" ${it.sure ? 'checked' : ''} data-s="${i}" aria-label="${tr('Split')}: ${it.name}"></label>
  <div class="splitrow">${avatar(it.id, it.name, it.image)}<div><b>${it.name}</b> <span class="muted">(${fmtNum(it.plays)}×)</span><small class="muted">${tr('Becomes: {x}', { x: it.names.join(' · ') })}</small></div></div><button class="dupno" type="button" data-whole="${i}">${tr('Is one artist')}</button></div>`;

/** The ones with proof are ticked, the guesses are not. The server sends them in this order. */
const group = (items, sure, title, why) => items.some((it) => it.sure === sure) ? html`<div class="sub"><h4>${title} <span class="muted">${fmtNum(items.filter((it) => it.sure === sure).length)}</span></h4>
  <p class="muted">${why}</p><div class="duplist">${items.map((it, i) => it.sure === sure ? row(it, i) : '')}</div></div>` : '';
const groups = (items) => html`${group(items, true, tr('Almost certain'), tr('Another track names them as separate artists.'))}${group(items, false, tr('Maybe'), tr('No track proves these, so they are not selected. A duo or band can look the same.'))}`;

export const splitsCard = html`<p>${tr('Finds artists that are stored as one name, such as "A & B" or "A, B", but are probably several. Nothing is split until you choose.')}</p>
  <div class="inline"><button class="btn ghost" id="splitfind" type="button">${ic('search')}${tr('Find joined artists')}</button></div><div id="splitout" aria-live="polite"></div>`;

export function wireSplits(why) {
  const out = document.querySelector('#splitout'), find = document.querySelector('#splitfind');
  if (!out || !find) return;
  let items = [], doubles = false, asking = false; // doubles: after a split, something is in the library twice. a double click must not ask twice
  const fail = (e) => { if (!(e instanceof AuthError)) out.textContent = why(e); };
  /** Looks again. quiet: the list stays where it is, with what was ticked in it. */
  async function show(quiet) {
    if (!quiet) out.textContent = tr('Searching…');
    const next = (await api('splits')).items, ticked = new Map(), tops = new Map();
    if (quiet) {
      out.querySelectorAll('[data-s]').forEach((c) => ticked.set(items[c.dataset.s].id, c.checked));
      out.querySelectorAll('.duplist').forEach((l) => tops.set(items[l.querySelector('[data-s]').dataset.s].sure, l.scrollTop));
    }
    items = next;
    out.innerHTML = (items.length ? html`${groups(items)}<button class="btn" type="button" data-split>${tr('Split selected')}</button>` : html`<p style="margin-top:12px">${tr('No joined artists found.')}</p>`).__raw
      + (doubles ? html`<div class="splitdup" role="status"><p>${tr('Some of your library is now there twice, because it was also stored under the separate artists.')}</p><button class="btn ghost" type="button" data-doubles>${ic('search')}${tr('Find duplicates')}</button></div>`.__raw : '');
    items.forEach((it, i) => { if (ticked.has(it.id)) out.querySelector(`[data-s="${i}"]`).checked = ticked.get(it.id); });
    out.querySelectorAll('.duplist').forEach((l) => { l.scrollTop = tops.get(items[l.querySelector('[data-s]').dataset.s].sure) || 0; });
  }
  find.addEventListener('click', () => { find.disabled = true; doubles = false; show().catch(fail).finally(() => { find.disabled = false; }); });
  out.addEventListener('click', async (e) => {
    const no = e.target.closest('[data-whole]'), btn = e.target.closest('[data-split]');
    if (no && !no.disabled) {
      const i = no.dataset.whole, { id, name } = items[i], say = (undo) => api(`splits/${id}/keep`, { method: 'POST', body: { undo } });
      no.disabled = true;
      try {
        await say(false);
        await show(true);
        const left = out.querySelectorAll('[data-whole]');
        (left[Math.min(i, left.length - 1)] || find).focus({ preventScroll: true }); // the one that took its place
        toast(tr('"{x}" stays one artist', { x: name }), { action: [tr('Undo'), () => say(true).then(() => show(true)).catch(fail)] });
      } catch (err) { no.disabled = false; fail(err); }
      return;
    }
    if (e.target.closest('[data-doubles]')) { // on to the card that merges them
      const card = document.querySelector('#dup-card');
      doubles = false;
      e.target.closest('.splitdup').remove();
      card.querySelector('#dupfind').click();
      card.tabIndex = -1; // the button is off while it looks
      card.focus({ preventScroll: true });
      card.scrollIntoView({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
      return;
    }
    if (!btn || btn.disabled || asking) return;
    const chosen = [...out.querySelectorAll('[data-s]:checked')].map((c) => items[c.dataset.s]);
    if (!chosen.length) { nudge(btn, tr('Select something first')); return; }
    asking = true;
    const yes = await confirmModal(tr('Split {n}? There is no undo button for this. Playtrail first saves a copy of your library in the folder "backups".', { n: plural(chosen.length, 'artist', 'artists') }), { okLabel: tr('Split') });
    asking = false;
    if (!yes) return;
    btn.disabled = true;
    try {
      const r = await api('splits', { method: 'POST', body: { items: chosen.map(({ id, name }) => ({ id, name })) } });
      for (const [old, now] of Object.entries(r.moved)) movedPages.set(`/artist/${old}`, `/artist/${now}`);
      toast(r.skipped ? tr('{a} split, {b} skipped.', { a: fmtNum(r.split), b: fmtNum(r.skipped) }) : tr('{a} split.', { a: fmtNum(r.split) }));
      if (r.split) doubles = await api('duplicates').then((d) => d.albums.length + d.tracks.length > 0, () => false); // only a hint: the split itself is done
      await show(true); // what was left out stays left out
    } catch (err) { fail(err); btn.disabled = false; }
  });
}
