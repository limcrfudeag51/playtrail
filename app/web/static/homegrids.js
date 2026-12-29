// What Home shows and in which order, and its picture grids: your top artists and albums, as large and as many as you want.
// Artists and albums are lists until you choose Picture grid in Settings → Home page. The server keeps the choices (server/homegrids.go); gridrows.js says how the pictures are divided.
import { html, raw, api, get, plural, sleeveSvg, avatarSvg, toast, AuthError } from './lib.js';
import { tr, CALENDAR } from './i18n.js';
import { state, periodQuery, ic, empty, by, addViewObs } from './ui.js';
import { seg, activate } from './seg.js';
import { picker, wirePickers } from './ctxmenu.js';
import { gridRows } from './gridrows.js';

const KINDS = ['artist', 'album'];
const TITLES = { artist: 'Top artists', album: 'Top albums', track: 'Top tracks', recent: 'Recently played' };
const ORDER = ['artist', 'track', 'album', 'recent'], TRACKS = 5; // as the server sends them with /home
const MORE = { artist: 'More artists', album: 'More albums' };
const PERIODS = [['home', tr('Same as Home')], ['day', tr('Today')], ['week', CALENDAR ? tr('This week') : tr('Last 7 days')], ['month', CALENDAR ? tr('This month') : tr('Last 30 days')], ['quarter', tr('Last 90 days')], ['year', tr('This year')], ['all', tr('All time')]];
const LAYOUTS = [['even', tr('Even')], ['lead', tr('Big first')], ['steps', tr('Big to small')], ['mix', tr('Mixed')]];
const COLUMNS = [2, 3, 4, 5, 6, 8, 10].map((n) => [String(n), String(n)]);
const LOOKS = [['list', tr('List')], ['grid', tr('Picture grid')]];
const WIDTHS = [['page', tr('Container')], ['full', tr('Full width')]];
const MORES = [['button', tr('Button')], ['link', tr('Text link')], ['off', tr('Hidden')]];
const AMOUNTS = [4, 8, 12, 20, 30, 50, 100], AMOUNT_MAX = 200;
const phone = matchMedia('(max-width:860px)');
const PAGE = 1116; // px, the width of the page without its margins

/** Asks for what the grids on Home show, together with the rest of the page. */
export const askGrids = () => Promise.all(KINDS.map((kind) => (state.me?.grids?.[kind].on ? ask(kind) : null)));
/** The top tracks, when Home shows another number than the server sends along. */
export const askTracks = () => {
  const t = state.me?.grids?.track;
  return t?.on && t.amount !== TRACKS ? get(`top?compare=1&kind=track&${periodQuery(state.period)}&limit=${t.amount}`) : null;
};
export const showTracks = () => state.me?.grids?.track.on !== false;

/** "Load more" under Recently played. */
export const moreButton = () => ({ link: html`<button class="cplink morelink" type="button" id="moreRecent">${tr('Load more')} ${ic('down')}</button>`, off: '' }[state.me?.grids?.more]
  ?? html`<button class="btn ghost more" type="button" id="moreRecent">${tr('Load more')}</button>`);

/** Two lists after each other belong together: they stand side by side. */
export const groups = (order, list) => order.reduce((out, k) => { const last = out.at(-1); if (list(k) && last?.length === 1 && list(last[0])) last.push(k); else out.push([k]); return out; }, []);
export const isList = (part) => part.hasAttribute('data-list');
const NAMES = { artist: 'Artists', album: 'Albums', track: 'Tracks', recent: 'Recently played' };
export const partName = (kind) => tr(NAMES[kind]);
/** The handle that moves a part of Home (homemove.js), for whoever is logged in. */
export const grip = (kind) => (state.me?.authed && state.me.grids ? html`<button type="button" class="ibtn grip" aria-label="${tr('Move {name}', { name: partName(kind) })}" title="${tr('Drag to move')}">${ic('grip')}</button>` : '');

