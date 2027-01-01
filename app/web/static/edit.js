// "Edit" on artist and album pages: change the picture, rename, merge or split artists.
import { html, api, AuthError, plural, toast, confirmModal, sleeve, avatar, morph, nudge, dur, movedPages } from './lib.js';
import { ic } from './app.js';
import { seg, place, activate } from './seg.js';
import { tr } from './i18n.js';
import { suggestBox, suggest, bindSuggest, forgetSuggestions, linksOff, takePictures } from './pictures.js';
import { mergeInto, mergeList } from './merge.js';
import { genrePane, bindGenrePane } from './genres.js';

const $ = (s) => document.querySelector(s);

/** Names inside a combined artist such as "A, B" or "A & B". */
export const splitGuess = (name) => name.split(/,\s+|\s+&\s+|\s+(?:feat\.?|ft\.?)\s+/i).map((s) => s.trim()).filter(Boolean);

export const editButton = () => html`<button class="btn ghost" id="editbtn" type="button"><svg class="i br" aria-hidden="true" viewBox="0 0 24 24"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m13.5 6.5 4 4"/></svg>${tr('Edit')}</button>`;

/** One name with its own Save button; `data-was` is the name it has now. */
const renameForm = (kind, id, name) => html`<form class="inline e-name" data-kind="${kind}" data-id="${id}" data-was="${name}"><input class="field" name="name" value="${name}" maxlength="120" required aria-label="${tr('New name for {x}', { x: name })}" autocomplete="off"><button class="${kind === 'track' ? 'btn ghost' : 'btn'}" type="submit">${tr('Save')}</button></form>`;

export function editPanel(kind, item) {
  const artist = kind === 'artist', name = item.name || item.title, timed = item.tracks?.some((t) => t.dur);
  const tabs = [['img', tr('Picture')], ['name', tr('Name')], ['merge', tr('Merge')], ...(artist ? [['split', tr('Split')], ['genres', tr('Genres')]] : [])];
  const opt = (icon, title, body) => html`<div class="e-opt"><span class="cic">${ic(icon)}</span><div><h4>${tr(title)}</h4>${body}</div></div>`;
  return html`<div class="sheet" id="editbox" hidden role="dialog" aria-modal="true" aria-labelledby="editTitle">
    <div class="sheet-card">
      <div class="sheet-h e-head">${artist ? avatar(item.id, name, item.image) : sleeve(item.id, name, item.image)}<div><small>${tr(artist ? 'Edit artist' : 'Edit album')}</small><h2 id="editTitle">${name}</h2></div>
        <button class="ibtn" id="e-close" type="button" aria-label="${tr('Close')}">${ic('close')}</button></div>
      ${seg(tabs, 'img', { attr: 'data-etab', label: tr('Edit options') })}
      <div class="sheet-b" data-pane="img" role="tabpanel">
        <p class="pic-tip">${tr('You can also paste a picture or drop it here.')}</p>
        ${opt('image', 'Suggestions', suggestBox)}
        ${opt('refresh', 'Find automatically', html`<p>${tr('Playtrail looks for a picture online again.')}</p><button class="btn ghost" id="e-search" type="button">${ic('search')}${tr('Search again')}</button>`)}
        ${opt('link', 'From a link', html`<p id="e-urloff" hidden>${tr('This is switched off in Settings → Privacy')}</p><form class="inline" id="e-url"><input class="field" name="url" type="url" placeholder="https://…" aria-label="${tr('Link to a picture')}" required><button class="btn" type="submit">${tr('Use')}</button></form>`)}
        ${opt('upload', 'From your computer', html`<form class="inline" id="e-file"><label class="btn ghost filebtn">${ic('clip')}<input class="vh" name="file" type="file" accept="image/png,image/jpeg,image/gif" required><span data-fname>${tr('Choose a picture')}</span></label><button class="btn" type="submit">${tr('Upload')}</button></form>`)}
      </div>
      <div class="sheet-b" data-pane="name" role="tabpanel" hidden>
        <p>${tr(artist ? 'Give this artist another name.' : 'Give this album or its tracks another name.')} ${tr('New scrobbles with the old spelling still end up here.')}</p>
        ${renameForm(kind, item.id, name)}
        ${artist ? '' : html`<h4 class="e-sub">${tr('Tracks')}</h4>${(item.tracks || []).map((t) => renameForm('track', t.id, t.title))}`}
      </div>
      <div class="sheet-b" data-pane="merge" role="tabpanel" hidden>
        <p>${tr(artist ? 'Is this the same artist as another one?' : 'Is this the same album as another one, for example the Deluxe Edition?')} ${tr('All listens move there, and so do new scrobbles with this spelling.')}</p>
        <label class="e-find">${ic('search')}<input class="field" id="e-q" placeholder="${tr(artist ? 'Search for the other artist' : 'Search for the other album')}" aria-label="${tr('Search for something to merge with')}" autocomplete="off"></label>
        <div class="list" id="e-hits" aria-live="polite"></div>
        ${!artist && item.tracks?.length > 1 ? html`<div id="e-tracks" role="group" aria-label="${tr('Tracks on this album')}"><h4 class="e-sub">${tr('Tracks on this album')}</h4><p>${tr('Are two of them the same? Choose both.')}</p>
          ${item.tracks.map((t) => html`<button class="row hit" type="button" data-track="${t.id}" aria-pressed="false"><span class="tkpick" aria-hidden="true">${ic('check')}</span><div class="meta"><div class="t">${t.title}</div></div><div class="r num">${t.count}×</div>${timed ? html`<div class="r num tklen">${dur(t.dur)}</div>` : ''}</button>`)}</div>` : ''}
        <div id="e-merged" hidden></div>
      </div>
      ${artist ? html`<form class="sheet-b" data-pane="split" id="e-split" role="tabpanel" hidden>
        <p>${tr('Are there several artists in this one name? Put each name on its own line. New scrobbles with this name are split too.')}</p>
        <textarea class="field" name="names" rows="4" aria-label="${tr('Names, one per line')}">${splitGuess(item.name).join('\n')}</textarea>
        <div><button class="btn" type="submit">${ic('copy')}${tr('Split')}</button></div></form>
      ${genrePane(item)}` : ''}
    </div>
  </div>`;
}

