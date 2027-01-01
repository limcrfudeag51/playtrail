import { html, get } from './lib.js';
import { tr, LANG } from './i18n.js';
import { $ } from './ui.js';

const url = (id) => `artist/${id}/bio?lang=${LANG}`;
/** The bio as far as it is known; an artist page never waits for Last.fm. */
export const getBio = (id) => get(url(id)).catch(() => ({}));

const inside = (b) => !b.text ? '' : html`<div class="biotext" id="biotext">${b.text.split(/\n+/).map((p) => html`<p>${p}</p>`)}</div>
  <p class="biofoot"><button class="btn ghost" type="button" id="biomore" aria-controls="biotext" aria-expanded="false" hidden>${tr('Show more')}</button>${b.url ? html`<span class="muted small"><a href="${b.url}" target="_blank" rel="noopener">Last.fm</a> · CC BY-SA</span>` : ''}</p>`;
export const bioBox = (b) => html`<section class="bio" id="bio">${inside(b)}</section>`;

/** Folds a long bio and looks up one that is not there yet. */
export async function bindBio(id, b) {
  const box = $('#bio'), fold = () => {
    const text = $('#biotext'), more = $('#biomore');
    if (!text) return;
    more.hidden = text.scrollHeight <= text.clientHeight + 4;
    text.classList.toggle('cut', !more.hidden);
    more.addEventListener('click', () => {
      const open = text.classList.toggle('open');
      more.setAttribute('aria-expanded', String(open));
      more.textContent = tr(open ? 'Show less' : 'Show more');
    });
  };
  fold();
  if (!b.pending) return;
  const found = await get(url(id) + '&wait=1').catch(() => null);
  if (!found?.text || !box.isConnected || found.text === b.text) return;
  const field = $('#e-bio')?.text;
  if (field && !field.value) field.value = found.text;
  box.innerHTML = inside(found).__raw;
  fold();
}

/** The tab "Bio" of the Edit window. */
export const bioPane = (b) => html`<form class="sheet-b" data-pane="bio" id="e-bio" role="tabpanel" hidden>
  <p>${tr('Write your own text about this artist. It is shown in every language, and Last.fm does not change it.')}</p>
  <textarea class="field" name="text" rows="9" maxlength="20000" aria-label="${tr('Bio')}">${b.text || ''}</textarea>
  <div class="inline"><button class="btn" type="submit">${tr('Save')}</button>${b.own ? html`<button class="btn ghost" type="button" data-theirs>${tr('Use the one of Last.fm')}</button>` : ''}</div></form>`;

export function bindBioPane(save) {
  const form = $('#e-bio');
  form.addEventListener('submit', (e) => { e.preventDefault(); save(form.text.value, tr('Bio saved'), e.submitter); });
  form.querySelector('[data-theirs]')?.addEventListener('click', (e) => save('', tr('Bio saved'), e.currentTarget));
}
