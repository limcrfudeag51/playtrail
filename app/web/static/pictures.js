// Settings → Library → Pictures: choose a picture for everything that has none (or has the wrong one), one after the other.
// The suggestions are also in the Edit window (edit.js). They come from this server; the browser never contacts the sources.
import { html, raw, api, AuthError, fmtNum, plural, toast, sleeve, avatar, nudge } from './lib.js';
import { dropZone } from './drop.js';
import { tr } from './i18n.js';
import { ic, empty, reduced, reveal } from './ui.js';
import { seg, place, activate } from './seg.js';
import { logo, logoMode } from './apps.js';

const SOURCE = { navidrome: 'Navidrome', spotify: 'Spotify', caa: 'Cover Art Archive', deezer: 'Deezer', itunes: 'Apple Music', lastfm: 'Last.fm' };
/** Where a suggestion comes from: a small logo on the picture, drawn or original as chosen in Settings → Display; the name is in the tooltip and the label of the button. */
const origin = (from) => html`<span class="sg-from" aria-hidden="true">${from === SOURCE.caa ? ic('image') : raw(logo(from, 'i ap', logoMode() === 'real'))}</span>`;
const PAGE = 60;
const keyOf = (it) => `${it.kind}/${it.id}`;
const small = (id) => `/api/v1/images/suggested/${encodeURIComponent(id)}`;

/* what was found, so the next item is there right away; an answer is only kept while this window is used */
const found = new Map();
function look(it) {
  const k = keyOf(it);
  if (!found.has(k)) {
    const p = api(`image/${k}/suggestions`);
    found.set(k, p);
    p.catch(() => found.delete(k));
  }
  return found.get(k);
}

export const suggestBox = html`<div class="sug" role="group" aria-label="${tr('Suggestions')}"></div>`;

/** Fills a .sug box with pictures to choose from. Resolves true once they are there, false when the box shows something else by now. */
export async function suggest(box, it) {
  const mine = box.sugFor = Symbol(), round = it.kind === 'artist' ? ' round' : '';
  const put = (markup) => { box.innerHTML = markup.__raw; };
  put(html`${Array.from({ length: 8 }, () => html`<span class="sg${round}" aria-hidden="true"><span class="sk"></span></span>`)}`);
  box.setAttribute('aria-busy', 'true');
  let r;
  try { r = await look(it); } catch (e) {
    if (box.sugFor !== mine || e instanceof AuthError) return false;
    put(html`<p class="sg-none">${e.message} <button type="button" class="btn ghost" data-again>${tr('Try again')}</button></p>`);
    return false;
  } finally { if (box.sugFor === mine) box.removeAttribute('aria-busy'); }
  if (box.sugFor !== mine) return false;
  const none = r.off ? tr('Searching online is switched off in Settings → Privacy.') : r.partly ? tr('Nothing found, but not every source answered.') : tr('Nothing found. Use a link or a picture of your own.');
  const own = r.library === 'none' ? html`<p class="sg-none">${tr('Navidrome has no cover for this album.')}</p>` : r.library === 'failed' ? html`<p class="sg-none">${tr('Navidrome did not answer.')}</p>` : '';
  put(r.items.length
    ? html`${r.items.map((s) => { const what = [s.title, s.artist].filter(Boolean).join(' · '), from = SOURCE[s.source] || s.source;
      return html`<button type="button" class="sg${round}" data-sg="${s.id}" title="${from}: ${what}" aria-label="${tr('Use {x}', { x: `${what}, ${from}` })}"><span class="sg-p"><img src="${small(s.id)}" alt="" decoding="async">${origin(from)}</span><span class="t">${s.title}</span>${s.artist ? html`<span class="s">${s.artist}</span>` : ''}</button>`; })}${r.partly && !r.items.some((s) => s.sure) ? html`<p class="sg-none">${tr('Not every source answered.')} <button type="button" class="btn ghost" data-again>${tr('Try again')}</button></p>` : ''}${own}`
    : html`<p class="sg-none">${none}${r.partly ? html` <button type="button" class="btn ghost" data-again>${tr('Try again')}</button>` : ''}</p>${own}`);
  return true;
}

