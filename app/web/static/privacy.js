// Settings → Privacy: everything Playtrail contacts elsewhere, what each service gets to see, when that last happened,
// and a switch for each. The server decides (server/privacy.go); this page only shows it.
import { html, api, ago, toast, AuthError } from './lib.js';
import { tr } from './i18n.js';
import { state, foldSays } from './ui.js';

const $ = (s) => document.querySelector(s);

// [name, what it is for and what it gets to see]
const LOOKUPS = {
  musicbrainz: ['MusicBrainz', 'Covers, release years and discs. Gets the names of artists and albums.'],
  caa: ['Cover Art Archive', 'Covers. Gets the MusicBrainz number of an album.'],
  deezer: ['Deezer', 'Covers and artist photos, and similar artists if you switch those on. Gets the names of artists and albums.'],
  itunes: ['iTunes', 'Covers and release years. Gets the names of artists and albums.'],
  spotify: ['Spotify', 'Covers and artist photos. Gets the names of artists and albums.'],
  link: ['Pictures from a link', 'Only when you paste a link yourself. That website sees one download.'],
  github: ['GitHub', 'Looks for a new version of Playtrail. Gets nothing about you or your music.'],
};
const CONNECTIONS = {
  listenbrainz: ['ListenBrainz', 'Fetches your listens. Gets your user name there.'],
  lastfm: ['Last.fm', 'Fetches your listens, and new music and similar artists if you switch those on. Gets your user name and API key there, and for the rest the names of your artists.'],
  relay: ['Forwarding', 'Passes on every listen: artist, track, album and time. What you play while it is off is not sent later.'],
  ai: ['AI suggestions', 'Suggests new music when you ask for it on For you. Gets the names of your most played artists.'],
};

const locked = (p, s) => !s.own && Boolean(p.offline || p.by || s.by);
/** Your own Navidrome: its switch works by itself, also when nothing may go out. */
const navOf = (p) => ({ id: 'navidrome', set: Boolean(p.navidrome), on: p.navidromeOn, own: true });
const line = (s) => (s.by === 'server' ? tr('Switched off on the server.') : s.by === 'main' ? tr('Switched off by the main user.') : s.last ? tr('Last contact: {when}.', { when: ago(s.last) }) : tr('No contact yet.'));
const tgl = (id, on, name, off = false) => html`<button type="button" role="switch" class="tgl" data-out="${id}" aria-checked="${String(on)}" aria-label="${name}"${off ? html` disabled` : ''}><i></i></button>`;
const row = (p, s, [name, what]) => html`<div class="srow"><div><h4>${tr(name)}</h4><p>${tr(what)}</p><p class="when" data-line="${s.id}">${line(s)}</p></div>${s.set ? tgl(s.id, s.on && !locked(p, s), tr(name), locked(p, s)) : html`<span class="stat">${tr('Not connected')}</span>`}</div>`;

const allNote = (p) => (p.by === 'server' ? 'Switched on with PLAYTRAIL_OFFLINE on the server.' : p.by === 'main' ? 'Switched on by the main user, for everyone on this server.'
  : 'Covers, release years and updates are no longer looked up, and your connections pause. What you already have stays.');

// What a folded group says: what it is, when it last had contact, and how many are on.
const last = (list) => Math.max(0, ...list.map((s) => s.last || 0));
const note = (what, list) => tr(what) + (last(list) ? ' · ' + tr('last contact {when}', { when: ago(last(list)) }) : '');
const count = (p, list) => {
  const all = list.filter((s) => s.set);
  return all.length ? tr('{n} of {total} on', { n: all.filter((s) => s.on && !locked(p, s)).length, total: all.length }) : tr('Not connected');
};
/** Per group: [card, note, count]. */
const heads = (p) => {
  const of = (names) => p.services.filter((s) => names[s.id]), look = of(LOOKUPS), conn = [...of(CONNECTIONS), navOf(p)];
  return { 'look-card': [note('Covers, release years and updates', look), count(p, look)], 'conn-card': [note('Where your listens come from and go to', conn), count(p, conn)] };
};

export function privacyCard(p, card, bad) {
  if (p.failed) return card('priv-card', 'Privacy', '', bad('Privacy', p.failed));
  const by = Object.fromEntries(p.services.map((s) => [s.id, s])), head = heads(p);
  const fold = (id, title, intro, body) => card(id, title, intro, body, head[id][1], { note: head[id][0] });
  const rows = (list) => Object.entries(list).filter(([id]) => by[id].set || id === 'listenbrainz' || id === 'lastfm').map(([id, about]) => row(p, by[id], about));
  return html`${card('priv-card', 'Privacy', 'Your history stays on your own server. This is everything Playtrail contacts elsewhere, and what it sends. Each service also sees the internet address of your server.', html`
    <div class="srow"><div><h4>${tr('Send nothing out')}</h4><p>${tr(allNote(p))}</p></div>${tgl('', Boolean(p.offline || p.by), tr('Send nothing out'), Boolean(p.by))}</div>`)}
    ${fold('look-card', 'Lookups', state.me?.admin && state.me?.multi ? 'What you switch off here is off for everyone on this server.' : 'To complete your library.', rows(LOOKUPS))}
    ${fold('conn-card', 'Your connections', 'Set up under Connections.', html`${rows(CONNECTIONS)}
    <div class="srow"><div><h4>Navidrome</h4><p>${p.navidrome ? tr('Your own server, at {url}. “Send nothing out” leaves it on.', { url: p.navidrome }) : tr('Your own server.')}</p></div>${p.navidrome ? tgl('navidrome', p.navidromeOn, 'Navidrome') : html`<span class="stat">${tr('Not connected')}</span>`}</div>`)}
    ${p.sso ? card('idp-card', p.sso, 'The login service, set up on the server. Contacted only when someone logs in with it. Always stays connected.', '', 'Connected', { note: tr('For logging in') }) : ''}`;
}

/** changed(p) hears about every switch, for the parts of the page that depend on it. */
export function wirePrivacy(why, changed) {
  const box = $('.stack[data-s="privacy"]');
  const paint = (p) => { // in place, so the switches glide and keep the keyboard focus
    for (const s of [...p.services, navOf(p)]) {
      const b = box.querySelector(`.tgl[data-out="${s.id}"]`), text = box.querySelector(`[data-line="${s.id}"]`);
      if (b) { b.disabled = locked(p, s); b.setAttribute('aria-checked', String(s.on && !locked(p, s))); }
      if (text) text.textContent = line(s);
    }
    for (const [id, [text, on]] of Object.entries(heads(p))) { const c = $('#' + id); if (!c) break; foldSays(c, text, on); }
    box.querySelector('.tgl[data-out=""]')?.setAttribute('aria-checked', String(Boolean(p.offline || p.by)));
  };
  box?.addEventListener('click', async (e) => {
    const b = e.target.closest('.tgl[data-out]'); if (!b || b.disabled || b.dataset.busy) return;
    const on = b.getAttribute('aria-checked') !== 'true', service = b.dataset.out;
    b.setAttribute('aria-checked', String(on)); b.dataset.busy = '1'; // answers the click at once
    try {
      const p = await api('privacy', { method: 'POST', body: { service, on: service ? on : !on } }); // the big switch is on when nothing may go out
      paint(p); changed(p); toast(tr('Saved'));
    } catch (err) {
      b.setAttribute('aria-checked', String(!on));
      if (!(err instanceof AuthError)) toast(why(err));
    }
    delete b.dataset.busy;
  });
  return paint;
}
