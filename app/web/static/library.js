import { html, api, plural, ago, sleeve } from './lib.js';
import { seg } from './seg.js';
import { tr } from './i18n.js';
import { $, state, ls, ic, empty, by, tile, popIsOpen, popShut, popOpen, menuAbort, addViewObs, reveal, swapAnimated } from './ui.js';

const SORTS = [['plays', tr('Most played')], ['recent', tr('Recently played')], ['least', tr('Least played')], ['oldest', tr('Not played for longest')], ['new', tr('Newly added')], ['az', 'A–Z']];
const KIND_WORD = { artist: ['artist', 'artists'], album: ['album', 'albums'], track: ['track', 'tracks'] };
const libCell = (it, kind, sort) => {
  const extra = sort === 'recent' || sort === 'oldest' ? ago(it.last) : '';
  if (kind === 'track') return html`<div class="row"><a class="rl" href="/album/${it.albumId}">${sleeve(it.albumId, it.title, it.image, 128)}<div class="meta"><div class="t">${it.title}</div><div class="s">${by(it)}${extra ? ' · ' + extra : ''}</div></div><div class="r num">${it.count}×</div></a></div>`;
  return tile(it, kind, extra);
};

export async function libraryPage(kind, title) {
  const searches = state.librarySearch ??= {}, query = searches[kind] || ''; // back from an artist: the same filter
  let sort = ls.get('playtrail-sort-' + kind) || 'plays';
  if (!SORTS.some(([k]) => k === sort)) sort = 'plays';
  const path = `/${kind}s`, want = state.kept[path] || 60; // back from an album or artist: as far as you had loaded
  const chunks = async () => { const out = []; for (let n = 1; out.length < want && n;) { const rows = await api(`${kind}s?q=${encodeURIComponent(query)}&limit=${Math.min(200, want - out.length)}&offset=${out.length}&sort=${sort}`); out.push(...rows); n = rows.length; } return out; };
  const [d, c] = await Promise.all([chunks(), api('counts')]);
  const box = kind === 'track' ? 'list' : 'tiles';
  return { title, body: html`<h1 class="ttl">${title}</h1><p class="muted" style="margin:6px 0 20px">${tr('{n} in your library', { n: plural(c[kind + 's'], ...KIND_WORD[kind]) })}</p>
    ${seg([['artist', tr('Artists'), '/artists'], ['album', tr('Albums'), '/albums'], ['track', tr('Tracks'), '/tracks']], kind, { cls: 'libseg', label: tr('Library') })}
    <div class="inline lbar" style="margin-bottom:24px"><input class="field" id="filter" value="${query}" placeholder="${tr('Filter by name')}" aria-label="${tr('Filter by name')}">
    <div class="menu" id="sortmenu"><button class="btn ghost" id="sortbtn" type="button" aria-haspopup="menu" aria-expanded="false"><span>${SORTS.find(([k]) => k === sort)[1]}</span>${ic('down')}</button>
      <div class="pop" role="menu" hidden>${SORTS.map(([k, l]) => html`<button type="button" role="menuitemradio" data-sort="${k}" aria-checked="${String(k === sort)}">${l}</button>`)}</div></div></div>
    <div class="${box}" id="tiles" data-kind="${kind}">${d.length ? d.map((it) => libCell(it, kind, sort)) : query ? empty('search', 'Nothing found', 'Try another name or filter.') : empty('ear', 'Nothing in your library yet', 'Connect a player or import your history in Settings.')}</div>
    ${d.length === want ? html`<button class="btn ghost more" type="button" id="more">${tr('Load more')}</button>` : ''}`,
  after() {
    let offset = want, q = query, t, seq = 0, busy = false;
    const grid = $('#tiles'), more = $('#more');
    const load = async (reset) => {
      const mine = ++seq; // a slow earlier answer must not overwrite a newer one
      const rows = await api(`${kind}s?limit=60&offset=${reset ? 0 : offset}&sort=${sort}&q=${encodeURIComponent(q)}`);
      if (mine !== seq || !grid.isConnected) return;
      const h = rows.map((it) => libCell(it, kind, sort).__raw).join('') || (reset ? empty('search', 'Nothing found', 'Try another name or filter.').__raw : '');
      if (reset) { swapAnimated(grid, h); offset = 60; } else { grid.insertAdjacentHTML('beforeend', h); offset += 60; }
      if (more) more.hidden = rows.length < 60;
      state.kept[path] = offset;
      reveal(grid);
    };
    const loadMore = async () => {
      if (busy || more.hidden) return;
      busy = true;
      try { await load(false); } catch { /* the next scroll or click tries again */ } finally { busy = false; }
    };
    more?.addEventListener('click', loadMore);
    if (more && 'IntersectionObserver' in window) {
      const obs = new IntersectionObserver(([e]) => { if (e.isIntersecting) loadMore(); }, { rootMargin: '600px' });
      obs.observe(more);
      addViewObs(obs); // keeps loading by itself and cleans up on a page change
    }
    $('#filter').addEventListener('input', (e) => { clearTimeout(t); searches[kind] = e.target.value; t = setTimeout(() => { q = e.target.value; load(true).catch(() => {}); }, 200); });
    const menu = $('#sortmenu'), pop = menu.querySelector('.pop'), btn = $('#sortbtn');
    const shut = () => { popShut(pop); btn.setAttribute('aria-expanded', 'false'); };
    btn.addEventListener('click', (e) => { e.stopPropagation(); if (popIsOpen(pop)) shut(); else { popOpen(pop); btn.setAttribute('aria-expanded', 'true'); } });
    document.addEventListener('click', shut, { signal: menuAbort() });
    pop.addEventListener('click', (e) => {
      const b = e.target.closest('[data-sort]'); if (!b) return;
      sort = b.dataset.sort; ls.set('playtrail-sort-' + kind, sort);
      pop.querySelectorAll('[data-sort]').forEach((x) => x.setAttribute('aria-checked', String(x === b)));
      btn.querySelector('span').textContent = b.textContent; shut(); load(true).catch(() => {});
    });
  } };
}