/** Clicks and arrow keys in a .sug box; pick gets the id of the suggestion and its button. */
export function bindSuggest(box, item, pick) {
  box.addEventListener('click', (e) => {
    const b = e.target.closest('[data-sg]');
    if (b) pick(b.dataset.sg, b);
    else if (e.target.closest('[data-again]')) { found.delete(keyOf(item())); suggest(box, item()); }
  });
  box.addEventListener('keydown', (e) => {
    const all = [...box.querySelectorAll('[data-sg]')], i = all.indexOf(document.activeElement);
    const cols = all.filter((b) => b.offsetTop === all[0].offsetTop).length;
    const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: cols, ArrowUp: -cols }[e.key];
    if (i < 0 || !step) return;
    e.preventDefault();
    all[i + step]?.focus();
  });
}
export const forgetSuggestions = (kind, id) => found.delete(`${kind}/${id}`);

/** Whether pictures from a link are allowed (Settings → Privacy); the server checks it again. */
/** Paste or drop a picture, or a link to one, anywhere in window `box`; ready() says whether it may. give(body, file) saves it.
 *  Returns the same for a chosen file and a typed link; link() is false when the text is not one. */
export function takePictures(box, { mark, ready, noLinks, give, signal }) {
  const file = (f) => {
    if (!f || !ready()) return;
    if (!/^image\/(png|jpeg|gif)$/.test(f.type)) { toast(tr('Choose a JPEG, PNG or GIF')); return; }
    const body = new FormData(); body.append('file', f);
    give(body, f);
  };
  const link = (text) => {
    if (!ready() || !/^https?:\/\/\S+$/i.test(text)) return false;
    if (noLinks()) toast(tr('Pictures from a link are switched off in Settings → Privacy.')); else give({ url: text });
    return true;
  };
  document.addEventListener('paste', (e) => {
    if (!box.isConnected || !ready()) return;
    const f = [...(e.clipboardData?.files || [])].find((x) => x.type.startsWith('image/'));
    if (f) { e.preventDefault(); file(f); } else if (!e.target.matches?.('input, textarea') && link((e.clipboardData?.getData('text/plain') || '').trim())) e.preventDefault();
  }, { signal });
  dropZone(box, { mark, text: 'Drop your picture here', ready, links: true, signal, drop: (dt) => {
    if (dt.files[0]) file(dt.files[0]); else link(dt.getData('text/uri-list').split('\n').find((l) => l && !l.startsWith('#'))?.trim() || '');
  } });
  return { file, link };
}

export const linksOff = () => api('privacy').then((p) => { const s = p.services.find((x) => x.id === 'link'); return Boolean(p.offline || p.by || s.by || !s.on); }, () => false);

const art = (it, size) => (it.kind === 'artist' ? avatar(it.id, it.title, it.image, size) : sleeve(it.id, it.title, it.image, size));
const row = (it) => html`<button type="button" class="pi" data-k="${keyOf(it)}" tabindex="-1">${art(it)}<span class="meta"><span class="t">${it.title}</span><span class="s">${it.kind === 'artist' ? tr('Artist') : it.sub || tr('Album')}</span></span></button>`;

let left = null; // how the window stood when you went to look at the page of an artist or album
/** Back from that page. Only for that same step in the browser history, not when you open Settings again later. */
export function picturesLeft() { const l = left; left = null; return l && l.i === history.state?.i ? l : null; }

/** Opens the window. `all` starts with everything instead of what is missing; `done` runs after closing when something changed.
 *  `at`: back from a page. The window then stands there at once as it was (`had`, `sum`, `top`), so the picture can fly back into it (app.js). */
