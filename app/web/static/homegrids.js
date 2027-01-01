// What Home shows and in which order, and its picture grids: your top artists and albums, as large and as many as you want.
// Artists and albums are lists until you choose Picture grid in Settings → Home page. The server keeps the choices (server/homegrids.go); gridrows.js says how the pictures are divided.
import { html, raw, api, get, plural, sleeveSvg, avatarSvg, toast, AuthError } from './lib.js';
import { tr, CALENDAR } from './i18n.js';
import { state, periodQuery, ic, empty, by, addViewObs, reduced } from './ui.js';
import { seg, activate } from './seg.js';
import { picker, setPicker, wirePickers } from './ctxmenu.js';
import { gridRows } from './gridrows.js';
import { rowsOf, toSaved, inTurn, keeper, reshape, filled } from './homerows.js';

const KINDS = ['artist', 'album'];
const TITLES = { artist: 'Top artists', album: 'Top albums', track: 'Top tracks', recent: 'Recently played' };
export const ORDER = ['artist', 'track', 'album', 'recent'], SIDE = ['track'], TRACKS = 5; // as the server sends them with /home
const MORE = { artist: 'More artists', album: 'More albums' };
const PERIODS = [['home', tr('Same as Home')], ['day', tr('Today')], ['week', CALENDAR ? tr('This week') : tr('Last 7 days')], ['month', CALENDAR ? tr('This month') : tr('Last 30 days')], ['quarter', tr('Last 90 days')], ['year', tr('This year')], ['all', tr('All time')]];
const FALLBACKS = [['', tr('Off')], ...PERIODS.slice(1)];
const LAYOUTS = [['even', tr('Even')], ['lead', tr('Big first')], ['steps', tr('Big to small')], ['mix', tr('Mixed')]];
const COLUMNS = [2, 3, 4, 5, 6, 8, 10].map((n) => [String(n), String(n)]);
const looks = (kind) => [['list', kind === 'album' ? tr('Row') : tr('List')], ['grid', tr('Picture grid')]];
const WIDTHS = [['page', tr('Container')], ['full', tr('Full width')]];
const MORES = [['button', tr('Button')], ['link', tr('Text link')], ['off', tr('Hidden')]];
const AMOUNTS = [4, 8, 12, 20, 30, 50, 100], AMOUNT_MAX = 200;
const phone = matchMedia('(max-width:860px)');
const PAGE = 1116; // px, the width of the page without its margins

/** Asks for what the grids on Home show, together with the rest of the page. */
export const askGrids = () => Promise.all(KINDS.map((kind) => (state.me?.grids?.[kind].on ? askPart(kind) : null)));
/** The top tracks, when Home shows others than the server sends along. Only the period of Home itself says what moved. */
export const askTracks = () => {
  const t = state.me?.grids?.track;
  return t?.on && (t.amount !== TRACKS || t.period !== 'home' || t.fallback) ? askPart('track', (p) => (p === state.period ? 'compare=1&' : '')) : null;
};
const periodName = (p) => PERIODS.find(([k]) => k === p)[1];
/** Next to Tracks on Home, when they are not from the period of Home. */
export const periodNote = (period) => (period === state.period ? '' : html`<small class="hgnow">${periodName(period)}</small>`);
export const showTracks = () => state.me?.grids?.track.on !== false;

/** "Load more" under Recently played. */
export const moreButton = () => ({ link: html`<button class="cplink morelink" type="button" id="moreRecent">${tr('Load more')} ${ic('down')}</button>`, off: '' }[state.me?.grids?.more]
  ?? html`<button class="btn ghost more" type="button" id="moreRecent">${tr('Load more')}</button>`);

/** Does this part share its row with another one that shows? */
const isHalf = (kind) => { const row = rowsOf(state.me?.grids || { order: ORDER, side: SIDE }).find((r) => r.includes(kind)); return row.length > 1 && (!row.includes('track') || showTracks()); };

