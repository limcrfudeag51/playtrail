import { html, raw, get, fmtNum, fmtDate, dur, ago, sleeve, avatar, imgTag, hours } from './lib.js';
import { tr } from './i18n.js';
import { state, bars, monthLabelAt, topList, tile, facts } from './ui.js';

let editMod = null;
const loadEdit = () => (editMod ||= import('./edit.js'));

export async function artistPage(id, editHooks) {
  const [a, m, ed] = await Promise.all([get('artist/' + id), get('monthly?artist=' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.name, tint: a.image, back: ['/artists', tr('Artists')], body: html`
    ${a.image ? html`<div class="banner ar" aria-hidden="true">${raw(imgTag(a.image, 1000))}</div>` : ''}
    <div class="hero">${avatar(a.id, a.name, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(34px,6vw,56px)">${a.name}</h1>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.albums.length), a.albums.length === 1 ? 'album' : 'albums'], [a.first ? fmtDate(a.first) : '-', 'first listen'], [a.last ? ago(a.last) : '-', 'last listen']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('artist', a) : ''}
    <h2>${tr('Per month')}</h2>${bars(m.counts, monthLabelAt(m.from), { wide: true })}
    <h2>${tr('Top tracks')}</h2>${topList(a.tracks, 'track')}
    <h2>${tr('Albums')}</h2><div class="scroll">${a.albums.map((x) => tile(x, 'album'))}</div>`,
  after: () => ed?.bindEdit('artist', a, editHooks) };
}

const trackLine = (t, n) => html`<div class="row trk" style="min-height:52px;cursor:default"><span class="rk num">${n}</span><div class="meta"><div class="t">${t.title}</div></div><div class="r num">${t.count}×</div><div class="r num" style="width:44px">${dur(t.dur)}</div></div>`;
/** Tracks of an album; multi-disc albums (layout from MusicBrainz) get a heading per disc and number from 1 on each disc. */
function discList(a) {
  if (!a.discs?.length) return html`<div class="list">${a.tracks.map((t) => trackLine(t, t.n))}</div>`;
  const byId = new Map(a.tracks.map((t) => [t.id, t]));
  return html`${a.discs.map((d) => html`<h3 class="disc">${d.n ? `${tr('Disc')} ${d.n}${d.title ? ` · ${d.title}` : ''}` : tr('Other')}</h3><div class="list">${d.ids.map((id) => byId.get(id)).filter(Boolean).map((t, i) => trackLine(t, i + 1))}</div>`)}`;
}

export async function albumPage(id, editHooks) {
  const [a, ed] = await Promise.all([get('album/' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.title, tint: a.image, back: ['/albums', tr('Albums')], body: html`
    ${a.image ? html`<div class="banner" aria-hidden="true">${raw(imgTag(a.image, 1000))}</div>` : ''}
    <div class="hero">${sleeve(a.id, a.title, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(32px,5.5vw,52px)">${a.title}</h1>
      <div style="margin-top:6px">${a.artists.map((x, i) => html`${i ? ', ' : ''}<a href="/artist/${x.id}" class="muted" style="font-size:20px;font-weight:600">${x.title}</a>`)}</div>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.tracks.length), a.tracks.length === 1 ? 'track' : 'tracks'], [a.last ? ago(a.last) : '-', 'last played']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('album', a) : ''}
    <h2>${tr('Tracks')}</h2>${discList(a)}`,
  after: () => ed?.bindEdit('album', a, editHooks) };
}