export function openPictures({ all = false, done, at = null, q = '', had = [], sum = 0, top = 0 } = {}) {
  const box = document.createElement('div'), opener = at ? document.getElementById('imgpick') : document.activeElement, step = history.state?.i, app = document.getElementById('app');
  box.className = 'sheet pics' + (at ? ' here' : ''); box.id = 'picbox';
  box.setAttribute('role', 'dialog'); box.setAttribute('aria-modal', 'true'); box.setAttribute('aria-labelledby', 'picTitle');
  box.innerHTML = html`<div class="sheet-card" data-view="list">
    <div class="sheet-h"><h2 id="picTitle">${tr('Pictures')}</h2>${seg([['missing', tr('Missing')], ['all', tr('All')]], all ? 'all' : 'missing', { attr: 'data-show', label: tr('Which pictures') })}<button class="ibtn" type="button" data-close aria-label="${tr('Close')}">${ic('close')}</button></div>
    <div class="pic-c"><div class="pic-l"><label class="e-find">${ic('search')}<input class="field" type="search" placeholder="${tr('Search for an artist or album')}" aria-label="${tr('Search for an artist or album')}" autocomplete="off" enterkeyhint="search"></label>
      <p class="pic-n" aria-live="polite"></p><div class="pic-list"></div></div>
    <div class="pic-d"></div></div></div>`.__raw;
  document.body.append(box);
  const card = box.firstElementChild, list = box.querySelector('.pic-list'), detail = box.querySelector('.pic-d'), count = box.querySelector('.pic-n'), search = box.querySelector('.e-find input'), tabs = box.querySelector('.seg');
  app.inert = true;
  place(tabs, tabs);

  let items = [], total = 0, cur = null, asked = 0, more = false, changed = false, noLinks = false;
  const undos = [], waiting = new Set(); // choices the server is still working on; the list must not bring them back
  const wide = () => matchMedia('(min-width:761px)').matches;
  const rowOf = (it) => [...list.children].find((el) => el.dataset.k === keyOf(it) && !el.classList.contains('leaving'));
  const says = () => { count.textContent = all ? '' : total ? tr('{n} without a picture', { n: fmtNum(total) }) : ''; };

  async function load(fresh = false) {
    if (more && !fresh) return;
    more = true;
    const mine = fresh ? ++asked : asked, q = search.value.trim();
    try {
      const r = await api(`images/items?limit=${PAGE}&offset=${fresh ? 0 : items.length}${all ? '&all' : ''}${q ? '&q=' + encodeURIComponent(q) : ''}`);
      if (mine !== asked || !box.isConnected) return;
      const known = new Set(fresh ? [] : items.map(keyOf)), add = r.items.filter((it) => !known.has(keyOf(it)) && !waiting.has(keyOf(it)));
      items = fresh ? add : [...items, ...add];
      total = Math.max(all ? r.total : r.total - r.items.filter((it) => waiting.has(keyOf(it))).length, items.length);
      end.remove();
      if (fresh) { list.innerHTML = ''; list.scrollTop = 0; }
      list.insertAdjacentHTML('beforeend', html`${add.map(row)}`.__raw);
      if (items.length < total && r.items.length) { list.append(end); eye.unobserve(end); eye.observe(end); }
      if (fresh && !items.length) list.innerHTML = html`<p class="empty">${tr(q ? 'No results found.' : 'Everything has a picture.')}</p>`.__raw;
      says();
      if (fresh) { if (wide() || !items.length) show(items[0] || null); else mark(null); }
    } catch (e) {
      if (mine === asked && !(e instanceof AuthError)) list.insertAdjacentHTML('beforeend', html`<p class="empty">${e.message}</p>`.__raw);
    } finally { if (mine === asked) more = false; }
  }
  const end = document.createElement('i');
  end.className = 'pic-end';
  const eye = new IntersectionObserver((es) => { if (es.some((x) => x.isIntersecting)) load(); }, { root: list, rootMargin: '400px' });

  function mark(it) {
    cur = it;
    list.querySelectorAll('.pi').forEach((el) => { el.classList.remove('on'); el.removeAttribute('aria-current'); el.tabIndex = -1; });
    const el = it ? rowOf(it) : list.querySelector('.pi');
    if (!el) return;
    el.tabIndex = 0;
    if (it) { el.classList.add('on'); el.setAttribute('aria-current', 'true'); el.scrollIntoView({ block: 'nearest' }); }
  }

  /** Shows one item with its suggestions. focus: the keyboard was in the item before, so it goes along. */
  async function show(it, focus = false) {
    mark(it);
    if (!it) {
      detail.innerHTML = (search.value.trim() ? '' : all ? empty('image', 'Nothing here yet') : empty('image', 'Everything has a picture.', 'Under All you can replace one that is wrong.')).__raw || '';
      view('list');
      if (focus) search.focus();
      return;
    }
    detail.innerHTML = html`<div class="pic-s"><div class="pic-h"><button type="button" class="ibtn pic-back" aria-label="${tr('Back to the list')}">${ic('back')}</button><a class="pic-a" href="/${it.kind}/${it.id}" tabindex="-1" aria-hidden="true" draggable="false">${art(it, 300)}</a><div class="meta"><h3 tabindex="-1"><a href="/${it.kind}/${it.id}">${it.title}</a></h3><p>${it.artistId ? html`<a class="by" data-artist="${it.artistId}" href="/artist/${it.artistId}">${it.sub}</a> · ` : ''}${plural(it.count, 'listen', 'listens')}</p></div></div>
      ${suggestBox}
      <div class="pic-own"><form class="inline"><input class="field" name="url" type="url" placeholder="${tr('Paste a link to a picture')}" aria-label="${tr('Link to a picture')}" required ${noLinks ? 'disabled' : ''}><button class="btn ghost" type="submit" ${noLinks ? 'disabled' : ''}>${tr('Use')}</button></form>
        <label class="btn ghost filebtn"><input class="vh" type="file" accept="image/png,image/jpeg,image/gif">${ic('upload')}<span>${tr('Choose a file')}</span></label></div>
      <p class="pic-tip">${tr(noLinks ? 'Pictures from a link are switched off in Settings → Privacy.' : 'You can also paste a picture or drop it here.')}</p></div>
      <div class="pic-f">${it.image ? '' : html`<button type="button" class="btn ghost" data-keep>${tr('Keep it like this')}</button>`}<button type="button" class="btn ghost" data-skip>${tr('Skip')}${ic('next')}</button></div>`.__raw;
    if (focus) detail.querySelector('h3').focus({ preventScroll: true });
    const sug = detail.querySelector('.sug');
    bindSuggest(sug, () => it, (id, b) => use(it, { suggestion: id }, b.querySelector('.sg-p>img')?.src));
    if (!await suggest(sug, it) || cur !== it) return;
    if (focus && detail.contains(document.activeElement)) sug.querySelector('[data-sg]')?.focus({ preventScroll: true });
    const next = after(it); // looked up while you choose this one
    if (next) look(next).then((r) => r.items.forEach((s) => { new Image().src = small(s.id); }), () => {});
  }
  const view = (v) => { card.dataset.view = v; };
  const after = (it) => { const i = items.indexOf(it); return items[i + 1] || (i > 0 ? items[0] : null); };

  function leave(it) { // the item is done: the rows below it move up
    const i = items.indexOf(it), el = rowOf(it);
    if (i < 0) return;
    items.splice(i, 1); total--; says();
    if (!el) return;
    el.classList.add('leaving');
    if (reduced()) { el.remove(); return; }
    el.style.height = el.offsetHeight + 'px'; void el.offsetHeight;
    el.classList.add('go');
    setTimeout(() => el.remove(), 320);
  }
  function comeBack(it, at) {
    list.querySelector('.empty')?.remove();
    const here = items.find((x) => keyOf(x) === keyOf(it));
    if (here) { Object.assign(here, it); it = here; rowOf(it)?.replaceWith(node(it)); } else {
      items.splice(Math.min(at, items.length), 0, it); total++; says();
      const next = items[items.indexOf(it) + 1], el = next && rowOf(next);
      if (el) el.before(node(it)); else if (end.isConnected) end.before(node(it)); else list.append(node(it));
    }
    show(it, true); view('item');
  }
  const node = (it) => { const t = document.createElement('template'); t.innerHTML = row(it).__raw; return t.content.firstElementChild; };

  /** Saves a choice. The next item opens at once; when saving fails this one comes back. */
  async function use(it, body, picture = '') {
    const k = keyOf(it), at = items.indexOf(it), was = { ...it }, keep = Boolean(body.keep), focus = detail.contains(document.activeElement);
    if (waiting.has(k)) return;
    waiting.add(k);
    const next = after(it);
    if (all) { if (!keep && picture) rowOf(it)?.querySelector('.sl,.av')?.insertAdjacentHTML('beforeend', html`<img src="${picture}" alt="">`.__raw); } else leave(it);
    show(next, focus);
    if (next) view('item');
    try {
      const r = await api('image/' + k, { method: 'POST', body });
      changed = true; found.delete(k);
      if (all) { it.image = r.image || ''; rowOf(it)?.replaceWith(node(it)); if (cur) mark(cur); }
      const undo = async () => {
        const n = undos.indexOf(undo);
        if (n < 0) return;
        undos.splice(n, 1);
        try {
          const back = await api('image/' + k, { method: 'POST', body: { undo: r.undo } });
          if (box.isConnected) comeBack({ ...was, image: back.image }, at); else done?.();
        } catch (e) { if (!(e instanceof AuthError)) toast(e.message); }
      };
      undos.push(undo);
      toast(tr(keep ? '"{x}" keeps the drawn cover' : 'New picture for "{x}"', { x: it.title }), { action: [tr('Undo'), undo] });
    } catch (e) {
      found.delete(k);
      if (e instanceof AuthError) return;
      toast(`${it.title}: ${e.message}`);
      if (box.isConnected) { waiting.delete(k); comeBack(was, at); }
    } finally { waiting.delete(k); }
  }
  /** To the page of an artist or album. The window stays on screen until that page is there: its picture flies along (render() in app.js takes the window away). */
  function leaveFor() {
    left = { i: step, all, q: search.value, at: cur, had: items, sum: total, top: list.scrollTop };
    ctl.abort(); eye.disconnect(); app.inert = false;
  }
  /** Back in the window: what changed meanwhile, without moving what is on screen. */
  async function renew() {
    const mine = asked, n = items.length, r = await api(`images/items?limit=${Math.min(Math.max(n, PAGE), 200)}&offset=0${all ? '&all' : ''}${q ? '&q=' + encodeURIComponent(q) : ''}`);
    if (mine !== asked || more || waiting.size || items.length !== n || !box.isConnected) return; // you are busy already
    const old = new Map(items.map((it) => [keyOf(it), it])), same = r.total === total && JSON.stringify(r.items) === JSON.stringify(items.slice(0, r.items.length)), was = items.indexOf(cur), image = cur?.image || '';
    if (same) return;
    const now = r.items.map((it) => { const o = old.get(keyOf(it)); if (o) delete o.image; return o ? Object.assign(o, it) : it; }), seen = new Set(now);
    items = r.items.length < Math.min(n, 200) ? now : [...now, ...items.slice(200).filter((it) => !seen.has(it))];
    total = Math.max(r.total, items.length);
    const y = list.scrollTop, focus = detail.contains(document.activeElement);
    rows(); list.scrollTop = y; says();
    if (!items.includes(cur)) show(items[Math.min(Math.max(was, 0), items.length - 1)] || null, focus); else if ((cur.image || '') !== image) show(cur, focus); else mark(cur);
  }
  function rows() {
    list.innerHTML = html`${items.map(row)}`.__raw;
    if (items.length < total) { list.append(end); eye.observe(end); }
  }
  function close() {
    if (box.classList.contains('out')) return;
    ctl.abort(); eye.disconnect(); app.inert = false; found.clear();
    box.classList.add('out');
    if (opener?.isConnected) opener.focus({ preventScroll: true });
    setTimeout(() => box.remove(), reduced() ? 0 : 160);
    if (changed) done?.();
  }

  const ctl = new AbortController(), on = (el, type, fn) => el.addEventListener(type, fn, { signal: ctl.signal });
  on(box, 'click', (e) => {
    const a = e.target.closest('a[href]');
    if (a) {
      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
      if (a.closest('h3')) { e.preventDefault(); e.stopPropagation(); detail.querySelector('.pic-a').click(); return; } // the name does what the picture does, so that one flies
      leaveFor(); return; // app.js opens the page
    }
    const b = e.target.closest('button');
    if (e.target === box || b?.hasAttribute('data-close')) { close(); return; }
    if (!b) return;
    if (b.dataset.show) {
      if ((b.dataset.show === 'all') === all) return;
      all = b.dataset.show === 'all'; activate(tabs, b); view('list'); load(true);
    } else if (b.classList.contains('pi')) {
      const it = items.find((x) => keyOf(x) === b.dataset.k);
      if (it) { show(it, e.detail === 0); view('item'); }
    } else if (b.classList.contains('pic-back')) { view('list'); rowOf(cur)?.scrollIntoView({ block: 'nearest' }); rowOf(cur)?.focus({ preventScroll: true }); }
    else if (b.hasAttribute('data-keep')) use(cur, { keep: true });
    else if (b.hasAttribute('data-skip')) { const n = after(cur); if (n) show(n, e.detail === 0); else nudge(b, tr('This is the only one')); }
  });
  on(tabs, 'keydown', (e) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    const other = tabs.querySelector('button:not(.on)'); other.focus(); other.click();
  });
  on(list, 'keydown', (e) => {
    const all = [...list.querySelectorAll('.pi:not(.leaving)')], i = all.indexOf(document.activeElement), step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (i < 0 || !step) return;
    e.preventDefault();
    (all[i + step] || (step < 0 ? search : null))?.focus();
  });
  let t;
  on(search, 'input', () => { clearTimeout(t); t = setTimeout(() => load(true), 200); });
  on(search, 'keydown', (e) => { if (e.key === 'ArrowDown') { e.preventDefault(); list.querySelector('.pi')?.focus(); } });
  on(detail, 'submit', (e) => { e.preventDefault(); if (!useLink(e.target.url.value.trim())) nudge(e.submitter, tr('That is not a link')); });
  on(detail, 'change', (e) => { if (e.target.type === 'file') useFile(e.target.files[0]); });
  on(document, 'keydown', (e) => {
    if (e.key === 'Escape' && !e.defaultPrevented) {
      if (e.target === search && search.value) return; // that clears the search
      if (card.dataset.view === 'item' && !wide()) { view('list'); rowOf(cur)?.focus(); } else close();
    } else if (e.key.toLowerCase() === 'z' && (e.metaKey || e.ctrlKey) && !e.shiftKey && !e.target.matches?.('input') && undos.length) { e.preventDefault(); undos.at(-1)(); }
  });
  on(window, 'popstate', () => { if (cur && history.state?.i > step) leaveFor(); else close(); }); // forward to the page you came back from; the back button of a phone goes to another page
  const { file: useFile, link: useLink } = takePictures(box, {
    mark: detail, ready: () => Boolean(cur), noLinks: () => noLinks, signal: ctl.signal,
    give: (body, file) => { const url = file ? URL.createObjectURL(file) : ''; use(cur, body, url).finally(() => URL.revokeObjectURL(url)); },
  });

  linksOff().then((off) => { noLinks = off; if (off && cur && box.isConnected) detail.querySelectorAll('.pic-own form *').forEach((c) => { c.disabled = true; }); });
  box.querySelector('[data-close]').focus({ preventScroll: true });
  search.value = q;
  if (!at) { load(true); return; }
  items = had; total = sum;
  rows(); says(); show(at, true); view('item'); reveal(box);
  list.scrollTop = top;
  setTimeout(() => { if (box.isConnected && !ctl.signal.aborted) renew().catch(() => { /* the list from before stays */ }); }, 500); // not while the picture flies
}
