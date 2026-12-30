// Settings → Library → Duplicates: find artists, albums and tracks that are in the library twice, pick, merge.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal, nudge, seek, sleeve, avatar, movedPages } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';
import { undoMerge } from './merge.js';

const KINDS = [['artist', 'artists', 'Artists'], ['album', 'albums', 'Albums'], ['track', 'tracks', 'Tracks']];
const group = (kind) => (g, i) => html`<div class="dup"><label class="dupon"><input type="checkbox" checked data-g="${i}" aria-label="${tr('Merge')}: ${g[0].name}"></label>
  <div><div class="dupnames" role="radiogroup" aria-label="${tr('Name to keep')}">${g.map((it, j) => html`<label><input class="vh" type="radio" name="dup-${kind}-${i}" value="${j}" ${j ? '' : 'checked'}>${kind === 'track' ? '' : (kind === 'artist' ? avatar : sleeve)(it.id, it.name, it.image)}<span>${it.name} <span class="muted">(${fmtNum(it.plays)}×)</span></span></label>`)}</div>${g[0].sub ? html`<small class="muted">${g[0].sub}</small>` : ''}</div><button class="dupno" type="button" data-apart="${i}" data-kind="${kind}">${tr('Not the same')}</button></div>`;

export const dupesCard = html`<p>${tr('Finds artists, albums and tracks that are in your library twice. You choose what gets merged.')}</p>
  <div class="inline"><button class="btn ghost" id="dupfind" type="button">${ic('search')}${tr('Find duplicates')}</button></div><div id="dupout" aria-live="polite"></div>`;

/** onMerge runs after something was merged. Returns what brings an open list up to date. */
export function wireDupes(why, onMerge) {
  const out = $('#dupout'), find = $('#dupfind');
  if (!out || !find) return;
  let found = null, asking = false; // a double click must not ask twice
  const fail = (e) => { if (!(e instanceof AuthError)) out.textContent = why(e); };
  const idsOf = (el) => { const b = el.querySelector('[data-apart]'); return found[KINDS.find(([x]) => x === b.dataset.kind)[1]][b.dataset.apart].map((it) => it.id).join(); };
  /** Looks again. quiet: after one group came or went, so the list stays where it is, with what was chosen in it. */
  async function show(quiet, ready) {
    const next = await api('duplicates'), was = new Map(), tops = {};
    if (quiet) {
      out.querySelectorAll('.dup').forEach((el) => was.set(idsOf(el), [el.querySelector('[data-g]').checked, el.querySelector('[type=radio]:checked').value]));
      out.querySelectorAll('[data-merge]').forEach((b) => { tops[b.dataset.merge] = b.parentElement.querySelector('.duplist').scrollTop; });
    }
    found = next;
    const parts = KINDS.filter(([, k]) => found[k].length);
    ready?.();
    if (!parts.length && (!quiet || was.size)) nudge(find, tr('No duplicate artists, albums or tracks found.'), 4000);
    out.innerHTML = html`${parts.map(([kind, k, label]) => html`<div class="sub"><h4>${tr(label)} <span class="muted">${fmtNum(found[k].length)}</span></h4>
      <p class="muted">${tr('Choose the name to keep; the rest is merged into it with all listens.')}</p>
      <div class="duplist">${found[k].map(group(kind))}</div><button class="btn" type="button" data-merge="${kind}">${tr('Merge selected')}</button></div>`)}`.__raw
      + (found.hidden ? html`<p class="note">${tr(found.hidden === 1 ? '1 group is hidden because you said it is not the same.' : '{n} groups are hidden because you said they are not the same.', { n: fmtNum(found.hidden) })} <button class="linkbtn" type="button" data-again>${tr('Suggest them again')}</button></p>`.__raw : '');
    if (!quiet) return;
    out.querySelectorAll('.dup').forEach((el) => { const w = was.get(idsOf(el)); if (w) { el.querySelector(`[type=radio][value="${w[1]}"]`).checked = true; el.querySelector('[data-g]').checked = w[0]; } });
    out.querySelectorAll('[data-merge]').forEach((b) => { b.parentElement.querySelector('.duplist').scrollTop = tops[b.dataset.merge] || 0; });
  }
  const look = () => seek(find, (ready) => show(false, ready));
  find.addEventListener('click', () => { look().catch(fail); });
  out.addEventListener('change', (e) => { if (e.target.type === 'radio') e.target.closest('.dup').querySelector('[data-g]').checked = true; }); // choosing a name means merging it
  out.addEventListener('click', async (e) => {
    const no = e.target.closest('[data-apart]');
    if (e.target.closest('[data-again]')) { api('duplicates/apart', { method: 'POST', body: { reset: true } }).then(() => show(true)).catch(fail); return; }
    if (no) {
      const { kind, apart: i } = no.dataset, ids = found[KINDS.find(([x]) => x === kind)[1]][i].map((it) => it.id), say = (undo) => api('duplicates/apart', { method: 'POST', body: { kind, ids, undo } });
      no.disabled = true;
      try {
        await say(false);
        await show(true);
        const left = out.querySelectorAll(`[data-apart][data-kind="${kind}"]`);
        (left[Math.min(i, left.length - 1)] || find).focus({ preventScroll: true }); // the one that took its place
        toast(tr('Will not be suggested again'), { action: [tr('Undo'), () => say(true).then(() => show(true)).catch(fail)] });
      } catch (err) { no.disabled = false; fail(err); }
      return;
    }
    const btn = e.target.closest('[data-merge]');
    if (!btn || btn.disabled || asking) return;
    const [kind, k] = KINDS.find(([x]) => x === btn.dataset.merge);
    const groups = [...btn.parentElement.querySelectorAll('[data-g]:checked')].map((c) => {
      const ids = found[k][c.dataset.g].map((it) => it.id), keep = ids[c.closest('.dup').querySelector('[type=radio]:checked').value];
      return [keep, ...ids.filter((id) => id !== keep)]; // the server keeps the first
    }), names = groups.map((g) => g.map((id) => found[k].flat().find((it) => it.id === id).name)); // of what is on the screen: it can be old
    if (!groups.length) { nudge(btn, tr('Select something first')); return; }
    asking = true;
    const yes = await confirmModal(tr('Merge {n} of {kind}? You can undo this later under "Merged earlier".', { n: plural(groups.length, 'group', 'groups'), kind: tr(k) }), { okLabel: tr('Merge') });
    asking = false;
    if (!yes) return;
    btn.disabled = true;
    try {
      const r = await api('duplicates/merge', { method: 'POST', body: { kind, groups, names } });
      const back = async () => { // the last one first: merges in one group can lean on each other
        try { for (const id of r.merges.toReversed()) await undoMerge(id); toast(tr('Merge undone')); } catch (err) { if (!(err instanceof AuthError)) toast(why(err)); }
        if (out.isConnected) { onMerge?.(); await show(true).catch(fail); }
      };
      toast(r.skipped ? tr('{a} merged, {b} skipped.', { a: fmtNum(r.merged), b: fmtNum(r.skipped) }) : tr('{a} merged.', { a: fmtNum(r.merged) }), r.merges.length ? { action: [tr('Undo'), back] } : {});
      if (kind !== 'track' && !r.skipped) groups.forEach(([keep, ...gone]) => gone.forEach((id) => movedPages.set(`/${kind}/${id}`, `/${kind}/${keep}`)));
      onMerge?.();
      await look(); // merging artists can turn up new double albums, merging albums new double tracks
    } catch (err) { fail(err); btn.disabled = false; }
  });
  return () => { if (found) show(true).catch(fail); };
}

const $ = (s) => document.querySelector(s);