/** The parts of Home in your order. hint belongs above the first list. */
export function inOrder(lists, blocks, hint) {
  const order = (state.me?.grids?.order || ORDER).filter((k) => lists[k] || blocks[k]);
  let above = hint;
  const out = groups(order, (k) => lists[k]).map((g) => {
    if (!lists[g[0]]) return html`<section class="hpart" data-part="${g[0]}">${blocks[g[0]]}</section>`;
    const row = html`${above}<div class="cols hcols${g.length > 1 ? '' : ' one'}">${g.map((k) => html`<div class="hpart" data-part="${k}" data-list>${lists[k]}</div>`)}</div>`;
    above = '';
    return row;
  });
  return html`${above}${out}`;
}
const ask = (kind) => {
  const g = state.me.grids[kind];
  return get(`top?kind=${kind}&${periodQuery(g.period === 'home' ? state.period : g.period)}&limit=${g.amount}`);
};

/** The browser picks the file that fits: share is the part of the width a picture takes. */
const img = (id, share, wide) => `<img loading="lazy" decoding="async" src="/img/${encodeURIComponent(id)}/640" srcset="${[300, 640, 1000].map((w) => `/img/${encodeURIComponent(id)}/${w} ${w}w`).join(', ')}" sizes="${wide || phone.matches ? `${Math.ceil(100 * share)}vw` : `${Math.ceil(PAGE * share)}px`}" alt="">`;
function picture(it, kind, share) {
  const { names, wide } = state.me.grids;
  const art = kind === 'artist' ? avatarSvg(it.id, it.title) : sleeveSvg(it.id, it.title), plays = plural(it.count, 'play', 'plays');
  const label = [it.title, it.sub, plays].filter(Boolean).join(', ');
  return html`<a class="gp" href="/${kind}/${it.id}"${names ? '' : html` title="${label}" aria-label="${label}"`}><span class="sl${it.image ? ' has-img' : ''}">${raw(art)}${raw(it.image ? img(it.image, share, wide) : '')}</span><span class="gt"><b class="t">${it.title}</b>${kind === 'album' && it.sub ? html`<span class="s">${by(it)}</span>` : ''}<span class="s num">${plays}</span></span></a>`;
}
function rows(items, kind) {
  if (!items.length) return empty('ear', 'Nothing in this period yet', 'As soon as you listen to something, it shows up here.');
  const g = state.me.grids[kind];
  let at = 0;
  return html`${gridRows(items.length, g.columns, g.layout, phone.matches).map((r) => {
    const mine = items.slice(at, at += r.n);
    return html`<div class="gr ${r.lead}" style="--cols:${r.cols}">${mine.map((it, i) => picture(it, kind, (r.lead && !i ? 2 : 1) / r.cols))}</div>`;
  })}`;
}

export function homeGrid(kind, items) {
  if (!items) return '';
  const { gap, names, wide } = state.me.grids, name = tr(TITLES[kind]);
  return html`<section class="hg${gap ? ' gap' : ''}${names ? '' : ' bare'}${wide ? ' wide' : ''}" data-hg="${kind}"><div class="hgtop"><h2><a class="hl" href="/${kind}s">${name} ${ic('next')}</a></h2>
    <div class="hgset">${picker(`data-hgper="${kind}"`, `${name}, ${tr('Period')}`, PERIODS, state.me.grids[kind].period)}${state.me.authed ? html`<a class="ibtn" href="/settings" data-to="homepage" aria-label="${tr('Settings')}" title="${tr('Settings')}">${ic('gear')}</a>` : ''}${grip(kind)}</div></div>
    <div class="hgrows">${rows(items, kind)}</div>
    <div class="hgmore"><a class="cplink" href="/${kind}s">${tr(MORE[kind])} ${ic('next')}</a></div></section>`;
}

const save = async (change) => { state.me.grids = await api('home-grids', { method: 'POST', body: change }); };

