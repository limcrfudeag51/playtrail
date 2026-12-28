// For you: recommendations from your own history (server/foryou.go), new music through Last.fm if you switched that on
// (server/newmusic.go), and if you connected one, albums from an AI service (server/ai.go).
import { html, api, get, ago, sleeve, avatar, toast, AuthError } from './lib.js';
import { tr, LANG } from './i18n.js';
import { libraryTabs } from './rankings.js';
import { $, ic, empty, by, tile } from './ui.js';

const SHELVES = {
  newartists: ['Artists you do not know yet', 'Last.fm finds them similar to what you play now.'],
  newalbums: ['Albums you have not heard', 'By artists you play a lot now.'],
  artists: ['Goes with what you play now', 'You often played these together, but not lately.'],
  albums: ['Not played for a while', 'Albums you played a lot, at least half a year ago.'],
  season: ['Around this time', 'What you played in these weeks in earlier years.'],
  deeper: ['Hardly played', 'Albums by artists you play a lot.'],
  tracks: ['Play again', 'Songs you played a lot, more than a year ago.'],
};
let turn = 0; // goes up with "Show others"; a new visit starts with the choice of today

const track = (it) => html`<div class="row"><a class="rl" href="/album/${it.albumId}">${sleeve(it.albumId, it.title, it.image, 128)}<div class="meta"><div class="t">${it.title}</div><div class="s">${by(it)} · ${ago(it.last)}</div></div><div class="r num">${it.count}×</div></a></div>`;
export const lastfm = (...names) => 'https://www.last.fm/music/' + names.map((x) => encodeURIComponent(x).replace(/%20/g, '+')).join('/');
/** Not in the library, so there is no page of our own: these open on Last.fm. */
const newArtist = (it, i) => html`<a class="tile c" href="${lastfm(it.title)}" target="_blank" rel="noopener">${avatar(i, it.title, it.image, 300)}<div class="t">${it.title}</div><div class="s">${tr('Like {artist}', { artist: it.why })}</div></a>`;
const newAlbum = (it, i) => html`<a class="tile" href="${lastfm(it.sub, it.title)}" target="_blank" rel="noopener">${sleeve(i, it.title, it.image, 300)}<div class="t">${it.title}</div><div class="s">${it.sub}</div></a>`;
const cell = (id, it, i) => (id === 'tracks' ? track(it) : id === 'newartists' ? newArtist(it, i) : id === 'newalbums' ? newAlbum(it, i)
  : id === 'artists' ? tile(it, 'artist', it.why ? tr('Often with {artist}', { artist: it.why }) : '')
    : tile(it, 'album', id === 'season' ? html`${by(it)} · ${it.why}` : '', true));
const shelf = ({ id, items }) => html`<section class="fy"><h2>${tr(SHELVES[id][0])}</h2><p class="sub muted small">${tr(SHELVES[id][1])}</p>
  <div class="${id === 'tracks' ? 'list' : 'tiles'}">${items.map((it, i) => cell(id, it, i))}</div></section>`;

const found = (p, i) => html`<a class="row" href="${lastfm(p.artist, p.album)}" target="_blank" rel="noopener">${sleeve(i, p.album, p.image, 128)}<div class="meta"><div class="t">${p.album}</div><div class="s">${p.artist}</div></div><div class="r fywhy">${p.why}</div></a>`;
/** New music: only there once an AI service is connected. */
const fresh = (ai) => (!ai.items?.length && !ai.set ? '' : html`<section class="fy" id="fyai"><h2>${tr('New to you')}</h2>
  <p class="sub muted small">${ai.at ? tr('Suggested by your AI service {when}.', { when: ago(ai.at) }) : tr('Your AI service suggests albums you do not have yet. It gets the names of your most played artists.')}</p>
  ${ai.items?.length ? html`<div class="list">${ai.items.map(found)}</div>` : ''}
  ${ai.set ? html`<button class="btn ghost" type="button" id="fyask">${ic('spark')}${tr(ai.at ? 'Ask again' : 'Suggest new music')}</button>` : ''}</section>`);

export async function forYouPage() {
  const d = await get('foryou?turn=' + turn);
  return { title: tr('For you'), tint: d.shelves[0]?.items[0]?.image, body: html`<div class="cptitle"><h1 class="ttl">${tr('For you')}</h1>${d.shelves.length ? html`<button class="btn ghost" type="button" id="fymore">${ic('refresh')}${tr('Show others')}</button>` : ''}</div>
    ${libraryTabs('foryou')}
    ${d.shelves.length ? '' : empty('spark', 'Nothing to recommend yet', 'This page needs a few months of listens. You can also import your history in Settings.')}
    ${d.shelves.map(shelf)}${fresh(d.ai)}`,
  after() {
    $('#fymore')?.addEventListener('click', () => { turn = (turn + 1) % 50; document.dispatchEvent(new Event('playtrail:refresh')); });
    $('#fyai')?.addEventListener('click', async (e) => {
      const b = e.target.closest('#fyask'); if (!b || b.disabled) return;
      b.disabled = true; b.lastChild.textContent = tr('Asking… this can take a minute');
      try {
        const ai = await api('foryou/ai', { method: 'POST', body: { lang: { nl: 'Dutch', fr: 'French' }[LANG] || '' } });
        if (b.isConnected) $('#fyai').innerHTML = fresh(ai).__raw.replace(/^<section[^>]*>|<\/section>$/g, '');
      } catch (err) {
        if (!(err instanceof AuthError)) toast(tr(err.message));
        b.disabled = false; b.lastChild.textContent = tr('Ask again');
      }
    });
  } };
}
