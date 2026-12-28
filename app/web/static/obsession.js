// The current obsession on top of Home: the song you play most these days or one you picked, on its own cover.
import { html, raw, api, get, forget, sleeve, imgTag, toast, AuthError } from './lib.js';
import { tr, LOC } from './i18n.js';
import { state, ic, by, empty, reduced } from './ui.js';
import { tintOf } from './color.js';
import { seg, activate, place } from './seg.js';

const KEEP = [['0', tr('Always')], ['1', tr('1 day')], ['7', tr('1 week')], ['14', tr('2 weeks')], ['30', tr('1 month')]];
const FROM = [['auto', tr('From your listening')], ['pick', tr('Pick a song')]];
const PEN = raw('<svg aria-hidden="true" viewBox="0 0 24 24"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m13.5 6.5 4 4"/></svg>');

export const askObsession = () => get('obsession');

/** The cover behind the top of the page: a blurred copy over the full width, and the cover itself no larger than it is, so it stays sharp. */
export const obsessionBanner = (o) => (o.item?.image ? html`<div class="banner ob" aria-hidden="true">${raw(imgTag(o.item.image, 300))}${raw(imgTag(o.item.image, 1000))}</div>` : '');

/** Beside the name of the heatmap, where the row is empty. */
export function obsessionHead({ item }) {
  if (!item) return '';
  const href = '/album/' + item.albumId, label = tr('Change your current obsession');
  return html`<section class="obs" aria-labelledby="obs-h"><div class="obs-t"><h2 id="obs-h">${tr('Current obsession')}</h2>
      <div><a href="${href}" data-track="${item.id}">${item.title}</a> <span>${by(item)}</span></div></div>
    <div class="obs-c"><a href="${href}" data-track="${item.id}" tabindex="-1" aria-hidden="true">${sleeve(item.albumId, item.title, item.image)}</a>
      ${state.me?.authed ? html`<button class="obs-e" type="button" data-obsession aria-label="${label}" title="${label}">${PEN}</button>` : ''}</div></section>`;
}

export function bindObsession(view, o, refresh) {
  view.querySelector('[data-obsession]')?.addEventListener('click', () => choose(o, (now) => dissolve(now, refresh)));
}

const ready = (src) => { const i = new Image(); i.src = src; return i.decode().then(() => i, () => null); };
const WAIT = 1500; // ms for the new cover; after that Home changes without it

/** Home with the old song dissolves into Home with the new one. Its pictures and colour are loaded first, so nothing pops in halfway. */
async function dissolve({ item }, refresh) {
  if (!document.startViewTransition || reduced()) return refresh();
  const src = (size) => `/img/${encodeURIComponent(item.image)}/${size}`;
  const pics = item?.image && await Promise.race([Promise.all([tintOf(item.image), ...[128, 300, 1000].map((n) => ready(src(n)))]), new Promise((r) => setTimeout(r, WAIT))]);
  const { classList } = document.documentElement;
  classList.add('obs-fade');
  await document.startViewTransition(refresh).finished.catch(() => {});
  classList.remove('obs-fade');
  return pics; // held until here: the browser keeps pictures in memory only while they are used
}

const save = (body) => api('obsession', { method: 'POST', body }).then((o) => { forget(); return o; });
const say = (err) => { if (!(err instanceof AuthError)) toast(err.message || tr('Something went wrong')); };

const row = (it, on) => html`<button type="button" role="option" class="row obs-row" data-id="${it.id}" aria-selected="${String(on)}">${sleeve(it.albumId, it.title, it.image)}
  <span class="meta"><span class="t">${it.title}</span><span class="s">${it.ar?.length ? it.ar.map((a) => a.title).join(', ') : it.sub || ''}</span></span><span class="obs-on">${ic('check')}</span></button>`;