export const saveOrder = (order) => save({ order });

/** Another period redraws only that grid. Whoever is logged in keeps the choice, a visitor has it until the next visit. */
export function bindGrids(view) {
  const boxes = [...view.querySelectorAll('[data-hg]')];
  if (!boxes.length) return;
  const widths = new ResizeObserver(() => view.style.setProperty('--page', document.body.clientWidth + 'px')); // 100vw would count the room for the scrollbar
  widths.observe(document.body); addViewObs(widths);
  const asked = {};
  const draw = async (box) => {
    const kind = box.dataset.hg, mine = asked[kind] = (asked[kind] || 0) + 1, items = await ask(kind);
    if (mine === asked[kind] && box.isConnected) box.querySelector('.hgrows').innerHTML = rows(items, kind).__raw;
  };
  boxes.forEach((box) => {
    wirePickers(box);
    box.addEventListener('change', async (e) => {
      const kind = e.target.dataset.hgper; if (!kind) return;
      state.me.grids[kind].period = e.target.value;
      try {
        if (state.me.authed) await save({ [kind]: { period: e.target.value } });
        await draw(box);
      } catch (err) { if (!(err instanceof AuthError)) toast(err.message || tr('Something went wrong')); }
    });
  });
  const turn = () => boxes.forEach((box) => draw(box).catch(() => {})); // a phone on its side has room for more
  phone.addEventListener('change', turn);
  addViewObs({ disconnect: () => phone.removeEventListener('change', turn) });
}

/* ---------- Settings → Home page ---------- */
export function gridsCard(card, srow, gh) {
  const g = state.me?.grids;
  if (!g) return '';
  const tgl = (key, on, label) => html`<button type="button" role="switch" class="tgl" data-g="${key}" aria-checked="${String(on)}" aria-label="${label}"><i></i></button>`;
  const pick = (key, options, now, label) => html`<div data-g="${key}">${seg(options, now, { attr: 'data-gv', label })}</div>`;
  const part = (kind) => {
    const x = g[kind], name = tr(TITLES[kind]), of = (what) => `${name}: ${tr(what)}`;
    return html`${gh(TITLES[kind])}${srow('Show as', pick(kind + '.on', LOOKS, x.on ? 'grid' : 'list', of('Show as')))}
      <div data-gmore="${kind}"${x.on ? '' : raw(' hidden')}>${srow('How many', amount(kind, x.amount), 'Any number from 1 to 200.')}
      ${srow('Layout', pick(kind + '.layout', LAYOUTS, x.layout, of('Layout')), 'Big first makes number one four times as large.')}
      ${srow('Pictures in a row', pick(kind + '.columns', COLUMNS, String(x.columns), of('Pictures in a row')), 'Fewer means larger. A phone shows two or three.')}
      ${srow('Period', html`<div class="gper">${picker(`data-g="${kind}.period"`, of('Period'), PERIODS, x.period)}</div>`)}</div>`;
  };
  const amount = (kind, now) => html`<input class="field gnum num" type="number" inputmode="numeric" min="1" max="${AMOUNT_MAX}" step="1" required list="gamounts" value="${now}" data-g="${kind}.amount" aria-label="${tr(TITLES[kind])}: ${tr('How many')}">`;
  const move = (kind, by, off) => html`<button type="button" class="ibtn" data-move="${kind}" data-by="${by}"${off ? raw(' disabled') : ''} aria-label="${tr(by < 0 ? '{name}: move up' : '{name}: move down', { name: tr(TITLES[kind]) })}">${ic('down')}</button>`;
  return card('grids-card', 'Home page', 'What Home shows and in which order. On all your devices, and for everyone who can open your page.', html`${gh('Order')}<p class="muted small">${tr('You can also drag the parts on Home itself.')}</p>
    <div id="gorder">${g.order.map((kind, i) => srow(TITLES[kind], html`<div class="gord">${move(kind, -1, !i)}${move(kind, 1, i === g.order.length - 1)}</div>`))}</div>
    ${KINDS.map(part)}
    ${gh(TITLES.track)}${srow('Show on Home', tgl('track.on', g.track.on, `${tr(TITLES.track)}: ${tr('Show on Home')}`))}
    <div data-gmore="track"${g.track.on ? '' : raw(' hidden')}>${srow('How many', amount('track', g.track.amount), 'Any number from 1 to 200.')}</div>
    ${gh(TITLES.recent)}${srow('Load more', pick('more', MORES, g.more, `${tr(TITLES.recent)}: ${tr('Load more')}`), 'The link stands on the left.')}
    ${gh('Both picture grids')}${srow('Names on the pictures', tgl('names', g.names, tr('Names on the pictures')))}
    ${srow('Space between the pictures', tgl('gap', g.gap, tr('Space between the pictures')))}
    ${srow('Width', pick('wide', WIDTHS, g.wide ? 'full' : 'page', tr('Width')), 'Full width runs from one side of the window to the other.')}
    <datalist id="gamounts">${AMOUNTS.map((n) => html`<option value="${n}"></option>`)}</datalist>`);
}