let dropKey;
/** Wires the panel. `refresh` redraws the page; `go` navigates. */
export function bindEdit(kind, item, { refresh, go }) {
  const box = $('#editbox');
  let closing, opener = null;
  const setInert = (on) => {
    document.querySelectorAll('#app > :not(#view)').forEach((el) => { el.inert = on; });
    const view = box.parentElement;
    if (view) [...view.children].forEach((el) => { if (el !== box) el.inert = on; });
  };
  const shut = () => {
    if (box.hidden || box.classList.contains('out')) return;
    setInert(false);
    box.style.pointerEvents = 'none';
    box.classList.add('out');
    closing = setTimeout(() => {
      box.hidden = true;
      box.style.pointerEvents = '';
      box.classList.remove('out');
      if (opener?.isConnected) opener.focus({ preventScroll: true });
      opener = null;
    }, matchMedia('(prefers-reduced-motion:reduce)').matches ? 0 : 160);
  };
  const tabs = box.querySelector('.seg');
  const selectTab = (b) => {
    activate(tabs, b);
    box.querySelectorAll('[data-pane]').forEach((x) => { x.hidden = x.dataset.pane !== b.dataset.etab; });
    if (b.dataset.etab !== 'merge') return;
    search();
    mergeList($('#e-merged'), { of: { kind, id: item.id }, head: html`<h4 class="e-sub">${tr('Merged into this')}</h4>`, done: () => { setInert(false); refresh(); } }).catch(() => { /* the search above still works */ });
  };
  $('#editbtn').addEventListener('click', () => {
    clearTimeout(closing);
    opener = $('#editbtn'); // not the focused element: while the window is still closing, that is its own close button
    box.style.pointerEvents = '';
    box.classList.remove('out');
    box.hidden = false;
    box.querySelectorAll('[data-track][aria-pressed=true]').forEach((b) => b.setAttribute('aria-pressed', 'false')); // chosen last time, and forgotten by now
    setInert(true);
    place(tabs, tabs); // the thumb can only be measured while the window is visible
    $('#e-close').focus({ preventScroll: true });
    suggest(sug, it);
  });
  const sug = box.querySelector('.sug'), it = { kind, id: item.id };
  $('#e-close').addEventListener('click', shut);
  const pick = box.querySelector('.filebtn input'), pickName = box.querySelector('[data-fname]'), pickEmpty = pickName.textContent;
  pick.addEventListener('change', () => { pickName.textContent = pick.files[0]?.name || pickEmpty; });
  box.addEventListener('click', (e) => { if (e.target === box) shut(); });
  const onKey = (e) => {
    if (!box.isConnected) { setInert(false); removeEventListener('keydown', onKey); return; }
    if (e.key === 'Escape' && !box.hidden && !document.querySelector('dialog[open]')) shut(); // a question on top closes first
  };
  dropKey?.(); // the previous artist or album page's handler
  addEventListener('keydown', onKey);
  const ctl = new AbortController(); // for what listens to the whole page
  dropKey = () => { removeEventListener('keydown', onKey); ctl.abort(); };
  tabs.addEventListener('click', (e) => {
    const b = e.target.closest('[data-etab]'); if (!b || b.classList.contains('on')) return;
    selectTab(b);
  });
  tabs.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    const btns = [...tabs.querySelectorAll('[data-etab]')];
    const i = btns.indexOf(document.activeElement);
    if (i < 0) return;
    e.preventDefault();
    const next = btns[(i + (e.key === 'ArrowRight' ? 1 : -1) + btns.length) % btns.length];
    next.focus();
    selectTab(next);
  });
  // Settings → Privacy may have pictures from a link switched off, also by the main user or on the server; the server checks it again
  let noLinks = false;
  linksOff().then((off) => {
    noLinks = off;
    if (!off) return;
    const form = box.querySelector('#e-url');
    form.closest('.e-opt').classList.add('off');
    box.querySelector('#e-urloff').hidden = false;
    [...form.elements].forEach((c) => { c.disabled = true; });
  });
  let busy = false;
  const call = async (fn, ok, after, btn) => { // with `btn` that button spins, then says "Saved"
    if (busy) return; // a double click must not send the request twice
    busy = true;
    const ctrls = [...box.querySelectorAll('.sheet-b button, .sheet-b input, .sheet-b textarea')].filter((c) => !c.disabled); // what is switched off stays off
    ctrls.forEach((c) => { c.disabled = true; });
    try { await (btn ? morph(btn, fn, tr('Saved')) : fn()); setInert(false); if (typeof ok === 'function') ok(); else toast(ok); await after(); }
    catch (err) { if (!(err instanceof AuthError)) toast(err.message); } // an expired login opens the login screen by itself
    finally { busy = false; ctrls.forEach((c) => { c.disabled = false; }); }
  };
  const path = `image/${kind}/${item.id}`;
  /** Saves a picture; one tap or drop replaces the old one, so it can be undone. */
  const picture = (body, btn) => {
    let undo;
    const back = () => api(path, { method: 'POST', body: { undo } }).then(() => { if (location.pathname === `/${kind}/${item.id}`) refresh(); }, (err) => { if (!(err instanceof AuthError)) toast(err.message); });
    return call(async () => { ({ undo } = await api(path, { method: 'POST', body })); }, () => toast(tr('Picture changed'), undo ? { action: [tr('Undo'), back] } : {}), refresh, btn);
  };
  bindSuggest(sug, () => it, (id) => picture({ suggestion: id }).finally(() => forgetSuggestions(kind, item.id)));
  const card = box.querySelector('.sheet-card');
  takePictures(card, { mark: card, ready: () => !box.hidden && !busy && !box.querySelector('[data-pane="img"]').hidden, noLinks: () => noLinks, give: (body) => picture(body), signal: ctl.signal });
  $('#e-search').addEventListener('click', () => call(() => api(path, { method: 'POST', body: { search: true } }), tr('New picture found'), refresh));
  $('#e-url').addEventListener('submit', (e) => { e.preventDefault(); picture({ url: e.target.url.value }, e.submitter); });
  $('#e-file').addEventListener('submit', (e) => { e.preventDefault(); picture(new FormData(e.target), e.submitter); }); // read the form before call() disables it: disabled fields are left out
  const visit = (to, gone) => { setInert(false); if (gone) movedPages.set(gone, to); if (location.pathname === to) refresh(); else go(to, gone); };
  // Merge tab: what may be the same comes first, typing replaces that with what was found
  const WHY = { name: () => tr(kind === 'artist' ? 'Same name' : 'Same title'), similar: () => tr(kind === 'artist' ? 'Similar name' : 'Similar title'), tracks: (r) => tr(r.same === 1 ? '1 track in common' : '{n} tracks in common', { n: r.same }) };
  const hit = (r) => html`<button class="row hit" type="button" data-into="${r.id}">${(kind === 'artist' ? avatar : sleeve)(r.id, r.title, r.image, 128)}<div class="meta"><div class="t">${r.title}</div><div class="s">${[r.why ? WHY[r.why](r) : '', r.sub, plural(r.count, 'listen', 'listens')].filter(Boolean).join(' · ')}</div></div></button>`;
  let t, seq = 0, hints = null;
  const search = async () => {
    const q = $('#e-q').value.trim(), mine = ++seq, typed = q.length >= 2;
    let rows = [];
    try { rows = typed ? (await api(`${kind}s?limit=6&q=${encodeURIComponent(q)}`)).filter((r) => r.id !== item.id) : hints || (hints = await api(`merge/${kind}/${item.id}/suggestions`)); } catch { return; }
    if (mine !== seq || !$('#e-hits')) return; // a slower earlier answer must not replace a newer one
    $('#e-hits').innerHTML = (rows.length ? html`${typed ? '' : html`<h4 class="e-sub">${tr('Suggestions')}</h4>`}${rows.map(hit)}`
      : typed ? html`<div class="empty">${tr('No results found.')}</div>` : html`<p>${tr(kind === 'artist' ? 'No artist found that looks the same. You can search for one above.' : 'No album found that looks the same. You can search for one above.')}</p>`).__raw;
  };
  $('#e-q').addEventListener('input', () => { clearTimeout(t); t = setTimeout(search, 200); });
  $('#e-hits').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-into]'); if (!b) return;
    b.disabled = true; // a double click must not ask twice
    await mergeInto(kind, item.id, Number(b.dataset.into), visit);
    b.disabled = false;
  });
  let asking = false;
  $('#e-tracks')?.addEventListener('click', async (e) => { // the second one you choose asks what stays
    const b = e.target.closest('[data-track]'); if (!b || asking) return;
    const press = (x, on) => x.setAttribute('aria-pressed', String(on));
    press(b, b.getAttribute('aria-pressed') !== 'true');
    const two = [...$('#e-tracks').querySelectorAll('[aria-pressed=true]')]; if (two.length < 2) return;
    asking = true;
    if (!(await mergeInto('track', Number(two[0].dataset.track), Number(two[1].dataset.track), () => visit(`/album/${item.id}`)))) press(b, false); // cancelled: the first one stays chosen
    asking = false;
  });
  box.querySelector('[data-pane="name"]').addEventListener('submit', (e) => {
    const f = e.target.closest('.e-name'); if (!f) return;
    e.preventDefault();
    const name = f.elements.name.value.trim();
    if (!name || name === f.dataset.was) { nudge(e.submitter || f.querySelector('[type=submit]'), tr('Enter a new name')); return; }
    call(() => api(`${f.dataset.kind}s/${f.dataset.id}/rename`, { method: 'POST', body: { name } }), tr('Renamed'), refresh, e.submitter);
  });
  if (kind === 'artist') bindGenrePane(item, (body, ok, btn) => call(() => api(`artists/${item.id}/genres`, { method: 'POST', body }), ok, refresh, btn));
  $('#e-split')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const names = e.target.names.value.split('\n').map((s) => s.trim()).filter(Boolean);
    if (names.length < 2 || names.length > 8) { nudge(e.submitter || e.target.querySelector('[type=submit]'), tr('Put 2 to 8 names on their own lines')); return; } // check first, ask for confirmation after
    if (!(await confirmModal(tr('Split "{a}" into: {b}?', { a: item.name, b: names.join(', ') }), { okLabel: tr('Split') }))) return;
    call(() => api(`artists/${item.id}/split`, { method: 'POST', body: { names } }), tr('Split'), () => go('/artists'));
  });
}
