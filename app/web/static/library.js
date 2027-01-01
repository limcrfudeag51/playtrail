import {libraryTabs} from './rankings.js';
import { html, get, plural, ago, sleeve, AuthError } from './lib.js';
import { seg } from './seg.js';
import { tr } from './i18n.js';
import { $, PERIODS, periodQuery, state, ls, ic, empty, by, tile, filterMenu, bindFilterMenu, addViewObs, reveal, swapAnimated, trouble } from './ui.js';

const SORTS = [['plays', tr('Most played')], ['recent', tr('Recently played')], ['least', tr('Least played')], ['oldest', tr('Not played for longest')], ['new', tr('Newly added')], ['az', 'A–Z']];
const KIND_WORD = { artist: ['artist', 'artists'], album: ['album', 'albums'], track: ['track', 'tracks'] };
const libCell = (it, kind, sort) => {
  const extra = sort === 'recent' || sort === 'oldest' ? ago(it.last) : '';
  if (kind === 'track') return html`<div class="row"><a class="rl" href="/album/${it.albumId}">${sleeve(it.albumId, it.title, it.image, 128)}<div class="meta"><div class="t">${it.title}</div><div class="s">${by(it)}${extra ? ' · ' + extra : ''}</div></div><div class="r num">${it.count}×</div></a></div>`;
  return tile(it, kind, extra, kind === 'album');
};

export async function libraryPage(kind, title) {
  const period=state.libPeriod, per=period==='all'?'':periodQuery(period)+'&'; // all: the plain library lists, no counting per period
  const searches=state.librarySearch??={};
  const query=searches[kind]||'';
  let sort = ls.get('playtrail-sort-' + kind) || 'plays';
  if (!SORTS.some(([k]) => k === sort)) sort = 'plays';
  const path = `/${kind}s`, want = state.kept[path] || 60; // back from an album or artist: as far as you had loaded
  const part = (offset, q, fresh) => get(`${kind}s?${per}limit=60&offset=${offset}&sort=${sort}&q=${encodeURIComponent(q)}`, fresh); // the same question as "Load more" asks, so the way back finds every part in memory
  const [parts, c] = await Promise.all([Promise.all(Array.from({ length: want / 60 }, (_, i) => part(i * 60, query))), get('counts?'+per)]), d = parts.flat();
  const box = kind === 'track' ? 'list' : 'tiles';
  return { title, body: html`<h1 class="ttl">${title}</h1><p class="muted" style="margin:6px 0 20px">${plural(c[kind+'s'],...KIND_WORD[kind])} · ${plural(c.listens,'listen','listens')}</p>
    ${libraryTabs(kind)}
    <div class="libperiod">${seg(PERIODS, period, {attr:'data-per',label:tr('Period')})}<a class="cplink" href="/genres">${tr('Genres')} ${ic('next')}</a><a class="cplink" href="/charts">${ic('chart')}${tr("Charts")} ${ic('next')}</a></div>
    <div class="inline lbar" style="margin-bottom:24px"><input class="field" id="filter" value="${query}" placeholder="${tr('Filter by name')}" aria-label="${tr('Filter by name')}">
    ${filterMenu(SORTS, sort)}</div>
    <div class="${box}" id="tiles" data-kind="${kind}" data-sort="${sort}">${d.length ? d.map((it) => libCell(it, kind, sort)) : query ? empty('search','Nothing found','Try another name or filter.') : empty('ear','Nothing in this period yet','As soon as you listen to something, it shows up here.')}</div>
    ${c[kind+'s'] >= 60 ? html`<button ${d.length < want ? 'hidden' : ''} class="btn ghost more" type="button" id="more">${tr('Load more')}</button>` : ''}`,
  after() {
    let offset = want, q = query, t, seq = 0, busy = false;
    const grid = $('#tiles'), more = $('#more');
    const load = async (reset) => {
      const mine = ++seq; // a slow earlier answer must not overwrite a newer one
      let rows;
      try { rows = await part(reset ? 0 : offset, q, true); } catch (e) {
        if (!reset) throw e;
        if (mine !== seq || !grid.isConnected || e instanceof AuthError) return;
        if (more) more.hidden = true; // more of what was there before would not fit under this
        trouble(grid, e, () => load(true)); return;
      }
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
    $('#filter').addEventListener('input', (e) => { clearTimeout(t); searches[kind] = e.target.value; t = setTimeout(() => { if (!grid.isConnected) return; q = e.target.value; load(true); }, 200); });
    bindFilterMenu(value => {
      sort = value;
      ls.set('playtrail-sort-' + kind, sort); $('#tiles').dataset.sort = sort;
      load(true);
    });
  } };
}