/** The parts of Home in your order, in rows of one or two. entry(link, note) is the line with the way to the charts, which stays at the top, and what the lists are compared with, which belongs above the first list. */
export function inOrder(lists, blocks, entry) {
  const parts = rowsOf(state.me?.grids || { order: ORDER, side: SIDE }).map((r) => r.filter((k) => lists[k] || blocks[k])).filter((r) => r.length), at = parts.findIndex((r) => r.some((k) => lists[k]));
  const out = parts.map((r, i) => {
    const two = r.length > 1;
    if (!two && !lists[r[0]]) return blocks[r[0]];
    return html`${i === at ? entry(!i, true) : ''}<div class="cols hcols${two ? '' : ' one'}">${r.map((k) => lists[k] || html`<div>${blocks[k]}</div>`)}</div>`;
  });
  return html`${at ? entry(true, false) : ''}${out}`;
}
const chosen = (kind) => { const { period } = state.me.grids[kind]; return period === 'home' ? state.period : period; };
const askPart = (kind, extra = () => '') => {
  const g = state.me.grids[kind];
  return filled((p) => get(`top?${extra(p)}kind=${kind}&${periodQuery(p)}&limit=${g.amount}`), g.amount, chosen(kind), g.fallback);
};

/** The browser picks the file that fits: share is the part of the width a picture takes. */
const img = (id, share, wide) => `<img loading="lazy" decoding="async" src="/img/${encodeURIComponent(id)}/640" srcset="${[300, 640, 1000].map((w) => `/img/${encodeURIComponent(id)}/${w} ${w}w`).join(', ')}" sizes="${wide || phone.matches ? `${Math.ceil(100 * share)}vw` : `${Math.ceil(PAGE * share)}px`}" alt="">`;
function picture(it, kind, share) {
  const { names } = state.me.grids, half = isHalf(kind), wide = state.me.grids.wide && !half;
  const art = kind === 'artist' ? avatarSvg(it.id, it.title) : sleeveSvg(it.id, it.title), plays = plural(it.count, 'play', 'plays');
  const label = [it.title, it.sub, plays].filter(Boolean).join(', ');
  return html`<a class="gp" href="/${kind}/${it.id}"${names ? '' : html` title="${label}" aria-label="${label}"`}><span class="sl${it.image ? ' has-img' : ''}">${raw(art)}${raw(it.image ? img(it.image, half && !phone.matches ? share / 2 : share, wide) : '')}</span><span class="gt"><b class="t">${it.title}</b>${kind === 'album' && it.sub ? html`<span class="s">${by(it)}</span>` : ''}<span class="s num">${plays}</span></span></a>`;
}
function rows(items, kind) {
  if (!items.length) return empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.');
  const g = state.me.grids[kind];
  let at = 0;
  return html`${gridRows(items.length, isHalf(kind) ? Math.min(g.columns, 4) : g.columns, g.layout, phone.matches).map((r) => {
    const mine = items.slice(at, at += r.n);
    return html`<div class="gr ${r.lead}" style="--cols:${r.cols}">${mine.map((it, i) => picture(it, kind, (r.lead && !i ? 2 : 1) / r.cols))}</div>`;
  })}`;
}

export function homeGrid(kind, part) {
  if (!part) return '';
  const { gap, names } = state.me.grids, wide = state.me.grids.wide && !isHalf(kind), name = tr(TITLES[kind]);
  return html`<section class="hg${gap ? ' gap' : ''}${names ? '' : ' bare'}${wide ? ' wide' : ''}" data-hg="${kind}" data-now="${part.period}"><div class="hgtop"><h2><a class="hl" href="/${kind}s">${name} ${ic('next')}</a></h2>
    <div class="hgset">${picker(`data-hgper="${kind}"`, `${name}, ${tr('Period')}`, PERIODS, state.me.grids[kind].period)}${state.me.authed ? html`<a class="ibtn" href="/settings" data-to="homepage" aria-label="${tr('Settings')}" title="${tr('Settings')}">${ic('gear')}</a>` : ''}</div></div>
    <div class="hgrows">${rows(part.items, kind)}</div>
    <div class="hgmore"><a class="cplink" href="/${kind}s">${tr(MORE[kind])} ${ic('next')}</a></div></section>`;
}

const turn = inTurn();
/** state.me.grids is what the server has. Gives back what it was. */
const store = (opts) => turn(async () => { const was = state.me.grids; state.me.grids = await api('home-grids', opts); return was; });
const save = (change) => store({ method: 'POST', body: change });

export const keepRows = keeper((rows) => save(toSaved(rows)));
const NAMES = { artist: 'Artists', album: 'Albums', track: 'Tracks', recent: 'Recently played' };
export const partName = (kind) => tr(NAMES[kind]);

