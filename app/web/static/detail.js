import { html, raw, get, fmtNum, fmtDate, hm, dur, ago, sleeve, avatar, imgTag, hours } from './lib.js';
import { tr, LOC } from './i18n.js';
import { appTag } from './apps.js';
import { trackTimes } from './theme.js';
import { state, ic, ymd, bars, monthAt, monthLabelAt, topList, tile, facts } from './ui.js';
import { heart, ownLoved } from './loved.js';

let editMod = null;
/** Edit, once. app.js asks for it as soon as the app is open, so the first artist or album does not wait for it. No connection: the next page tries again. */
export const loadEdit = () => (editMod ||= import('./edit.js').catch((e) => { editMod = null; throw e; }));

// The banner takes the size of the cover next to it (640, the largest size Playtrail makes): one download for both.
export async function artistPage(id, editHooks) {
  const [a, m, ed] = await Promise.all([get('artist/' + id), get('monthly?artist=' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.name, tint: a.image, back: ['/artists', tr('Artists')], body: html`
    ${a.image ? html`<div class="banner ar" aria-hidden="true">${raw(imgTag(a.image, 640))}</div>` : ''}
    <div class="hero">${avatar(a.id, a.name, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(34px,6vw,56px)">${a.name}</h1>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.albums.length), a.albums.length === 1 ? 'album' : 'albums'], [a.first ? fmtDate(a.first) : '-', 'first listen'], [a.last ? ago(a.last) : '-', 'last listen']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('artist', a) : ''}
    <h2>${tr('Per month')}</h2>${bars(m.counts, monthLabelAt(m.from), { wide: true, month: monthAt(m.from) })}
    <h2>${tr('Top tracks')}</h2>${topList(ownLoved(a.tracks), 'track')}
    <h2>${tr('Albums')}</h2><div class="scroll">${a.albums.map((x) => tile(x, 'album'))}</div>`,
  after: () => ed?.bindEdit('artist', a, editHooks) };
}

const day = (ts, opts) => { const d = new Date(ts * 1000); return d.toLocaleDateString(LOC, { day: 'numeric', month: 'short', ...opts, ...(d.getFullYear() === new Date().getFullYear() ? {} : { year: 'numeric' }) }); };
const heard = (ts) => (Date.now() / 1000 - ts < 7 * 86400 ? ago(ts) : day(ts));
/** A track on its album: the last time you played it, and a click shows every time. */
const trackLine = (t, n, timed) => {
  const line = html`<span class="rk num">${n}</span>${heart(t.id, t.loved)}<div class="meta"><div class="t">${t.title}</div></div>`, length = timed ? html`<div class="r num" style="width:44px">${dur(t.dur)}</div>` : '';
  if (!t.count || trackTimes() === 'off') return html`<div class="tk"><div class="row trk" style="cursor:default">${line}<div class="r num">${t.count}×</div>${length}</div></div>`;
  return html`<div class="run tk" data-of="${t.id}"><div class="row trk head">${line}<div class="r last">${heard(t.last)}</div><button class="runbtn num" type="button" aria-expanded="false" aria-label="${tr('Show when you played {title}', { title: t.title })}"><b>${t.count}×</b>${ic('down')}</button>${length}</div><div class="subs" inert><div></div></div></div>`;
};
const PART = 10;
const listenLine = (p) => html`<a class="row sub" href="/history/${ymd(new Date(p.ts * 1000))}"><div class="meta"><div class="s">${day(p.ts, { weekday: 'short', month: 'long' })} <span class="num">${hm(p.ts)}</span></div></div><div class="r">${p.client ? appTag(p.client) : ''}</div></a>`;
/** Opens the times of a track; they are asked for as soon as the row is pressed. */
function bindTimes(view) {
  const asked = new Map();
  const part = (run, after) => get(`history?of=${run.dataset.of}&limit=${PART}${after}`);
  const first = (run) => { if (!asked.has(run)) asked.set(run, part(run, '').catch(() => { asked.delete(run); return null; })); return asked.get(run); };
  const add = (run, items) => {
    const box = run.querySelector('.subs>div'), last = items.at(-1), full = items.length === PART;
    box.querySelector('.tkmore')?.remove();
    box.insertAdjacentHTML('beforeend', items.map((p) => listenLine(p).__raw).join('') + (full ? html`<button class="tkmore" type="button" data-after="&ts=${last.ts}&track=${last.trackId}">${tr('Load more')}</button>`.__raw : ''));
  };
  view.querySelectorAll('.run.tk').forEach((run) => {
    const head = run.querySelector('.head'), btn = run.querySelector('.runbtn'), subs = run.querySelector('.subs');
    head.addEventListener('pointerdown', () => first(run));
    head.addEventListener('click', async (e) => {
      if (e.target.closest('[data-love]')) return;
      const open = btn.getAttribute('aria-expanded') !== 'true';
      btn.setAttribute('aria-expanded', String(open)); subs.inert = !open;
      if (open && !subs.querySelector('.sub')) {
        const d = await first(run);
        if (!d) { btn.setAttribute('aria-expanded', 'false'); subs.inert = true; return; } // offline: try again
        if (!subs.querySelector('.sub')) add(run, d.items);
      }
      run.classList.toggle('open', btn.getAttribute('aria-expanded') === 'true'); // it may have been closed again meanwhile
    });
    subs.addEventListener('click', async (e) => {
      const b = e.target.closest('.tkmore'); if (!b || b.disabled) return;
      const kb = b.matches(':focus-visible'), at = subs.querySelectorAll('.sub').length;
      b.disabled = true;
      try { add(run, (await part(run, b.dataset.after)).items); if (kb) subs.querySelectorAll('.sub')[at]?.focus({ preventScroll: true }); } catch { b.disabled = false; }
    });
  });
}
/** Tracks of an album; multi-disc albums (layout from MusicBrainz) get a heading per disc and number from 1 on each disc. */
function discList(a) {
  const timed = a.tracks.some((t) => t.dur); // no empty column when no length is known
  const tracks = ownLoved(a.tracks);
  if (!a.discs?.length) return html`<div class="list">${tracks.map((t) => trackLine(t, t.n, timed))}</div>`;
  const byId = new Map(tracks.map((t) => [t.id, t]));
  return html`${a.discs.map((d) => html`<h3 class="disc">${d.n ? `${tr('Disc')} ${d.n}${d.title ? ` · ${d.title}` : ''}` : tr('Other')}</h3><div class="list">${d.ids.map((id) => byId.get(id)).filter(Boolean).map((t, i) => trackLine(t, i + 1, timed))}</div>`)}`;
}

export async function albumPage(id, editHooks) {
  const [a, ed] = await Promise.all([get('album/' + id), state.me?.authed ? loadEdit() : null]);
  return { title: a.title, tint: a.image, back: ['/albums', tr('Albums')], body: html`
    ${a.image ? html`<div class="banner" aria-hidden="true">${raw(imgTag(a.image, 640))}</div>` : ''}
    <div class="hero">${sleeve(a.id, a.title, a.image, 640)}<div><h1 class="ttl" style="font-size:clamp(32px,5.5vw,52px)">${a.title}</h1>
      <div style="margin-top:6px">${a.artists.map((x, i) => html`${i ? ', ' : ''}<a href="/artist/${x.id}" class="muted" style="font-size:20px;font-weight:600">${x.title}</a>`)}</div>
      ${facts([[fmtNum(a.plays), a.plays === 1 ? 'listen' : 'listens'], [hours(a.seconds), 'listening time'], [fmtNum(a.tracks.length), a.tracks.length === 1 ? 'track' : 'tracks'], [a.last ? ago(a.last) : '-', 'last played']])}${ed ? html`<div class="inline actions">${ed.editButton()}</div>` : ''}</div></div>
    ${ed ? ed.editPanel('album', a) : ''}
    <h2>${tr('Tracks')}</h2>${discList(a)}`,
  after: () => { bindTimes(document.querySelector('#view')); ed?.bindEdit('album', a, editHooks); } };
}

/** An artist or album before its data is in: what the tapped cover already tells, and grey where the rest comes. null: that cover tells too little. */
export function earlyPage(path, cover, known) {
  const img = cover.querySelector('img'), id = img?.naturalWidth && /^\/img\/([^/]+)\/\d+$/.exec(img.getAttribute('src'))?.[1], link = cover.closest('a');
  if (!id || !link || link.matches('.yposter')) return null; // the poster photo flies along with its name, which must stay the same element
  const artist = path.startsWith('/artist'), image = decodeURIComponent(id);
  const name = known || (artist || link.matches('.tile') ? link.querySelector('.t')?.lastChild?.textContent : '') || ''; // a row can be a song: its title is not that of the album
  return { early: true, title: name, tint: image, back: artist ? ['/artists', tr('Artists')] : ['/albums', tr('Albums')], body: html`
    <div class="banner${artist ? ' ar' : ''}" aria-hidden="true">${raw(imgTag(image, 640))}</div>
    <div class="hero">${(artist ? avatar : sleeve)(0, name, image, 640)}<div aria-busy="true"><h1 class="ttl" style="font-size:${artist ? 'clamp(34px,6vw,56px)' : 'clamp(32px,5.5vw,52px)'}">${name || html`<span class="sk" style="width:220px;height:1em"></span>`}</h1>${artist ? '' : html`<div class="sk" style="width:140px;height:20px;margin-top:12px"></div>`}<div class="sk" style="width:260px;max-width:100%;height:44px;margin-top:22px"></div>${state.me?.authed ? html`<div class="inline actions" style="visibility:hidden"><button class="btn ghost" type="button">.</button></div>` : ''}</div></div>
    <div style="margin-top:38px">${Array.from({ length: 6 }, (_, i) => html`<div class="sk-row"><span class="sk"></span><span class="sk" style="height:16px;width:${60 - (i % 3) * 12}%"></span></div>`)}</div>` };
}
