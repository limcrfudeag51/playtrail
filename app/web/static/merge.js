// Merging with a look at both sides first, and the list of earlier merges, each of which can be undone.
import { html, api, AuthError, fmtNum, plural, toast, confirmModal, sleeve, avatar, dur, movedPages } from './lib.js';
import { tr, LOC } from './i18n.js';
import { ic } from './ui.js';

const oops = (e) => { if (!(e instanceof AuthError)) toast(e.message); };
const pic = (kind, x, size) => (kind === 'artist' ? avatar : sleeve)(x.id, x.name, x.image, size);

/** Shows both sides and lets someone choose the name and the picture that stay. Resolves to false or { from, into, picture, albums }. */
export async function askMerge(kind, a, b) {
  const p = await api(`merge/${kind}?a=${a}&b=${b}`), [x, y] = p.sides, keep = x.plays > y.plays ? 0 : 1;
  const side = (s, i) => html`<label class="mside"><input class="vh" type="radio" name="keep" value="${i}" ${i === keep ? 'checked' : ''}>${kind === 'track' ? '' : pic(kind, s, 320)}<b>${s.name}</b>${s.sub && kind !== 'track' ? html`<span>${s.sub}</span>` : ''}
    <small>${[plural(s.plays, 'listen', 'listens'), kind === 'artist' ? plural(s.albums, 'album', 'albums') : kind === 'album' ? plural(s.tracks, 'track', 'tracks') : dur(s.dur)].filter(Boolean).join(' · ')}</small></label>`;
  const pictures = x.image && y.image && x.image !== y.image;
  const body = html`<fieldset class="mgroup"><legend>${tr('Name to keep')}</legend><div class="msides">${p.sides.map(side)}</div></fieldset>
    ${pictures ? html`<fieldset class="mgroup"><legend>${tr('Picture to keep')}</legend><div class="mpics">${p.sides.map((s, i) => html`<label class="mpic"><input class="vh" type="radio" name="pic" value="${i}" ${i === keep ? 'checked' : ''} aria-label="${tr('Picture of {name}', { name: s.name })}">${pic(kind, s, 128)}</label>`)}</div></fieldset>` : ''}
    ${p.albums.some((l) => l.length) ? html`<label class="confirm-check malb"><input type="checkbox" name="albums" checked><span></span></label>` : ''}
    <p class="msum" aria-live="polite"></p>`;
  const wire = (dlg) => {
    let own = false; // a picture someone picked stays when the name changes
    const also = dlg.querySelector('.malb');
    const sum = () => {
      const k = Number(dlg.querySelector('[name=keep]:checked').value), s = p.sides[k], way = 1 - k, list = p.albums[way]; // which albums go along depends on which artist stays
      if (also) {
        also.hidden = !list.length;
        also.querySelector('span').innerHTML = html`${tr(list.length === 1 ? 'Also merge the album both have' : 'Also merge the {n} albums both have', { n: fmtNum(list.length) })}<small>${list.slice(0, 4).map((a) => a.title).join(', ')}${list.length > 4 ? ', …' : ''}</small>`.__raw;
      }
      const n = also && list.length && also.querySelector('input').checked ? p.with[way] : p.plays;
      dlg.querySelector('.msum').textContent = tr('Together: {n} as "{name}".', { n: plural(n, 'listen', 'listens'), name: s.name }) + (n < x.plays + y.plays ? ' ' + tr('A listen that both have counts once.') : '') + (p.same ? ' ' + tr(p.same === 1 ? '1 track is on both and becomes one.' : '{n} tracks are on both and become one.', { n: fmtNum(p.same) }) : '') + ' ' + tr('You can undo this later.');
    };
    dlg.addEventListener('change', (e) => {
      if (e.target.name === 'pic') own = true;
      if (e.target.name === 'keep') { const o = dlg.querySelector(`[name=pic][value="${e.target.value}"]`); if (o && !own) o.checked = true; }
      sum();
    });
    sum();
  };
  const read = (dlg) => {
    const k = Number(dlg.querySelector('[name=keep]:checked').value), i = dlg.querySelector('[name=pic]:checked')?.value ?? k;
    return { from: p.sides[1 - k], into: p.sides[k], picture: Number(i) !== k, albums: Boolean(dlg.querySelector('[name=albums]')?.checked) };
  };
  return confirmModal(tr({ artist: 'Merge these artists?', album: 'Merge these albums?', track: 'Merge these tracks?' }[kind]), { okLabel: tr('Merge'), body, wire, read, wide: true });
}

export const undoMerge = async (id) => { const back = await api(`merges/${id}/undo`, { method: 'POST' }); movedPages.delete(`/${back.kind}/${back.id}`); return back; };