/** Another period redraws only that grid. Whoever is logged in keeps the choice, a visitor has it until the next visit. */
export function bindGrids(view) {
  const boxes = [...view.querySelectorAll('[data-hg]')];
  if (!boxes.length) return;
  const widths = new ResizeObserver(() => view.style.setProperty('--page', document.body.clientWidth + 'px')); // 100vw would count the room for the scrollbar
  widths.observe(document.body); addViewObs(widths);
  /** The button names the period you see, the menu marks the one you chose. */
  const sayPeriod = (box) => {
    const kind = box.dataset.hg, { now } = box.dataset;
    box.querySelector('.hgset [data-value]').textContent = periodName(now === chosen(kind) ? state.me.grids[kind].period : now);
  };
  const asked = {}, picked = {};
  const draw = async (box) => {
    const kind = box.dataset.hg, mine = asked[kind] = (asked[kind] || 0) + 1, { items, period } = await askPart(kind);
    if (mine !== asked[kind] || !box.isConnected) return;
    box.querySelector('.hgrows').innerHTML = rows(items, kind).__raw;
    box.dataset.now = period; sayPeriod(box);
  };
  boxes.forEach((box) => {
    wirePickers(box); sayPeriod(box);
    box.addEventListener('change', async (e) => {
      const kind = e.target.dataset.hgper; if (!kind) return;
      const sel = e.target, mine = picked[kind] = (picked[kind] || 0) + 1;
      try {
        if (state.me.authed) await save({ [kind]: { period: sel.value } }); else state.me.grids[kind].period = sel.value;
        await draw(box);
      } catch (err) {
        if (mine === picked[kind]) { setPicker(sel, state.me.grids[kind].period); sayPeriod(box); } // back to what the grid shows
        if (!(err instanceof AuthError)) toast(err.message || tr('Something went wrong'));
      }
    });
  });
  const turned = () => boxes.forEach((box) => draw(box).catch(() => {})); // a phone on its side has room for more
  phone.addEventListener('change', turned);
  addViewObs({ disconnect: () => phone.removeEventListener('change', turned) });
}

