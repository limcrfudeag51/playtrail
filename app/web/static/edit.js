// "Edit" on artist and album pages: change the picture, rename, merge or split artists.
import { html, api, forget, esc, AuthError, plural, toast, confirmModal, sleeve, avatar, morph, nudge } from './lib.js';
import { ic } from './app.js';
import { seg, place, activate } from './seg.js';
import { tr } from './i18n.js';

const $ = (s) => document.querySelector(s);

/** Names inside a combined artist such as "A, B" or "A & B". */
export const splitGuess = (name) => name.split(/,\s+|\s+&\s+|\s+(?:feat\.?|ft\.?)\s+/i).map((s) => s.trim()).filter(Boolean);

export const editButton = () => html`<button class="btn ghost" id="editbtn" type="button"><svg class="i br" aria-hidden="true" viewBox="0 0 24 24"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m13.5 6.5 4 4"/></svg>${tr('Edit')}</button>`;

/** One name with its own Save button; `data-was` is the name it has now. */
const renameForm = (kind, id, name) => html`<form class="inline e-name" data-kind="${kind}" data-id="${id}" data-was="${name}"><input class="field" name="name" value="${name}" maxlength="120" required aria-label="${tr('New name for {x}', { x: name })}" autocomplete="off"><button class="${kind === 'track' ? 'btn ghost' : 'btn'}" type="submit">${tr('Save')}</button></form>`;

export function editPanel(kind, item) {
  const artist = kind === 'artist', name = item.name || item.title;
  const tabs = [['img', tr('Picture')], ['name', tr('Name')], ['merge', tr('Merge')], ...(artist ? [['split', tr('Split')]] : [])];
  const opt = (icon, title, body) => html`<div class="e-opt"><span class="cic">${ic(icon)}</span><div><h4>${tr(title)}</h4>${body}</div></div>`;
  return html`<div class="sheet" id="editbox" hidden role="dialog" aria-modal="true" aria-labelledby="editTitle">
    <div class="sheet-card">
      <div class="sheet-h e-head">${artist ? avatar(item.id, name, item.image) : sleeve(item.id, name, item.image)}<div><small>${tr(artist ? 'Edit artist' : 'Edit album')}</small><h2 id="editTitle">${name}</h2></div>
        <button class="ibtn" id="e-close" type="button" aria-label="${tr('Close')}">${ic('close')}</button></div>
      ${seg(tabs, 'img', { attr: 'data-etab', label: tr('Edit options') })}
      <div class="sheet-b" data-pane="img" role="tabpanel">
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
      </div>
      ${artist ? html`<form class="sheet-b" data-pane="split" id="e-split" role="tabpanel" hidden>
        <p>${tr('Are there several artists in this one name? Put each name on its own line. New scrobbles with this name are split too.')}</p>
        <textarea class="field" name="names" rows="4" aria-label="${tr('Names, one per line')}">${splitGuess(item.name).join('\n')}</textarea>
        <div><button class="btn" type="submit">${ic('copy')}${tr('Split')}</button></div></form>` : ''}
    </div>
  </div>`;
}

