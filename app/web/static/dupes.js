// Settings → Library → Duplicates: find artists, albums and tracks that are in the library twice, pick, merge.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal, nudge } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const KINDS = [['artist', 'artists', 'Artists'], ['album', 'albums', 'Albums'], ['track', 'tracks', 'Tracks']];
const group = (kind) => (g, i) => html`<div class="dup"><label class="dupon"><input type="checkbox" checked data-g="${i}" aria-label="${tr('Merge')}: ${g[0].name}"></label>
  <div><div class="dupnames" role="radiogroup" aria-label="${tr('Name to keep')}">${g.map((it, j) => html`<label><input class="vh" type="radio" name="dup-${kind}-${i}" value="${j}" ${j ? '' : 'checked'}><span>${it.name} <span class="muted">(${fmtNum(it.plays)}×)</span></span></label>`)}</div>${g[0].sub ? html`<small class="muted">${g[0].sub}</small>` : ''}</div></div>`;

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
      <p class="muted">${tr('Choose the name to keep; the rest is merged into it with all listens.')}</p>
      <div class="duplist">${found[k].map(group(kind))}</div><button class="btn" type="button" data-merge="${kind}">${tr('Merge selected')}</button></div>`)}`
      : html`<p style="margin-top:12px">${tr('No duplicate artists, albums or tracks found.')}</p>`).__raw;
  }
  find.addEventListener('click', () => { find.disabled = true; show().catch(fail).finally(() => { find.disabled = false; }); });
  out.addEventListener('change', (e) => { if (e.target.type === 'radio') e.target.closest('.dup').querySelector('[data-g]').checked = true; }); // choosing a name means merging it
  out.addEventListener('click', async (e) => {
    const btn = e.target.closest('[data-merge]');
    if (!btn || btn.disabled) return;
    const [kind, k] = KINDS.find(([x]) => x === btn.dataset.merge);
    const groups = [...btn.parentElement.querySelectorAll('[data-g]:checked')].map((c) => {
      const ids = found[k][c.dataset.g].map((it) => it.id), keep = ids[c.closest('.dup').querySelector('[type=radio]:checked').value];
      return [keep, ...ids.filter((id) => id !== keep)]; // the server keeps the first
    });
    if (!groups.length) { nudge(btn, tr('Select something first')); return; }
    if (!(await confirmModal(tr('Merge {n} of {kind}? This can\'t be undone. A safety copy of your database stays on the server for up to 30 days.', { n: plural(groups.length, 'group', 'groups'), kind: tr(k) }), { okLabel: tr('Merge'), danger: true }))) return;
    btn.disabled = true;
    try {
      const r = await api('duplicates/merge', { method: 'POST', body: { kind, groups } });
      toast(r.skipped ? tr('{a} merged, {b} skipped.', { a: fmtNum(r.merged), b: fmtNum(r.skipped) }) : tr('{a} merged.', { a: fmtNum(r.merged) }));
      await show(); // merging artists can turn up new double albums, merging albums new double tracks
    } catch (err) { fail(err); btn.disabled = false; }
  });
}

const $ = (s) => document.querySelector(s);