/* ---------- Settings → Home page ---------- */
const anyGrid = () => KINDS.some((k) => state.me.grids[k].on);
/** What a part shows now, in a few words under its name. */
function says(kind) {
  const g = state.me.grids, x = g[kind];
  if (kind === 'track' && !x.on) return tr('Hidden');
  const other = !phone.matches && isHalf(kind) && rowsOf(g).find((r) => r.includes(kind)).find((k) => k !== kind);
  const now = kind === 'recent' ? '' : kind === 'track' ? 'Top ' + x.amount : x.on ? `${tr('Picture grid')}, ${x.amount}` : kind === 'album' ? tr('Row') : tr('List');
  return [now, other && tr('next to {name}', { name: partName(other) })].filter(Boolean).join(' · ');
}
/** device: the settings of Home that only count here; settings.js listens to them. */
export function gridsCard(card, srow, gh, device) {
  const g = state.me?.grids;
  if (!g) return '';
  const tgl = (key, on, label) => html`<button type="button" role="switch" class="tgl" data-g="${key}" aria-checked="${String(on)}" aria-label="${label}"><i></i></button>`;
  const pick = (key, options, now, label) => html`<div data-g="${key}">${seg(options, now, { attr: 'data-gv', label })}</div>`;
  const amount = (kind) => srow('How many', html`<input class="field gnum num" type="number" inputmode="numeric" min="1" max="${AMOUNT_MAX}" step="1" required list="gamounts" value="${g[kind].amount}" data-g="${kind}.amount" aria-label="${partName(kind)}: ${tr('How many')}">`, 'Any number from 1 to 200.');
  const periods = (kind) => {
    const one = (key, label, options, hint) => srow(label, html`<div class="gper">${picker(`data-g="${kind}.${key}"`, `${partName(kind)}: ${tr(label)}`, options, g[kind][key])}</div>`, hint);
    return html`${one('period', 'Period', PERIODS, 'Same as Home follows the period you choose at the top of Home.')}
      ${one('fallback', 'When there are too few', FALLBACKS, 'Shows this period when the one above cannot fill the number you chose.')}`;
  };
  const grid = (kind) => {
    const x = g[kind], of = (what) => `${partName(kind)}: ${tr(what)}`;
    return html`${srow('Show as', pick(kind + '.on', looks(kind), x.on ? 'grid' : 'list', of('Show as')), kind === 'album' ? 'One row of covers, or a grid of large covers.' : 'A short list, or a grid of large photos.')}
      <div data-gmore="${kind}"${x.on ? '' : raw(' hidden')}>${amount(kind)}
      ${srow('Pictures in a row', pick(kind + '.columns', COLUMNS, String(x.columns), of('Pictures in a row')), 'Fewer means larger. A phone shows two or three.')}
      ${srow('Size of the pictures', pick(kind + '.layout', LAYOUTS, x.layout, of('Size of the pictures')), 'Big first makes number one four times as large.')}
      ${periods(kind)}</div>`;
  };
  const inside = {
    artist: () => grid('artist'), album: () => grid('album'),
    track: () => html`${srow('Show on Home', tgl('track.on', g.track.on, `${partName('track')}: ${tr('Show on Home')}`))}<div data-gmore="track"${g.track.on ? '' : raw(' hidden')}>${amount('track')}${periods('track')}</div>`,
    recent: () => srow('Button for more', pick('more', MORES, g.more, `${partName('recent')}: ${tr('Button for more')}`), 'Under the list, to see what you played before that.'),
  };
  const arrow = (kind, by, off) => html`<button type="button" class="ibtn" data-move="${kind}" data-by="${by}"${off ? raw(' disabled') : ''} aria-label="${tr(by < 0 ? '{name}: move up' : '{name}: move down', { name: partName(kind) })}">${ic(by < 0 ? 'up' : 'under')}</button>`;
  const line = (kind, i) => html`<section class="part fold" id="gp-${kind}" data-part="${kind}" aria-labelledby="gp-${kind}-h"><div class="fh"><button type="button" aria-expanded="false" aria-controls="gp-${kind}-b"><span class="ft"><span id="gp-${kind}-h">${partName(kind)}</span><small>${says(kind)}</small></span><span class="fs room"></span>${ic('down')}</button><div class="gord">${arrow(kind, -1, !i)}${arrow(kind, 1, i === g.order.length - 1)}</div></div>
      <div class="fw"><div class="fb" id="gp-${kind}-b">${inside[kind]()}</div></div></section>`;
  return card('grids-card', 'Home page', 'What you see on Home, from top to bottom. Open a part for its settings.', html`${srow('Order', html`<a class="btn ghost" href="/order">${tr('Drag the parts')}</a>`, phone.matches ? 'Drag the parts to where you want them.' : 'Drag the parts of Home to where you want them, also two next to each other.')}
    <div class="gparts">${g.order.map(line)}</div>
    <div class="gboth"${anyGrid() ? '' : raw(' hidden')}>${gh('All picture grids')}${srow('Names on the pictures', tgl('names', g.names, tr('Names on the pictures')))}
    ${srow('Space between the pictures', tgl('gap', g.gap, tr('Space between the pictures')))}
    ${srow('Width', pick('wide', WIDTHS, g.wide ? 'full' : 'page', tr('Width')), 'Full width runs from one side of the window to the other. Not for a grid next to another part.')}</div>
    ${srow('Back to default', html`<button class="btn ghost" type="button" data-greset>${tr('Reset')}</button>`, 'The parts, their order and their settings.')}
    <p class="gall">${tr('Everything above counts on all your devices, and for everyone who can open your page.')}</p>
    <div class="gdev">${gh('Only on this device')}${device}</div>
    <datalist id="gamounts">${AMOUNTS.map((n) => html`<option value="${n}"></option>`)}</datalist>`);
}

