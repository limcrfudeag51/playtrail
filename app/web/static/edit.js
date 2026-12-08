// "Edit" on artist and album pages: change the picture, merge or split artists.
import { html, api, esc, AuthError, plural, toast, confirmModal } from './lib.js';
import { seg, place, activate } from './seg.js';

const $ = (s) => document.querySelector(s);

/** Names inside a combined artist such as "A, B" or "A & B". */
export const splitGuess = (name) => name.split(/,\s+|\s+&\s+|\s+(?:feat\.?|ft\.?)\s+/i).map((s) => s.trim()).filter(Boolean);

export const editButton = () => html`<button class="btn ghost" id="editbtn" type="button"><svg class="i br" aria-hidden="true" viewBox="0 0 24 24"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m13.5 6.5 4 4"/></svg>Edit</button>`;

export function editPanel(kind, item) {
  const artist = kind === 'artist';
  const tabs = [['img', 'Picture'], ['merge', 'Merge'], ...(artist ? [['split', 'Split']] : [])];
  return html`<div class="sheet" id="editbox" hidden role="dialog" aria-modal="true" aria-labelledby="editTitle">
    <div class="sheet-card">
      <div class="sheet-h"><h2 id="editTitle">${item.name || item.title}</h2><button class="ibtn" id="e-close" type="button" aria-label="Close"><svg class="i" aria-hidden="true" viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg></button></div>
      ${seg(tabs, 'img', { attr: 'data-etab', label: 'Edit options' })}
      <div class="sheet-b" data-pane="img" role="tabpanel">
        <button class="btn ghost" id="e-search" type="button">Search again</button>
        <form class="inline" id="e-url"><input class="field" name="url" type="url" placeholder="Paste a link to a picture" aria-label="Link to a picture" required><button class="btn" type="submit">Use</button></form>
        <form class="inline" id="e-file"><input class="field" name="file" type="file" accept="image/png,image/jpeg,image/gif" aria-label="File" required><button class="btn" type="submit">Upload</button></form>
      </div>
      <div class="sheet-b" data-pane="merge" role="tabpanel" hidden>
        <p>${artist ? 'Is this the same artist as another one?' : 'Is this the same album as another one, for example the Deluxe Edition?'} All listens move there, and so do new scrobbles with this spelling.</p>
        <input class="field" id="e-q" placeholder="${artist ? 'Search for the other artist' : 'Search for the other album'}" aria-label="Search for something to merge with" autocomplete="off">
        <div class="list" id="e-hits" aria-live="polite"></div>
      </div>
      ${artist ? html`<form class="sheet-b" data-pane="split" id="e-split" role="tabpanel" hidden>
        <p>Are there several artists in this one name? Put each name on its own line. New scrobbles with this name are split too.</p>
        <textarea class="field" name="names" rows="3" aria-label="Names, one per line">${splitGuess(item.name).join('\n')}</textarea>
        <div><button class="btn" type="submit">Split</button></div></form>` : ''}
    </div>
  </div>`;
}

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
    box.classList.add('out');
    closing = setTimeout(() => {
      box.hidden = true;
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
    box.classList.remove('out');
    box.hidden = false;
    setInert(true);
    place(tabs, tabs); // the thumb can only be measured while the window is visible
    $('#e-close').focus({ preventScroll: true });
  });
  $('#e-close').addEventListener('click', shut);
  box.addEventListener('click', (e) => { if (e.target === box) shut(); });
  const onKey = (e) => {
    if (!box.isConnected) { setInert(false); removeEventListener('keydown', onKey); return; }
    if (e.key === 'Escape' && !box.hidden) shut();
  };
  addEventListener('keydown', onKey);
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
  let busy = false;
  const call = async (fn, ok, after) => {
    if (busy) return; // a double click must not send the request twice
    busy = true;
    const ctrls = [...box.querySelectorAll('.sheet-b button, .sheet-b input, .sheet-b textarea')];
    ctrls.forEach((c) => { c.disabled = true; });
    try { await fn(); setInert(false); toast(ok); await after(); }
    catch (err) { if (!(err instanceof AuthError)) toast(err.message); } // an expired login opens the login screen by itself
    finally { busy = false; ctrls.forEach((c) => { c.disabled = false; }); }
  };
  const path = `image/${kind}/${item.id}`;
  $('#e-search').addEventListener('click', () => call(() => api(path, { method: 'POST', body: { search: true } }), 'New picture found', refresh));
  $('#e-url').addEventListener('submit', (e) => { e.preventDefault(); call(() => api(path, { method: 'POST', body: { url: e.target.url.value } }), 'Picture changed', refresh); });
  $('#e-file').addEventListener('submit', (e) => { e.preventDefault(); const body = new FormData(e.target); call(() => api(path, { method: 'POST', body }), 'Picture changed', refresh); }); // read the form before call() disables it: disabled fields are left out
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
        ? rows.map((r) => `<button class="row hit" type="button" data-into="${r.id}"><div class="meta"><div class="t">${esc(r.title)}</div><div class="s">${r.sub ? esc(r.sub) + ' · ' : ''}${plural(r.count, 'play', 'plays')} · merge</div></div></button>`).join('')
        : (q.length >= 2 ? '<div class="empty">No results found.</div>' : '');
    }, 200);
  });
  $('#e-hits').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-into]'); if (!b) return;
    const name = b.querySelector('.t').textContent;
    if (!(await confirmModal(`Merge "${label}" into "${name}"? This can't be undone.`, { okLabel: 'Merge', danger: true }))) return;
    call(() => api(`${kind}s/${item.id}/merge`, { method: 'POST', body: { into: Number(b.dataset.into) } }), 'Merged', () => go(`/${kind}/` + b.dataset.into));
  });
  $('#e-split')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const names = e.target.names.value.split('\n').map((s) => s.trim()).filter(Boolean);
    if (names.length < 2 || names.length > 8) { toast('Put 2 to 8 names on their own lines'); return; } // check first, ask for confirmation after
    if (!(await confirmModal(`Split "${item.name}" into: ${names.join(', ')}?`, { okLabel: 'Split' }))) return;
    call(() => api(`artists/${item.id}/split`, { method: 'POST', body: { names } }), 'Split', () => go('/artists'));
  });
}