/** Merges two items after asking. go opens a page; its second argument is the page that is gone. */
export async function mergeInto(kind, a, b, go) {
  try {
    const c = await askMerge(kind, a, b);
    if (!c) return false;
    const { merge } = await api(`${kind}s/${c.from.id}/merge`, { method: 'POST', body: { into: c.into.id, picture: c.picture, albums: c.albums } });
    toast(tr('Merged "{a}" into "{b}"', { a: c.from.name, b: c.into.name }), { action: [tr('Undo'), () => undoMerge(merge).then(() => { toast(tr('Merge undone')); go(`/${kind}/${a}`); }, oops)] });
    go(`/${kind}/${c.into.id}`, `/${kind}/${c.from.id}`);
    return true;
  } catch (e) { oops(e); return false; }
}

const KIND = { artist: 'Artist', album: 'Album', track: 'Track' };
const when = (ts) => { const d = new Date(ts * 1000); return d.toLocaleDateString(LOC, { day: 'numeric', month: 'short', ...(d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' }) }); };
const row = (m, brief) => html`<div class="mrow" data-merge="${m.id}">${pic(m.kind, m.kind === 'track' ? { id: m.albumId, name: m.album, image: m.image } : { id: m.fromId, name: m.name, image: m.image }, 128)}
  <div class="meta"><div class="t">${m.name}${brief && m.kind !== 'track' ? '' : html` <span class="muted">→ ${m.into}</span>`}</div><div class="s">${[brief && m.kind !== 'track' ? '' : tr(KIND[m.kind]), brief && m.kind === 'track' ? '' : m.sub, plural(m.plays, 'listen', 'listens'), m.albums ? plural(m.albums, 'album', 'albums') : '', when(m.at)].filter(Boolean).join(' · ')}</div>
  ${m.why ? html`<div class="s why">${m.first ? tr('First undo: {x}', { x: m.first }) : tr(m.why)}</div>` : ''}</div>
  <button class="btn ghost" type="button" data-undo ${m.why ? 'disabled' : ''} aria-label="${tr('Undo')}: ${m.name} → ${m.into}">${tr('Undo')}</button></div>`;

const MORE = 30; // the list opens short; the server says how short
/** Fills box with earlier merges: all, or those that went into one item (of). done runs after one was undone, with what came back.
 *  first: the start of the list, when it is here already. count gets how many there are in all, also after an undo. */
export async function mergeList(box, { of, done, head = '', first, count }) {
  let items = [], more = false, q = '', turn = 0;
  const load = async ({ add, here, keep } = {}) => { // keep: as many as there are now, so the list stays as long as it was
    const mine = ++turn, old = items.length, limit = add ? MORE : keep && old;
    const d = here || await api(`merges?offset=${add ? items.length : 0}&q=${encodeURIComponent(q)}${limit ? `&limit=${limit}` : ''}${of ? `&kind=${of.kind}&into=${of.id}` : ''}`);
    if (mine !== turn) return;
    items = add ? [...items, ...d.items] : d.items; more = d.more; count?.(d.total);
    box.querySelector('.mrows').innerHTML = (items.length ? html`${items.map((m) => row(m, Boolean(of)))}${more ? html`<button class="btn ghost mmore" type="button">${tr('Load more')}</button>` : ''}` : html`<p class="muted">${tr(q ? 'No results found.' : 'Nothing merged yet.')}</p>`).__raw;
    const find = box.querySelector('.e-find');
    if (find && (more || q)) find.hidden = false;
    if (add) box.querySelectorAll('.mrow')[old]?.querySelector('[data-undo]').focus({ preventScroll: true }); // the button that was pressed is gone
    if (of) box.hidden = !items.length;
  };
  box.innerHTML = html`${head}${of ? '' : html`<label class="e-find" hidden>${ic('search')}<input class="field" placeholder="${tr('Search by name')}" aria-label="${tr('Search by name')}" autocomplete="off"></label>`}<div class="mrows"></div>`.__raw;
  let t, asking = false; // a double click must not ask twice
  box.querySelector('.e-find input')?.addEventListener('input', (e) => { clearTimeout(t); t = setTimeout(() => { q = e.target.value.trim(); load().catch(oops); }, 200); });
  box.onclick = async (e) => { // not addEventListener: the same box is filled again
    const btn = e.target.closest('button'); if (!btn || btn.disabled || asking) return;
    if (btn.matches('.mmore')) { btn.disabled = true; await load({ add: true }).catch((err) => { btn.disabled = false; oops(err); }); return; }
    const m = items.find((i) => String(i.id) === btn.closest('[data-merge]')?.dataset.merge); if (!m) return;
    asking = true;
    const yes = await confirmModal(tr('Take "{a}" out of "{b}" again? Every listen goes back to the name it came in with. What you changed since then stays.', { a: m.name, b: m.into }), { okLabel: tr('Undo merge') });
    asking = false;
    if (!yes) return;
    btn.disabled = true;
    try { const back = await undoMerge(m.id); toast(tr('Merge undone')); if (done) done(back); if (box.isConnected) await load({ keep: true }); }
    catch (err) { btn.disabled = false; oops(err); }
  };
  await load({ here: first });
}