export function wireGrids(why) {
  const box = document.querySelector('#grids-card');
  if (!box) return;
  const send = (key, value) => {
    const [kind, one] = key.split('.');
    return save(one ? { [kind]: { [one]: value } } : { [kind]: value }).then(() => { toast(tr('Saved')); return true; }, (err) => { if (!(err instanceof AuthError)) toast(why(err)); return false; });
  };
  const reorder = async (b) => {
    const list = box.querySelector('#gorder'), row = b.closest('.srow'), up = b.dataset.by < 0;
    const put = (forward) => {
      if (forward) row.previousElementSibling.before(row); else row.nextElementSibling.after(row);
      [...list.children].forEach((r, i, all) => { const [u, d] = r.querySelectorAll('.ibtn'); u.disabled = !i; d.disabled = i === all.length - 1; });
      (b.disabled ? row.querySelector('.ibtn:not(:disabled)') : b).focus();
    };
    put(up);
    if (!(await send('order', [...list.querySelectorAll('[data-by="1"]')].map((x) => x.dataset.move)))) put(!up);
  };
  /** The settings that only count while this part is on. */
  const more = (key, on) => {
    const part = box.querySelector(`[data-gmore="${key.split('.')[0]}"]`);
    if (!part) return;
    part.hidden = !on;
    if (on) dispatchEvent(new Event('resize')); // the pills could not find their place while hidden
  };
  const valueOf = (key, v) => (key === 'wide' ? v === 'full' : key.endsWith('.on') ? v === 'grid' : key.endsWith('columns') ? Number(v) : v);
  box.addEventListener('click', async (e) => {
    const mover = e.target.closest('[data-move]'); if (mover) return reorder(mover);
    const sw = e.target.closest('.tgl'), b = e.target.closest('[data-gv]');
    if (sw) {
      const key = sw.dataset.g, on = sw.getAttribute('aria-checked') !== 'true';
      const show = (v) => { sw.setAttribute('aria-checked', String(v)); more(key, v); };
      show(on);
      if (!(await send(key, on))) show(!on);
    } else if (b && !b.classList.contains('on')) {
      const key = b.closest('[data-g]').dataset.g, was = b.closest('.seg').querySelector('.on');
      const show = (x) => { activate(x.closest('.seg'), x); if (key.endsWith('.on')) more(key, x.dataset.gv === 'grid'); };
      show(b);
      if (!(await send(key, valueOf(key, b.dataset.gv))) && was) show(was);
    }
  });
  box.addEventListener('change', (e) => {
    const f = e.target, key = f.dataset.g; if (!key) return;
    if (f.type !== 'number') return void send(key, f.value);
    if (f.reportValidity()) send(key, Number(f.value));
  });
}
