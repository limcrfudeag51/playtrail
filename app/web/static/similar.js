import { html, get, avatar } from './lib.js';
import { tr } from './i18n.js';
import { $, tile } from './ui.js';
import { lastfm } from './foryou.js';

const url = (id) => `artist/${id}/similar`;
/** Similar artists as far as they are known; an artist page never waits for another service. */
export const getSimilar = (id) => get(url(id)).catch(() => ({ items: [] }));

const stranger = (it, i) => html`<a class="tile c" href="${lastfm(it.title)}" target="_blank" rel="noopener">${avatar(i, it.title, it.image, 300)}<div class="t">${it.title}</div><div class="s">${tr('New to you')}</div></a>`;
export const similarBox = (d) => html`<section id="similar">${d.items.length ? html`<h2>${tr('Similar artists')}</h2><div class="scroll">${d.items.map((it, i) => (it.id ? tile(it, 'artist') : stranger(it, i)))}</div>` : ''}</section>`;

const turns = new Map(); // artist -> how often it was looked up; twice at most: the artists, then the pictures of those you do not have
/** Looks up what is not there yet and draws the page again with it. */
export async function bindSimilar(id, d, hooks) {
  const box = $('#similar'), turn = turns.get(id) || 0;
  if (!d.pending || turn > 1) return;
  turns.set(id, turn + 1);
  const found = await get(url(id) + '?wait=1', true).catch(() => null);
  if (found?.items.length && box.isConnected) hooks.refresh();
}
