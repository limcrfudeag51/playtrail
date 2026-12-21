// Settings → Data → Duplicates: find artists, albums and tracks that are in the library twice, pick, merge.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const KINDS = [['artist', 'artists', 'Artists'], ['album', 'albums', 'Albums'], ['track', 'tracks', 'Tracks']];
const item = (it) => html`${it.name} <span class="muted">(${fmtNum(it.plays)}×)</span>`;
const group = (g, i) => html`<label class="dup"><input type="checkbox" checked data-g="${i}"><span><b>${item(g[0])}</b> ← ${g.slice(1).map((x, j) => html`${j ? ', ' : ''}${item(x)}`)}${g[0].sub ? html`<small class="muted">${g[0].sub}</small>` : ''}</span></label>`;

export const dupesCard = html`<p>${tr('Finds artists, albums and tracks that are in your library twice. You choose what gets merged.')}</p>
  <div class="inline"><button class="btn ghost" id="dupfind" type="button">${ic('search')}${tr('Find duplicates')}</button></div><div id="dupout" aria-live="polite"></div>`;

export function wireDupes(why) {
  const out = $('#dupout'), find = $('#dupfind');
  if (!out || !find) return;
  let found = null;
  const fail = (e) => { if (!(e instanceof AuthError)) out.textContent = why(e); };
  async function show() {
    out.textContent = tr('Searching…');
    found = await api('duplicates');
    const parts = KINDS.filter(([, k]) => found[k].length);
    out.innerHTML = (parts.length ? html`${parts.map(([kind, k, label]) => html`<div class="sub"><h4>${tr(label)} <span class="muted">${fmtNum(found[k].length)}</span></h4>
      <p class="muted">${tr('The one in bold stays; the rest is merged into it with all listens.')}</p>
      <div class="duplist">${found[k].map(group)}</div><button class="btn" type="button" data-merge="${kind}">${tr('Merge selected')}</button></div>`)}`
      : html`<p style="margin-top:12px">${tr('No duplicate artists, albums or tracks found.')}</p>`).__raw;
  }
  find.addEventListener('click', () => { find.disabled = true; show().catch(fail).finally(() => { find.disabled = false; }); });
  out.addEventListener('click', async (e) => {
    const btn = e.target.closest('[data-merge]');
    if (!btn || btn.disabled) return;
    const [kind, k] = KINDS.find(([x]) => x === btn.dataset.merge);
    const groups = [...btn.parentElement.querySelectorAll('input:checked')].map((c) => found[k][c.dataset.g].map((it) => it.id));
    if (!groups.length) { toast(tr('Select something first.')); return; }
    if (!(await confirmModal(tr('Merge {n} of {kind}? This can\'t be undone. A safety copy of your database is put in the backups folder first.', { n: plural(groups.length, 'group', 'groups'), kind: tr(k) }), { okLabel: tr('Merge'), danger: true }))) return;
    btn.disabled = true;
    try {
      const r = await api('duplicates/merge', { method: 'POST', body: { kind, groups } });
      toast(r.skipped ? tr('{a} merged, {b} skipped.', { a: fmtNum(r.merged), b: fmtNum(r.skipped) }) : tr('{a} merged.', { a: fmtNum(r.merged) }));
      await show(); // merging artists can turn up new double albums, merging albums new double tracks
    } catch (err) { fail(err); btn.disabled = false; }
  });
}

const $ = (s) => document.querySelector(s);
