// Settings → Connections: which services your loved songs are fetched from and sent to, and the connection with Jellyfin.
import { html, api, toast, AuthError } from './lib.js';
import { tr } from './i18n.js';
import { ic } from './app.js';

const $ = (s) => document.querySelector(s);
const NOTE = {
  lastfm: { fetch: 'Songs you love on Last.fm get a heart here.' },
  navidrome: { fetch: 'Songs with a star in Navidrome get a heart here.', send: 'Songs you love here get a star in Navidrome.' },
  jellyfin: { fetch: 'Your favourite songs in Jellyfin get a heart here.', send: 'Songs you love here become favourites in Jellyfin.' },
};
const line = (srow, l, way, title) => srow(title, html`<button type="button" role="switch" class="tgl" data-hearts="${l.service}" data-way="${way}" aria-checked="${String(l[way])}" aria-label="${tr(title)}"><i></i></button>`, NOTE[l.service][way]);
/** The switches for loved songs on the card of a service. Last.fm has one: sending there needs its permission. l is "loved" in what the server says of it. */
export const heartSwitches = (l, srow) => html`${line(srow, l, 'fetch', 'Fetch loved songs')}${NOTE[l.service].send ? line(srow, l, 'send', 'Send loved songs') : ''}${l.error ? html`<p class="danger-t">${tr(l.error)}</p>` : ''}`;

export const jfHead = (jf) => {
  const wrong = jf.failed || (jf.on && !jf.off && jf.loved.error);
  return [wrong ? 'Not working' : !jf.on ? 'Not connected' : jf.off ? 'Paused' : 'Connected',
    { note: wrong ? tr(wrong) : !jf.on ? tr('Fetches and sends your loved songs') : jf.off ? tr('Paused') : tr('Connected as {user}', { user: jf.user }), alarm: Boolean(wrong) }];
};
export const jfState = (jf) => html`<p>${jf.off ? tr('Paused. Your loved songs here stay.') : tr('Connected to {url}.', { url: jf.url })}</p>`;
export const jfForm = (jf) => html`<form id="jf"><div class="sfields"><input class="field" name="url" value="${jf.url || 'http://' + location.hostname + ':8096'}" placeholder="${tr('Jellyfin address')}" required aria-label="${tr('Jellyfin address')}" autocomplete="off" inputmode="url" autocapitalize="off" spellcheck="false">
        <input class="field" name="user" value="${jf.user}" placeholder="${tr('Username')}" required aria-label="${tr('Jellyfin username')}" autocomplete="off" autocapitalize="off">
        <input class="field" name="password" type="password" placeholder="${tr('Password')}" aria-label="${tr('Jellyfin password')}" autocomplete="new-password"></div>
        <p class="note">${tr('Playtrail logs in with your password once and does not store it.')}</p>
        <div class="inline"><button class="btn" type="submit" ${jf.on && jf.off ? 'disabled' : ''}>${ic('plug')}${tr(jf.on ? 'Reconnect' : 'Connect')}</button>${jf.on ? html`<button class="btn ghost" type="button" id="jfoff">${tr('Disconnect')}</button>` : ''}</div></form>`;

export function wireHearts(root, why, act, refresh) {
  root.querySelectorAll('[data-hearts]').forEach((b) => b.addEventListener('click', async () => {
    if (b.dataset.busy) return;
    const on = b.getAttribute('aria-checked') !== 'true';
    b.setAttribute('aria-checked', String(on)); b.dataset.busy = '1'; // answers the click at once
    try { await api('loved/sync', { method: 'POST', body: { service: b.dataset.hearts, [b.dataset.way]: on } }); }
    catch (e) { b.setAttribute('aria-checked', String(!on)); if (!(e instanceof AuthError)) toast(why(e)); }
    delete b.dataset.busy;
  }));
  $('#jf')?.addEventListener('submit', (e) => {
    e.preventDefault(); const f = e.target;
    act(f.querySelector('[type=submit]'), async () => {
      await api('jellyfin', { method: 'POST', body: { url: f.url.value, user: f.user.value, password: f.password.value } });
      f.password.value = '';
    }, tr('Connected')).then((ok) => { if (ok) refresh(); });
  });
  $('#jfoff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('jellyfin', { method: 'DELETE' }); refresh(); }));
}