/** The window to choose in: from your listening, or a song of your own and how long it stays. */
function choose(o, done) {
  const opener = document.activeElement, dlg = document.createElement('dialog');
  let track = o.picked ? o.item : null, days = String(o.picked ? o.days : 0), mine = 0, timer;
  dlg.className = 'confirm-dlg obs-dlg'; dlg.setAttribute('aria-labelledby', 'obsTitle');
  dlg.innerHTML = html`<h2 id="obsTitle">${tr('Current obsession')}</h2>
    ${seg(FROM, o.picked ? 'pick' : 'auto', { attr: 'data-from', label: tr('Current obsession') })}
    <p data-part="auto">${tr('The song you played most in the last {n} days.', { n: o.window })}</p>
    <div data-part="pick"><label class="e-find">${ic('search')}<input class="field" type="search" placeholder="${tr('Search for a song')}" aria-label="${tr('Search for a song')}" autocomplete="off"></label>
      <div class="list obs-hits" role="listbox" aria-label="${tr('Songs')}"></div>
      <p class="obs-keep">${tr('How long')}</p>${seg(KEEP, days, { attr: 'data-keep', label: tr('How long') })}</div>
    <div class="confirm-actions"><button type="button" class="btn ghost" data-no>${tr('Cancel')}</button><button type="button" class="btn pri" data-ok>${tr('Save')}</button></div>`.__raw;
  const q = (s) => dlg.querySelector(s), list = q('.obs-hits'), ok = q('[data-ok]');
  const from = () => q('[data-from].on').dataset.from;
  const sync = () => {
    dlg.querySelectorAll('[data-part]').forEach((x) => { x.hidden = x.dataset.part !== from(); });
    ok.disabled = from() === 'pick' && !track;
    dlg.querySelectorAll('.seg').forEach((g) => place(g, g));
  };
  let shown = [];
  const draw = (items) => {
    shown = items;
    list.innerHTML = (items.length ? html`${items.map((it) => row(it, it.id === track?.id))}` : empty('search', 'Nothing found', '')).__raw;
  };
  const search = async (text) => {
    const now = ++mine;
    try {
      const hits = text ? (await api('search?q=' + encodeURIComponent(text))).filter((x) => x.kind === 'track') : await get('top?kind=track&period=month&limit=10');
      if (now !== mine) return;
      draw(!text && track ? [track, ...hits.filter((x) => x.id !== track.id)] : hits);
    } catch (err) { say(err); }
  };
  const shut = () => { clearTimeout(timer); mine++; dlg.close(); dlg.remove(); if (opener?.isConnected) opener.focus({ preventScroll: true }); };
  dlg.addEventListener('click', async (e) => {
    const tab = e.target.closest('.seg button'), hit = e.target.closest('[data-id]');
    if (e.target === dlg || e.target.closest('[data-no]')) return shut();
    if (tab) { activate(tab.closest('.seg'), tab); if (tab.dataset.keep) days = tab.dataset.keep; else sync(); return; }
    if (hit) { track = shown.find((x) => String(x.id) === hit.dataset.id); list.querySelectorAll('[data-id]').forEach((x) => x.setAttribute('aria-selected', String(x === hit))); ok.disabled = false; return; }
    if (!e.target.closest('[data-ok]')) return;
    const pick = from() === 'pick';
    if (pick === o.picked && (!pick || (track.id === o.item.id && days === String(o.days)))) return shut(); // nothing changed: the days keep counting from where they were
    ok.disabled = true;
    try { const now = await save(pick ? { track: track.id, days: Number(days) } : { track: 0 }); shut(); await done(now); toast(tr('Saved')); } catch (err) { say(err); ok.disabled = false; }
  });
  q('input').addEventListener('input', (e) => { clearTimeout(timer); timer = setTimeout(search, 150, e.target.value.trim()); });
  document.body.append(dlg); dlg.showModal(); sync(); search('');
  dlg.addEventListener('close', () => dlg.remove());
}

/* ---------- Settings → Home page ---------- */
const until = (ts) => new Date(ts * 1000).toLocaleDateString(LOC, { day: 'numeric', month: 'long', year: 'numeric' });
const what = (o) => (o.item ? html`${o.item.title}, ${o.item.sub}. ${o.picked ? (o.until ? tr('Until {date}.', { date: until(o.until) }) : tr('Until you change it.')) : tr('From your listening.')}` : tr('No song stands out these days. You can pick one yourself.'));

export function obsessionCard(card, srow, o) {
  if (!o) return '';
  const sw = html`<button type="button" role="switch" class="tgl" id="obs-on" aria-checked="${String(o.on)}" aria-label="${tr('Current obsession')}"><i></i></button>`;
  return card('obs-card', 'Current obsession', 'The song you play most these days, on top of Home with its cover as the background.', html`${srow('Show on Home', sw)}
    <div id="obs-more"${o.on ? '' : raw(' hidden')}>${srow('Song', html`<button class="btn ghost" type="button" id="obs-pick">${tr('Change')}</button>`, html`<span id="obs-what">${what(o)}</span>`)}</div>`);
}

export function wireObsession(o) {
  const box = document.querySelector('#obs-card');
  if (!box) return;
  let now = o;
  const show = (x) => { now = x; box.querySelector('#obs-on').setAttribute('aria-checked', String(x.on)); box.querySelector('#obs-more').hidden = !x.on; box.querySelector('#obs-what').innerHTML = html`${what(x)}`.__raw; };
  box.querySelector('#obs-on').addEventListener('click', () => save({ on: !now.on }).then((x) => { show(x); toast(tr('Saved')); }, say));
  box.querySelector('#obs-pick').addEventListener('click', () => choose(now, show));
}