/** Merges once the toast goes away, so "Undo" can still stop it. Closing the tab sends it right away. */
function laterMerge(path, into, msg, after) {
  let sent = false;
  const send = (keepalive = false) => {
    if (sent) return;
    sent = true;
    removeEventListener('pagehide', onHide);
    if (keepalive) { forget(); fetch('/api/v1/' + path, { method: 'POST', keepalive: true, credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-Playtrail': '1' }, body: JSON.stringify({ into }) }); return; }
    api(path, { method: 'POST', body: { into } }).then(after, (err) => { if (!(err instanceof AuthError)) toast(err.message); });
  };
  const onHide = () => send(true);
  addEventListener('pagehide', onHide);
  toast(msg, { action: [tr('Undo'), () => { sent = true; removeEventListener('pagehide', onHide); toast(tr('Not merged')); }], onDrop: () => send() });
}

let dropKey;
/** Wires the panel. `refresh` redraws the page; `go` navigates. */
export function bindEdit(kind, item, { refresh, go }) {
  const box = $('#editbox');
  let closing, opener = null;
  const setInert = (on) => {
    document.querySelectorAll('#app > .top, #app > .tabbar').forEach((el) => { el.inert = on; });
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
  };
  $('#editbtn').addEventListener('click', () => {
    clearTimeout(closing);
    opener = $('#editbtn'); // not the focused element: while the window is still closing, that is its own close button
    box.style.pointerEvents = '';
    box.classList.remove('out');
    box.hidden = false;
    setInert(true);
    place(tabs, tabs); // the thumb can only be measured while the window is visible
    $('#e-close').focus({ preventScroll: true });
  });
  $('#e-close').addEventListener('click', shut);
  const pick = box.querySelector('.filebtn input'), pickName = box.querySelector('[data-fname]'), pickEmpty = pickName.textContent;
  pick.addEventListener('change', () => { pickName.textContent = pick.files[0]?.name || pickEmpty; });
  box.addEventListener('click', (e) => { if (e.target === box) shut(); });
  const onKey = (e) => {
    if (!box.isConnected) { setInert(false); removeEventListener('keydown', onKey); return; }
    if (e.key === 'Escape' && !box.hidden) shut();
  };
  dropKey?.(); // the previous artist or album page's handler
  addEventListener('keydown', onKey);
  dropKey = () => removeEventListener('keydown', onKey);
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
  api('privacy').then((p) => {
    const s = p.services.find((x) => x.id === 'link'), form = box.querySelector('#e-url');
    if (!p.offline && !p.by && !s.by && s.on) return;
    form.closest('.e-opt').classList.add('off');
    box.querySelector('#e-urloff').hidden = false;
    [...form.elements].forEach((c) => { c.disabled = true; });
  }).catch(() => {}); // not known: the option stays, and the server says so when it is off
  let busy = false;
  const call = async (fn, ok, after, btn) => { // with `btn` that button spins, then says "Saved"
    if (busy) return; // a double click must not send the request twice
    busy = true;
    const ctrls = [...box.querySelectorAll('.sheet-b button, .sheet-b input, .sheet-b textarea')].filter((c) => !c.disabled); // what is switched off stays off
    ctrls.forEach((c) => { c.disabled = true; });
    try { await (btn ? morph(btn, fn, tr('Saved')) : fn()); setInert(false); toast(ok); await after(); }
    catch (err) { if (!(err instanceof AuthError)) toast(err.message); } // an expired login opens the login screen by itself
    finally { busy = false; ctrls.forEach((c) => { c.disabled = false; }); }
  };
  const path = `image/${kind}/${item.id}`;
  $('#e-search').addEventListener('click', () => call(() => api(path, { method: 'POST', body: { search: true } }), tr('New picture found'), refresh));
  $('#e-url').addEventListener('submit', (e) => { e.preventDefault(); call(() => api(path, { method: 'POST', body: { url: e.target.url.value } }), tr('Picture changed'), refresh, e.submitter); });
  $('#e-file').addEventListener('submit', (e) => { e.preventDefault(); const body = new FormData(e.target); call(() => api(path, { method: 'POST', body }), tr('Picture changed'), refresh, e.submitter); }); // read the form before call() disables it: disabled fields are left out
  const label = item.name || item.title;
  let t, seq = 0;
  $('#e-q').addEventListener('input', (e) => {
    clearTimeout(t);
    t = setTimeout(async () => {
      const q = e.target.value.trim(), mine = ++seq;
      let rows = [];
      try { rows = q.length < 2 ? [] : (await api(`${kind}s?limit=6&q=${encodeURIComponent(q)}`)).filter((r) => r.id !== item.id); } catch { return; }
      if (mine !== seq) return; // a slower earlier answer must not replace a newer one
      $('#e-hits').innerHTML = rows.length
        ? rows.map((r) => `<button class="row hit" type="button" data-into="${r.id}"><div class="meta"><div class="t">${esc(r.title)}</div><div class="s">${r.sub ? esc(r.sub) + ' · ' : ''}${plural(r.count, 'play', 'plays')} · ${tr('merge')}</div></div></button>`).join('')
        : (q.length >= 2 ? `<div class="empty">${tr('No results found.')}</div>` : '');
    }, 200);
  });
  $('#e-hits').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-into]'); if (!b) return;
    const name = b.querySelector('.t').textContent;
    if (!(await confirmModal(tr('Merge "{a}" into "{b}"?', { a: label, b: name }), { okLabel: tr('Merge'), danger: true }))) return;
    shut();
    laterMerge(`${kind}s/${item.id}/merge`, Number(b.dataset.into), tr('Merged "{a}" into "{b}"', { a: label, b: name }), () => {
      if (location.pathname === `/${kind}/${item.id}`) go(`/${kind}/` + b.dataset.into); // only if they are still looking at what is gone
    });
  });
  box.querySelector('[data-pane="name"]').addEventListener('submit', (e) => {
    const f = e.target.closest('.e-name'); if (!f) return;
    e.preventDefault();
    const name = f.elements.name.value.trim();
    if (!name || name === f.dataset.was) { nudge(e.submitter || f.querySelector('[type=submit]'), tr('Enter a new name')); return; }
    call(() => api(`${f.dataset.kind}s/${f.dataset.id}/rename`, { method: 'POST', body: { name } }), tr('Renamed'), refresh, e.submitter);
  });
  $('#e-split')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const names = e.target.names.value.split('\n').map((s) => s.trim()).filter(Boolean);
    if (names.length < 2 || names.length > 8) { nudge(e.submitter || e.target.querySelector('[type=submit]'), tr('Put 2 to 8 names on their own lines')); return; } // check first, ask for confirmation after
    if (!(await confirmModal(tr('Split "{a}" into: {b}?', { a: item.name, b: names.join(', ') }), { okLabel: tr('Split') }))) return;
    call(() => api(`artists/${item.id}/split`, { method: 'POST', body: { names } }), tr('Split'), () => go('/artists'));
  });
}