/** draw gives this card again, shown runs once it stands there. */
export function wireGrids(why, draw, shown) {
  const box = document.querySelector('#grids-card');
  if (!box) return;
  const sent = {};
  /** Saves one setting. back: shows what the server has, when this was the last try and it failed. */
  const send = (key, value, back) => {
    const [kind, one] = key.split('.'), mine = sent[key] = (sent[key] || 0) + 1;
    return save(one ? { [kind]: { [one]: value } } : { [kind]: value }).then(() => { told(); toast(tr('Saved')); }, (err) => {
      const g = state.me.grids;
      if (mine === sent[key]) back(one ? g[kind][one] : g[kind]);
      if (!(err instanceof AuthError)) toast(why(err));
    });
  };
  /** The settings that only count while this part is on. */
  const more = (key, on) => {
    const part = box.querySelector(`[data-gmore="${key.split('.')[0]}"]`);
    if (!part) return;
    part.hidden = !on;
    box.querySelector('.gboth').hidden = !box.querySelector('[data-g$=".on"] [data-gv=grid].on'); // without a grid there is nothing to set
    if (on) dispatchEvent(new Event('resize')); // the pills could not find their place while hidden
  };
  const redraw = () => {
    const t = document.createElement('template'), open = box.querySelector('.fold.open')?.id, device = box.querySelector('.gdev');
    t.innerHTML = draw().__raw; box.replaceChildren(...t.content.firstElementChild.childNodes);
    box.querySelector('.gdev').replaceWith(device); // not from the server, and settings.js already listens to it
    if (open) { const part = box.querySelector('#' + open); part.classList.add('open'); part.querySelector('.fh>button').setAttribute('aria-expanded', 'true'); }
    shown(); // the period menus work already: wirePickers listens to the whole page
  };
  const parts = () => [...box.querySelectorAll('.gparts>.part')];
  const told = () => parts().forEach((p) => { p.querySelector('.ft small').textContent = says(p.dataset.part); });
  /** The parts in the order of Home; they glide to their new place. */
  const inLine = () => {
    const { order } = state.me.grids, list = box.querySelector('.gparts'), was = new Map(parts().map((p) => [p, p.getBoundingClientRect().top]));
    const at = document.activeElement?.dataset?.move && list.contains(document.activeElement) ? document.activeElement : null;
    order.forEach((k, i) => {
      const p = list.querySelector(`[data-part="${k}"]`); list.append(p);
      p.querySelector('[data-by="-1"]').disabled = !i; p.querySelector('[data-by="1"]').disabled = i === order.length - 1;
    });
    told();
    if (at) (at.disabled ? at.parentElement.querySelector('.ibtn:not(:disabled)') : at).focus({ preventScroll: true }); // at the top or bottom only the way back is left
    if (!reduced()) was.forEach((top, p) => { const d = top - p.getBoundingClientRect().top; if (d) p.animate([{ translate: `0 ${d}px` }, { translate: '0 0' }], { duration: 260, easing: 'cubic-bezier(.2,.8,.2,1)' }); });
  };
  /** One place up or down. What stands next to each other on Home keeps its shape: the parts change places in it. */
  let wanted;
  const step = (b) => {
    const was = rowsOf(state.me.grids), flat = was.flat(), i = flat.indexOf(b.dataset.move), to = i + Number(b.dataset.by);
    if (to < 0 || to >= flat.length) return;
    [flat[i], flat[to]] = [flat[to], flat[i]];
    const next = wanted = reshape(was, flat);
    Object.assign(state.me.grids, toSaved(next)); inLine(); // it moves before it is saved
    keepRows(was, next).then(({ err, sure, newest }) => {
      Object.assign(state.me.grids, toSaved(newest ? sure : wanted));
      if (!newest) return;
      if (err) { if (box.isConnected) inLine(); oops(err); } else toast(tr('Saved'));
    });
  };
  const oops = (err) => { if (!(err instanceof AuthError)) toast(why(err)); };
  const reset = async () => {
    let was;
    try { was = await store({ method: 'DELETE' }); } catch (err) { oops(err); return; }
    redraw(); box.querySelector('[data-greset]').focus({ preventScroll: true });
    toast(tr('The home page is back to default'), { action: [tr('Undo'), () => save(was).then(() => { if (box.isConnected) redraw(); }).catch(oops)] });
  };
  const valueOf = (key, v) => (key === 'wide' ? v === 'full' : key.endsWith('.on') ? v === 'grid' : key.endsWith('columns') ? Number(v) : v);
  box.addEventListener('click', (e) => {
    if (e.target.closest('[data-greset]')) return void reset();
    const arrow = e.target.closest('[data-move]'); if (arrow) return void step(arrow);
    if (e.target.closest('.gdev')) return;
    const sw = e.target.closest('.tgl'), b = e.target.closest('[data-gv]');
    if (sw) {
      const key = sw.dataset.g, on = sw.getAttribute('aria-checked') !== 'true';
      const show = (v) => { sw.setAttribute('aria-checked', String(v)); more(key, v); };
      show(on);
      send(key, on, show);
    } else if (b && !b.classList.contains('on')) {
      const key = b.closest('[data-g]').dataset.g, all = [...b.closest('.seg').querySelectorAll('[data-gv]')];
      const show = (x) => { activate(x.closest('.seg'), x); if (key.endsWith('.on')) more(key, x.dataset.gv === 'grid'); };
      show(b);
      send(key, valueOf(key, b.dataset.gv), (v) => { const x = all.find((o) => valueOf(key, o.dataset.gv) === v); if (x) show(x); });
    }
  });
  box.addEventListener('change', (e) => {
    const f = e.target, key = f.dataset.g; if (!key) return;
    if (f.type !== 'number') return void send(key, f.value, (v) => setPicker(f, v));
    if (f.reportValidity()) send(key, Number(f.value), (v) => { f.value = v; });
  });
}
