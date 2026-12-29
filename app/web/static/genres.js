import { html, get, api, fmtNum, plural, hours, avatar, toast } from './lib.js';
import { seg } from './seg.js';
import { tr } from './i18n.js';
import { $, PERIODS, periodQuery, state, ic, empty, facts, tile, topList } from './ui.js';
import { libraryTabs } from './rankings.js';

export const genreName = (g) => g.name.charAt(0).toLocaleUpperCase() + g.name.slice(1);
export const genreLinks = (list) => list?.length ? html`<div class="genres">${list.map((g) => html`<a href="/genre/${g.key}">${genreName(g)}</a>`)}</div>` : '';
const periods = () => html`<div class="libperiod">${seg(PERIODS, state.libPeriod, { attr: 'data-per', label: tr('Period') })}</div>`;

const row = (g, i, top) => html`<a class="row" href="/genre/${g.key}"><span class="rk num">${i + 1}</span>${avatar(i, genreName(g), g.image)}<div class="meta"><div class="t">${genreName(g)}</div><div class="s">${plural(g.artists, 'artist', 'artists')}</div><div class="bar2"><i style="width:${Math.max(3, Math.round(100 * g.count / top))}%"></i></div></div><div class="r num">${fmtNum(g.count)}×</div></a>`;

/** Nothing to show yet: who is logged in can switch the lookups on right here. */
function none(d) {
  if (!state.me?.authed || state.libPeriod !== 'all') return empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.');
  if (d.on) return empty('music', 'Looking up genres', 'The first ones show up here in a few minutes.');
  return html`${empty('music', 'No genres yet', d.key ? 'Last.fm knows the genres of your artists. It gets their names when Playtrail asks.' : 'ListenBrainz knows the genres of your artists. MusicBrainz gets their names and a few songs when Playtrail asks.')}
    <div class="gon"><button class="btn" type="button" id="genreson" data-from="${d.key ? 'lastfm' : 'listenbrainz'}">${tr('Look up genres')}</button></div>`;
}

export async function genresPage(refresh) {
  const d = await get('genres?' + periodQuery(state.libPeriod)), top = Math.max(1, d.items[0]?.count);
  return { title: tr('Genres'), tint: d.items[0]?.image, body: html`<h1 class="ttl">${tr('Genres')}</h1><p class="muted" style="margin:6px 0 20px">${plural(d.items.length, 'genre', 'genres')}</p>
    ${libraryTabs('genre')}${periods()}
    <div id="tiles">${d.items.length ? html`<div class="list rank">${d.items.map((g, i) => row(g, i, top))}</div>` : none(d)}</div>`,
  after() {
    $('#genreson')?.addEventListener('click', async (e) => {
      const b = e.currentTarget;
      b.disabled = true;
      try { await api(`follow/${b.dataset.from}/genres`, { method: 'POST', body: { on: true } }); refresh(); }
      catch (err) { b.disabled = false; toast(tr(err.message)); }
    });
  } };
}

export async function genrePage(key) {
  const g = await get(`genre/${encodeURIComponent(key)}?${periodQuery(state.libPeriod)}`);
  return { title: genreName(g), tint: g.topArtists[0]?.image, back: ['/genres', tr('Genres')], body: html`<h1 class="ttl">${genreName(g)}</h1>
    ${facts([[fmtNum(g.count || 0), g.count === 1 ? 'listen' : 'listens'], [hours(g.seconds), 'listening time'], [fmtNum(g.artists || 0), g.artists === 1 ? 'artist' : 'artists']])}
    <div class="gper">${periods()}</div>
    <div id="tiles">${g.count ? html`<h2>${tr('Top artists')}</h2><div class="scroll">${g.topArtists.map((x) => tile(x, 'artist'))}</div>
    <h2>${tr('Top albums')}</h2><div class="scroll">${g.topAlbums.map((x) => tile(x, 'album', '', true))}</div>
    <h2>${tr('Top tracks')}</h2>${topList(g.topTracks, 'track')}` : empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.')}</div>` };
}

const GENRES_MAX = 20;
const chip = (name) => html`<button type="button" data-drop="${name}" aria-label="${tr('Remove {x}', { x: name })}">${name}${ic('close')}</button>`;

/** The tab "Genres" of the Edit window. */
export const genrePane = (a) => html`<form class="sheet-b" data-pane="genres" id="e-genres" role="tabpanel" hidden>
  <p>${tr('Choose the genres of this artist yourself. Lookups do not change them after that.')}</p>
  <div class="genres" data-chips aria-live="polite"></div>
  <div class="inline"><input class="field" name="genre" maxlength="40" list="e-genrelist" placeholder="${tr('Add a genre')}" aria-label="${tr('Add a genre')}" autocomplete="off"><button class="btn ghost" type="button" data-add>${tr('Add')}</button></div>
  <datalist id="e-genrelist"></datalist>
  <div class="inline"><button class="btn" type="submit">${tr('Save')}</button>${a.genresOwn ? html`<button class="btn ghost" type="button" data-theirs>${tr('Look them up instead')}</button>` : ''}</div></form>`;

export function bindGenrePane(a, save) {
  const form = $('#e-genres'), field = form.genre, chips = form.querySelector('[data-chips]');
  let names = a.genres.map((g) => g.name);
  const paint = () => { chips.innerHTML = names.map((n) => chip(n).__raw).join(''); chips.hidden = !names.length; };
  const add = () => {
    for (const n of field.value.split(',').map((x) => x.trim().toLowerCase())) if (n && !names.includes(n) && names.length < GENRES_MAX) names.push(n);
    field.value = '';
    paint();
  };
  paint();
  field.addEventListener('focus', async () => { // what you have already, so one genre does not get two spellings
    const all = await get('genres?period=all').catch(() => ({ items: [] }));
    $('#e-genrelist').innerHTML = all.items.map((g) => html`<option value="${g.name}"></option>`.__raw).join('');
  }, { once: true });
  field.addEventListener('keydown', (e) => { if (e.key === 'Enter' && field.value.trim()) { e.preventDefault(); add(); } });
  form.querySelector('[data-add]').addEventListener('click', () => { add(); field.focus(); });
  chips.addEventListener('click', (e) => {
    const b = e.target.closest('[data-drop]'); if (!b) return;
    names = names.filter((n) => n !== b.dataset.drop);
    paint();
    field.focus();
  });
  form.addEventListener('submit', (e) => { e.preventDefault(); add(); save({ names }, tr('Genres saved'), e.submitter); });
  form.querySelector('[data-theirs]')?.addEventListener('click', (e) => save({ names: null }, tr('The genres are looked up again'), e.currentTarget));
}
