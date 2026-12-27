// Settings → Data → Split artists: names like "A, B" that look like two artists. Someone picks, then they are split.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal, avatar } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const row = (it, i) => html`<div class="dup"><label class="dupon"><input type="checkbox" checked data-s="${i}" aria-label="${tr('Split')}: ${it.name}"></label>
  <div class="splitrow">${avatar(it.id, it.name, it.image)}<div><b>${it.name}</b> <span class="muted">(${fmtNum(it.plays)}×)</span><small class="muted">${tr('Becomes: {x}', { x: it.names.join(' · ') })}</small></div></div><button class="dupno" type="button" data-whole="${i}">${tr('Is one artist')}</button></div>`;

export const splitsCard = html`<p>${tr('Finds artists that are stored as one, such as "A, B", while your library also knows them apart. Nothing is split until you choose.')}</p>
  <div class="inline"><button class="btn ghost" id="splitfind" type="button">${ic('search')}${tr('Find joined artists')}</button></div><div id="splitout" aria-live="polite"></div>`;

export function wireSplits(why) {
  const out = document.querySelector('#splitout'), find = document.querySelector('#splitfind');
  if (!out || !find) return;
  let items = [], asking = false; // a double click must not ask twice
  const fail = (e) => { if (!(e instanceof AuthError)) out.textContent = why(e); };
  /** Looks again. quiet: the list stays where it is, with what was ticked in it. */
  async function show(quiet) {
    if (!quiet) out.textContent = tr('Searching…');
    const next = (await api('splits')).items, off = new Set(), top = out.querySelector('.duplist')?.scrollTop || 0;
    if (quiet) out.querySelectorAll('[data-s]:not(:checked)').forEach((c) => off.add(items[c.dataset.s].id));
    items = next;
    out.innerHTML = (items.length ? html`<div class="duplist">${items.map(row)}</div><button class="btn" type="button" data-split>${tr('Split selected')}</button>` : html`<p style="margin-top:12px">${tr('No joined artists found.')}</p>`).__raw;
    items.forEach((it, i) => { if (off.has(it.id)) out.querySelector(`[data-s="${i}"]`).checked = false; });
    if (quiet && items.length) out.querySelector('.duplist').scrollTop = top;
  }
  find.addEventListener('click', () => { find.disabled = true; show().catch(fail).finally(() => { find.disabled = false; }); });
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
    if (!btn || btn.disabled || asking) return;
    const chosen = [...out.querySelectorAll('[data-s]:checked')].map((c) => items[c.dataset.s]);
    if (!chosen.length) { toast(tr('Select something first.')); return; }
    asking = true;
    const yes = await confirmModal(tr('Split {n}? There is no undo button for this. Playtrail first saves a copy of your library in the folder "backups".', { n: plural(chosen.length, 'artist', 'artists') }), { okLabel: tr('Split') });
    asking = false;
    if (!yes) return;
    btn.disabled = true;
    try {
      const r = await api('splits', { method: 'POST', body: { items: chosen.map(({ id, name }) => ({ id, name })) } });
      toast(r.skipped ? tr('{a} split, {b} skipped.', { a: fmtNum(r.split), b: fmtNum(r.skipped) }) : tr('{a} split.', { a: fmtNum(r.split) }));
      await show(true); // what was left out stays left out
    } catch (err) { fail(err); btn.disabled = false; }
  });
}
