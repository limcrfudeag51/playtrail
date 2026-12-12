import { seg, activate, segs, place } from './seg.js';
import { MODES, appMode, setAppMode, LOGOS, logoMode, setLogoMode, logo } from './apps.js';
import { SCHEMES, PALETTES, LAYOUTS, scheme, palette, setScheme, setPalette, banner, setBanner, layout, setLayout } from './theme.js';
import { dupesCard, wireDupes } from './dupes.js';
import { usersCard, wireUsers } from './users.js';
import { tr, LANG, LANGS, setLang, WEEK, CLOCK, NUMS, setPref } from './i18n.js';
import { ic, navigate } from './app.js';
import { html, raw, esc, api, apiDownload, dropPictures, AuthError, fmtNum, plural, fmtDate, ago, toast, confirmModal, updatesOn, setUpdates, checkUpdate } from './lib.js';

const $ = (s) => document.querySelector(s);

/** A failed request becomes a readable sentence; a dead network is not "Something went wrong". */
const why = (e) => e.message || tr('Something went wrong');

/** Loads one block; if it fails the rest of the page still works and that block says so. */
const load = async (path) => { try { return await api(path); } catch (e) { if (e instanceof AuthError) throw e; return { failed: why(e) }; } };

/** Runs a button action once at a time, always re-enables the button and never swallows a failure. */
async function act(btn, fn) {
  if (btn.disabled) return;
  btn.disabled = true;
  try { await fn(); }
  catch (e) { if (!(e instanceof AuthError)) toast(why(e)); }
  finally { btn.disabled = false; }
}

const bad = (what, msg) => html`<div class="warn" role="alert"><div><b>${tr('{what} failed to load.', { what: tr(what) })}</b><div>${msg}</div></div><button class="btn ghost" type="button" data-reload>${tr('Try again')}</button></div>`;

const CARD_IC = { 'tokens-card': 'key', 'nd-card': 'navidrome', 'img-card': 'image', 'imp-card': 'inbox', 'dup-card': 'copy', 'bk-card': 'box', 'view-card': 'palette', 'upd-card': 'refresh', 'users-card': 'users', 'acc-card': 'user' };
/** The parts of the page: [section, card id, title], per group. */
const GROUPS = [['app', 'General', [['display', 'view-card', 'Display'], ['updates', 'upd-card', 'Updates']]], ['connect', 'Connect', [['keys', 'tokens-card', 'API keys'], ['navidrome', 'nd-card', 'Navidrome']]],
  ['data', 'Data', [['pictures', 'img-card', 'Pictures'], ['import', 'imp-card', 'Import'], ['duplicates', 'dup-card', 'Duplicates'], ['backup', 'bk-card', 'Backup']]],
  ['access', 'Access', [['account', 'acc-card', 'Account'], ['users', 'users-card', 'Users']]]];
const SEC_OF = Object.fromEntries(GROUPS.flatMap(([, , xs]) => xs.map(([s, c]) => [c, s])));
let cur = 'display', lay = 'side'; // the open part survives a refresh of the page
/** Opens settings on one part: as a page, or in the window when that layout is chosen. */
export function openSettings(sec, go) {
  if (sec) { cur = sec; jumped = true; }
  if (layout() === 'window' && location.pathname !== '/settings') openWindow(); else go();
}
const cic = (id) => (id === 'nd-card' ? html`<span class="cic">${raw(logo('navidrome', 'i'))}</span>` : CARD_IC[id] ? html`<span class="cic">${ic(CARD_IC[id])}</span>` : '');
const card = (id, title, intro, body, badge = '') => html`<section class="sec card" id="${id}" data-s="${SEC_OF[id]}" aria-labelledby="${id}-h"><div class="chead"><h3 id="${id}-h">${lay === 'list' ? html`<button type="button" class="sx" data-go="${SEC_OF[id]}" aria-expanded="false">${cic(id)}${tr(title)}${ic('down')}</button>` : html`${cic(id)}${tr(title)}`}</h3>${badge ? html`<span class="badge">${tr(badge)}</span>` : ''}</div>${intro ? html`<p>${typeof intro === 'string' ? tr(intro) : intro}</p>` : ''}${body}</section>`;
/** A setting with its name on the left and the control on the right (wraps under it on a phone). */
const srow = (title, control, note = '') => html`<div class="srow"><div><h4>${tr(title)}</h4>${note ? html`<p>${tr(note)}</p>` : ''}</div>${control}</div>`;
/** A file picker that looks like a button; the chosen file name replaces the label. */
const filePick = (attrs, label) => html`<label class="btn ghost filebtn"><input class="vh" type="file" name="file" ${raw(attrs)}>${ic('clip')}<span data-fname>${tr(label)}</span></label>`;
const group = (id, title, cards) => html`<section class="sgroup" id="${id}" data-g="${id}" aria-labelledby="${id}-h"><h2 class="grp" id="${id}-h">${tr(title)}</h2><div class="sgrid">${cards}</div></section>`;

export async function settingsPage(win = false) {
  const [tokens, importers, nd, img, me] = await Promise.all([load('tokens'), load('importers'), load('navidrome'), load('images'), load('me')]);
  const people = me.admin ? await load('users') : null;
  const url = location.origin + '/apis/listenbrainz/1';
  const imp = Array.isArray(importers) ? importers : [];
  lay = win ? 'side' : layout();
  const groups = GROUPS.map(([g, label, xs]) => [g, label, xs.filter(([sec]) => sec !== 'users' || people)]);
  if (!groups.some(([, , xs]) => xs.some(([sec]) => sec === cur))) cur = 'display';
  return { title: tr('Settings'), body: html`<div class="sset l-${lay}${win ? ' win' : ''}"><h1 class="ttl">${tr('Settings')}</h1>
    <div class="stabs" role="tablist" aria-label="${tr('Settings')}"><i class="sbar" aria-hidden="true"></i>${groups.map(([g, label, xs]) => html`<button type="button" role="tab" data-sg="${g}" data-first="${xs[0][0]}">${tr(label)}</button>`)}</div>
    <div class="sbody">
    <nav class="snav" aria-label="${tr('Settings')}"><i class="spill" aria-hidden="true"></i>${groups.map(([g, label, xs]) => html`<p class="sgl" data-gl="${g}">${tr(label)}</p>${xs.map(([sec, id, t]) => html`<button type="button" data-go="${sec}">${cic(id)}<span>${tr(t)}</span>${ic('next')}</button>`)}`)}</nav>
    <div class="spane"><button type="button" class="sback">${ic('back')}${tr('Settings')}</button>
    ${group('app', 'General', html`
    ${card('view-card', 'Display', '', html`${srow('Light or dark', html`<div id="scheme">${seg(SCHEMES, scheme(), { attr: 'data-scheme', label: tr('Light or dark') })}</div>`)}
      ${srow('Language', html`<div id="lang">${seg(LANGS, LANG, { attr: 'data-lang', label: tr('Language') })}</div>`)}
      ${srow('Week starts on', html`<div data-pref="playtrail-week">${seg([['mon', tr('Monday')], ['sun', tr('Sunday')]], WEEK, { attr: 'data-v', label: tr('Week starts on') })}</div>`, 'For the calendar and the grid of days on Home.')}
      ${srow('Time', html`<div data-pref="playtrail-clock">${seg([['24', '13:46'], ['12', '1:46 PM']], CLOCK, { attr: 'data-v', label: tr('Time') })}</div>`)}
      ${srow('Numbers', html`<div data-pref="playtrail-nums">${seg([['dot', '1.044'], ['comma', '1,044'], ['none', '1044']], NUMS, { attr: 'data-v', label: tr('Numbers') })}</div>`)}
      ${srow('Picture banner', html`<button type="button" role="switch" class="tgl" id="banner" aria-checked="${String(banner() === 'on')}" aria-label="${tr('Picture banner')}"><i></i></button>`, 'A large cover or artist photo on artist and album pages.')}
      ${srow('Settings layout', html`<div id="slayout">${seg(LAYOUTS.map(([k, l]) => [k, tr(l)]), layout(), { attr: 'data-slay', label: tr('Settings layout') })}</div>`, 'How this page is laid out.')}
      ${srow('App logos', html`<div id="logos">${seg(LOGOS, logoMode(), { attr: 'data-logo', label: tr('App logos') })}</div>`, 'How the app logos in your history look.')}
      ${srow('Apps in your history', html`<div id="appmode">${seg(MODES, appMode(), { attr: 'data-appmode', label: tr('Show apps as') })}</div>`, 'Shown as an icon, a name or both.')}
      <div class="sub"><h4>${tr('Theme')}</h4><p>${tr('Every theme has a light and a dark side.')}</p><div class="sws" id="pals">${PALETTES.map(swatch)}</div></div>`)}
    ${card('upd-card', 'Updates', '', html`${srow('Check for updates', html`<button type="button" role="switch" class="tgl" id="upd" aria-checked="${String(updatesOn())}" aria-label="${tr('Check for updates')}"><i></i></button>`, 'Your server asks GitHub every few hours whether a newer Playtrail is out.')}
      <div class="srow"><p class="updstate" id="updstate" aria-live="polite"></p><button type="button" class="btn ghost" id="updnow">${ic('refresh')}${tr('Check now')}</button></div>`)}`)}
    ${group('connect', 'Connect', html`
    ${card('tokens-card', 'API keys', html`${tr('Use a key to send what you listen to to Playtrail (for example with multi-scrobbler). Address:')} <span class="code">${url}</span>`, Array.isArray(tokens) ? html`
      <div class="list" id="tokens">${tokenRows(tokens)}</div>
      <form class="inline" id="newtoken"><input class="field" name="label" placeholder="${tr('Name, e.g. multi-scrobbler')}" required maxlength="60" aria-label="${tr('Name of the key')}" autocomplete="off"><button class="btn" type="submit">${ic('plus')}${tr('Create key')}</button></form>
      <div id="newtokenout" aria-live="polite"></div>` : bad('API keys', tokens.failed))}
    ${card('nd-card', 'Navidrome', 'Shows which app plays through Navidrome. Your password is not stored.', nd.failed ? bad('Navidrome', nd.failed) : html`
      <div id="ndstate">${ndState(nd)}</div>
      ${nd.env ? '' : html`<form id="nd"><div class="sfields"><input class="field" name="url" value="${nd.url || 'http://' + location.hostname + ':4533'}" placeholder="${tr('Navidrome address')}" required aria-label="${tr('Navidrome address')}" autocomplete="off" inputmode="url" autocapitalize="off" spellcheck="false">
        <input class="field" name="user" value="${nd.user}" placeholder="${tr('Username')}" required aria-label="${tr('Navidrome username')}" autocomplete="off" autocapitalize="off">
        <input class="field" name="password" type="password" placeholder="${tr('Password')}" required aria-label="${tr('Navidrome password')}" autocomplete="new-password"></div>
        <div class="inline"><button class="btn" type="submit">${ic('plug')}${tr(nd.on ? 'Reconnect' : 'Connect')}</button>${nd.on ? html`<button class="btn ghost" type="button" id="ndoff">${tr('Disconnect')}</button>` : ''}</div></form>`}`, nd.failed ? '' : nd.on ? 'Connected' : nd.env ? 'Set on the server' : 'Not connected')}`)}
    ${group('data', 'Data', html`
    ${card('img-card', 'Pictures', '', img.failed ? bad('Pictures', img.failed) : html`<p id="imgstate" aria-live="polite">${imgText(img)}</p>
      <div class="inline"><button class="btn ghost" id="imgretry" type="button">${ic('refresh')}${tr('Search again')}</button><button class="btn ghost" id="imgcheck" type="button">${ic('search')}${tr('Check covers')}</button></div>
      <p class="note">${tr('Runs in the background. "Check covers" looks for better covers for singles.')}</p>`)}
    ${card('imp-card', 'Import', 'Bring in your history from another service. Listens already in Playtrail are skipped.', imp.length ? html`<form id="imp"><div class="inline"><select class="field" name="source" aria-label="${tr('Source')}">${imp.map((i) => html`<option value="${i.id}">${i.name}</option>`)}</select>
        ${filePick('multiple', 'Choose files')}<button class="btn" type="submit">${ic('inbox')}${tr('Import')}</button></div>
        <p id="hint" class="note">${tr(imp[0].hint)}</p><div id="impout" class="muted" aria-live="polite"></div></form>` : bad('Import sources', importers.failed || tr('No sources found.')))}
    ${card('dup-card', 'Duplicates', '', dupesCard)}
    ${card('bk-card', 'Backup', 'One file with your listens, settings and pictures. Navidrome and API keys are left out.', html`
      <div class="inline"><button class="btn ghost" id="expbtn" type="button">${ic('download')}${tr('Download backup')}</button></div>
      <form id="restore" class="sub risky">${srow('Restore', html`<div class="inline">${filePick('accept=".zip,application/zip"', 'Choose backup')}<button class="btn ghost danger-t" type="submit">${ic('upload')}${tr('Restore')}</button></div>`, 'Replaces your current data. A copy is saved first.')}<div id="resout" class="muted" aria-live="polite"></div></form>`)}`)}
    ${group('access', 'Access', html`
    ${card('acc-card', 'Account', me.username ? html`${tr('Logged in as')} <b>${me.username}</b>.` : '', html`${me.authed && !me.admin ? html`
      <form class="sub" id="ownpw"><h4>${tr('Change password')}</h4><p>${tr('This logs you out on your other devices.')}</p><input type="text" name="username" value="${me.username}" autocomplete="username" hidden>
        <div class="sfields"><input class="field" name="current" type="password" placeholder="${tr('Current password')}" required aria-label="${tr('Current password')}" autocomplete="current-password">
        <input class="field" name="password" type="password" placeholder="${tr('New password')}" required minlength="8" aria-label="${tr('New password')}" autocomplete="new-password"></div><div class="inline"><button class="btn" type="submit">${tr('Save password')}</button></div></form>` : ''}<div class="sub risky"><button class="btn ghost danger-t" id="logout" type="button">${ic('logout')}${tr('Log out')}</button></div>`)}
    ${people ? usersCard(people, card, bad) : ''}`)}
    </div></div></div>`,
  after() {
    const refresh = () => document.dispatchEvent(new Event('playtrail:refresh'));
    const hints = Object.fromEntries(imp.map((i) => [i.id, i.hint]));
    document.querySelectorAll('[data-reload]').forEach((b) => b.addEventListener('click', refresh));
    document.querySelectorAll('.filebtn input').forEach((i) => i.addEventListener('change', () => { const s = i.parentElement.querySelector('[data-fname]'); s.dataset.empty ||= s.textContent; s.textContent = [...i.files].map((f) => f.name).join(', ') || s.dataset.empty; }));
    wireLayout([...document.querySelectorAll('.sset')].pop());
    $('#slayout')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-slay]'); if (!b || b.classList.contains('on')) return;
      const v = b.dataset.slay; setLayout(v); activate(b.closest('.seg'), b);
      toast(tr(v === 'window' ? 'The gear now opens the settings in a window' : 'Saved'));
      if (win) { document.querySelector('dialog.swin')?.close(); if (v !== 'window') navigate('/settings'); } else if (v !== 'window') refresh();
    });
    wireDupes(why);
    wireUsers(act, refresh);
    document.querySelectorAll('[data-jump]').forEach((a) => a.addEventListener('click', (e) => {
      e.preventDefault(); document.getElementById(a.dataset.jump)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    }));
    $('#imp select')?.addEventListener('change', (e) => { $('#hint').textContent = tr(hints[e.target.value] || ''); });
    const reloadTokens = async () => { $('#tokens').innerHTML = tokenRows(await api('tokens')).__raw; };
    $('#tokens')?.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-del]'); if (!b) return;
      if (!(await confirmModal(tr('Delete this key? Apps that use it can no longer scrobble.'), { okLabel: tr('Delete'), danger: true }))) return;
      await act(b, async () => { await api('tokens/' + b.dataset.del, { method: 'DELETE' }); await reloadTokens(); });
    });
    $('#newtoken')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button'), async () => {
        const r = await api('tokens', { method: 'POST', body: { label: f.label.value.trim() } });
        $('#newtokenout').innerHTML = html`<div class="newkey"><p>${tr('Copy this key now, it is shown only once:')}</p><div class="keyrow"><span class="code">${r.token}</span><button class="btn ghost" type="button" data-copy="${r.token}">${tr('Copy')}</button></div></div>`.__raw;
        f.reset();
        try { await reloadTokens(); } catch (err) { toast(why(err)); } // the key exists even if the list refresh fails
      });
    });
    $('#newtokenout')?.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-copy]'); if (!b) return;
      try { await navigator.clipboard.writeText(b.dataset.copy); b.textContent = tr('Copied'); }
      catch { // no clipboard access (plain http): select the key so it can be copied by hand
        const sel = getSelection(), r = document.createRange(); r.selectNodeContents(b.previousElementSibling); sel.removeAllRanges(); sel.addRange(r);
        toast(tr('Copying does not work here; the key is selected, copy it yourself'));
      }
    });
    $('#nd')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button[type=submit]'), async () => {
        await api('navidrome', { method: 'POST', body: { url: f.url.value, user: f.user.value, password: f.password.value } });
        f.password.value = ''; toast(tr('Connected to Navidrome')); refresh();
      });
    });
    $('#imgretry')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const r = await api('images/retry', { method: 'POST', body: {} }); $('#imgstate').textContent = imgText(r); toast(tr('Searching again'));
    }));
    $('#imgcheck')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const r = await api('images/recheck', { method: 'POST', body: {} }); toast(tr('Checking {n}', { n: plural(r.checking, 'album', 'albums') }));
    }));
    $('#ndoff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('navidrome', { method: 'DELETE' }); refresh(); }));
    $('#imp')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target, out = $('#impout');
      if (![...f.file.files].some((x) => x.size)) { out.textContent = tr('Choose a file that is not empty first.'); return; }
      const lock = (on) => f.querySelectorAll('select,input,button').forEach((x) => (x.disabled = on));
      const body = new FormData(f), source = f.source.value; // read before lock(): disabled fields are left out of a form
      lock(true); out.textContent = tr('Importing… keep this page open, this can take a while.');
      api('import/' + source, { method: 'POST', body })
        .then((r) => { out.textContent = tr('Done: {a} added, {b} already there, {c} skipped (incomplete).', { a: fmtNum(r.added), b: fmtNum(r.skipped), c: fmtNum(r.invalid) }); f.file.value = ''; f.file.dispatchEvent(new Event('change')); })
        .catch((err) => { if (!(err instanceof AuthError)) out.textContent = why(err); })
        .finally(() => lock(false));
    });
    $('#expbtn')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await apiDownload('export', 'playtrail-backup.zip'); }));
    $('#restore')?.addEventListener('submit', async (e) => {
      e.preventDefault(); const f = e.target, out = $('#resout');
      if (!f.file.files[0]?.size) { out.textContent = tr('Choose a backup file (.zip) first.'); return; }
      if (!(await confirmModal(tr('All current data will be replaced by the backup. Continue?'), { okLabel: tr('Restore'), danger: true }))) return;
      const lock = (on) => f.querySelectorAll('input,button').forEach((x) => (x.disabled = on));
      const body = new FormData(f); // read before lock(): disabled fields are left out of a form
      lock(true); out.textContent = tr('Restoring… keep this page open.');
      try {
        const r = await api('restore', { method: 'POST', body });
        out.textContent = tr('Restored: {n}.', { n: plural(r.listens, 'listen', 'listens') }); f.file.value = ''; f.file.dispatchEvent(new Event('change'));
        setTimeout(refresh, 1200);
      } catch (err) { if (!(err instanceof AuthError)) out.textContent = why(err); }
      lock(false);
    });
    $('#appmode')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-appmode]'); if (!b || b.classList.contains('on')) return;
      setAppMode(b.dataset.appmode); activate(b.closest('.seg'), b); toast(tr('Saved'));
    });
    $('#logos')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-logo]'); if (!b || b.classList.contains('on')) return;
      setLogoMode(b.dataset.logo); activate(b.closest('.seg'), b); toast(tr('Saved'));
    });
    const updState = (now = false) => { const box = $('#updstate'); if (!box) return; if (!now && !updatesOn()) { box.textContent = tr('Automatic checks are off.'); return; } box.textContent = tr('Checking…'); return checkUpdate(now).then((u) => { box.innerHTML = !u ? esc(tr('Could not check for updates.')) : u.newer ? html`<a href="${u.url}" target="_blank" rel="noopener">${tr('{v} is available', { v: u.latest })} ${ic('next')}</a>`.__raw : esc(tr('You have the newest version ({v}).', { v: u.current })); return u; }); };
    updState();
    $('#updnow')?.addEventListener('click', (e) => { const b = e.currentTarget; b.classList.add('spin'); act(b, async () => { const [u] = await Promise.all([updState(true), new Promise((ok) => setTimeout(ok, 700))]); toast(!u ? tr('Could not check for updates.') : u.newer ? tr('New update found: {v}', { v: u.latest }) : tr('No new update')); }).finally(() => b.classList.remove('spin')); }); // at least one turn, so a fast answer still shows it looked
    $('#upd')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setUpdates(on); updState(); toast(tr('Saved'));
    });
    $('#banner')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setBanner(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    document.querySelectorAll('[data-pref]').forEach((p) => p.addEventListener('click', (e) => {
      const b = e.target.closest('[data-v]'); if (b && !b.classList.contains('on')) setPref(p.dataset.pref, b.dataset.v); // reloads, so every list follows
    }));
    $('#lang')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-lang]'); if (b && !b.classList.contains('on')) setLang(b.dataset.lang);
    });
    $('#scheme')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-scheme]'); if (b && !b.classList.contains('on')) setScheme(b.dataset.scheme);
    });
    $('#pals')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-skin]'); if (!b || b.classList.contains('on')) return;
      setPalette(b.dataset.skin);
      $('#pals').querySelectorAll('.sw').forEach((x) => { x.classList.toggle('on', x === b); x.setAttribute('aria-pressed', String(x === b)); });
    });
    $('#ownpw')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button'), async () => {
        await api('password', { method: 'POST', body: { current: f.current.value, password: f.password.value } });
        f.reset(); toast(tr('Password changed'));
      });
    });
    $('#logout')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('logout', { method: 'POST', body: {} }); await dropPictures(); location.assign('/'); }));
  } };
}

const calm = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
const EASE = 'cubic-bezier(.2,.8,.2,1)';
let jumped = false; // came for one part (a link on Home): on a phone open it straight away
/** One page, four layouts: the menu, tabs and fold-outs only choose which part is shown. */
function wireLayout(root) {
  const phone = () => matchMedia('(max-width:760px)').matches;
  const cards = [...root.querySelectorAll('.sec.card')];
  const before = () => new Map(cards.map((c) => [c, [c.offsetHeight, c.classList.contains('open')]]));
  const glide = () => { // the menu highlight and the tab underline move to the chosen one
    segs(root).forEach((s) => place(s, s)); // cards that just became visible, sit in the window or changed width were measured at width 0 or at another size
    const on = root.querySelector('.snav .on'), pill = root.querySelector('.spill');
    if (on && pill) { pill.style.transform = `translateY(${on.offsetTop}px)`; pill.style.height = on.offsetHeight + 'px'; }
    const t = root.querySelector('.stabs .on'), bar = root.querySelector('.sbar');
    if (t && bar) { bar.style.transform = `translateX(${t.offsetLeft}px)`; bar.style.width = t.offsetWidth + 'px'; }
  };
  const animate = (was) => {
    if (calm()) return;
    if (lay === 'list') { // the card grows open (or folds shut) instead of jumping
      cards.forEach((c) => {
        const [h, open] = was.get(c); if (open === c.classList.contains('open')) return;
        c.style.overflow = 'hidden';
        c.animate([{ height: h + 'px' }, { height: c.offsetHeight + 'px' }], { duration: 300, easing: EASE }).onfinish = () => c.style.removeProperty('overflow');
        if (!open) [...c.children].slice(1).forEach((x) => x.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 260, delay: 60, easing: 'ease-out', fill: 'backwards' }));
      });
    } else {
      const shown = lay === 'tabs' ? cards.filter((c) => !c.closest('.sgroup').hidden) : cards.filter((c) => !c.hidden);
      shown.forEach((c, k) => c.animate([{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }], { duration: 320, delay: k * 45, easing: EASE, fill: 'backwards' }));
    }
  };
  const paint = () => {
    root.querySelectorAll('[data-go]').forEach((b) => {
      const on = b.dataset.go === cur; b.classList.toggle('on', on);
      b.setAttribute(b.classList.contains('sx') ? 'aria-expanded' : 'aria-current', String(on));
    });
    root.querySelectorAll('.sec.card').forEach((c) => { c.classList.toggle('open', c.dataset.s === cur); if (lay === 'side') c.hidden = c.dataset.s !== cur; });
    const g = root.querySelector(`.sec.card[data-s="${cur}"]`)?.closest('.sgroup')?.dataset.g || 'app';
    root.querySelectorAll('[data-sg]').forEach((t) => { const on = t.dataset.sg === g; t.classList.toggle('on', on); t.setAttribute('aria-selected', String(on)); });
    if (lay === 'tabs') root.querySelectorAll('.sgroup').forEach((x) => { x.hidden = x.dataset.g !== g; });
    glide();
  };
  const slide = (el, dx) => { if (!calm()) el.animate([{ opacity: 0, transform: `translateX(${dx}px)` }, { opacity: 1, transform: 'none' }], { duration: 300, easing: EASE }); };
  root.addEventListener('click', (e) => {
    const go = e.target.closest('[data-go]'), tab = e.target.closest('[data-sg]');
    if (go) {
      const was = before();
      cur = lay === 'list' && cur === go.dataset.go ? '' : go.dataset.go; paint();
      if (lay === 'side' && phone()) { root.classList.add('open'); glide(); slide(root.querySelector('.spane'), 40); (root.closest('.swin-in') || window).scrollTo(0, 0); root.querySelector('.sback').focus({ preventScroll: true }); } else animate(was);
    } else if (tab) { const was = before(); cur = tab.dataset.first; paint(); animate(was); }
    else if (e.target.closest('.sback')) { root.classList.remove('open'); slide(root.querySelector('.snav'), -40); glide(); root.querySelector(`[data-go="${cur}"]`)?.focus(); }
  });
  if (jumped) { root.classList.add('open'); jumped = false; }
  paint();
  requestAnimationFrame(() => root.classList.add('ready')); // from now on the highlight glides; not on the first paint
  new ResizeObserver(glide).observe(root);
}

/** Settings as a window over the page you were on; Esc, the cross or a click beside it closes it. */
async function openWindow() {
  if (document.querySelector('dialog.swin')) return;
  const dlg = document.createElement('dialog');
  dlg.className = 'swin'; dlg.setAttribute('aria-label', tr('Settings'));
  const shut = () => { if (calm() || dlg.classList.contains('out')) { dlg.close(); return; } dlg.classList.add('out'); setTimeout(() => dlg.close(), 170); };
  dlg.addEventListener('cancel', (e) => { e.preventDefault(); shut(); }); // Esc folds it away too
  const fill = async () => {
    const p = await settingsPage(true);
    dlg.innerHTML = html`<button type="button" class="ibtn swx" aria-label="${tr('Close')}">${ic('close')}</button><div class="swin-in">${p.body}</div>`.__raw;
    dlg.querySelector('.swx').addEventListener('click', shut);
    return p;
  };
  let p;
  try { p = await fill(); } catch (e) { if (!(e instanceof AuthError)) toast(why(e)); return; }
  const re = () => fill().then((q) => q.after(), () => {}); // e.g. after connecting Navidrome
  document.addEventListener('playtrail:refresh', re);
  dlg.addEventListener('close', () => { document.removeEventListener('playtrail:refresh', re); dlg.remove(); });
  dlg.addEventListener('click', (e) => { if (e.target === dlg) shut(); });
  document.body.append(dlg); dlg.showModal(); p.after();
}

/** A theme button with a light and a dark half; themes.css colours each half through data-palette + data-theme. */
const swatch = ([k, name]) => html`<button type="button" class="sw${k === palette() ? ' on' : ''}" data-skin="${k}" aria-pressed="${String(k === palette())}"><span class="sw-p" aria-hidden="true">${['light', 'dark'].map((m) => html`<span data-palette="${k}" data-theme="${m}"><b></b><i></i><i></i></span>`)}</span>${tr(name)}</button>`;

const tokenRows = (tokens) => tokens.length
  ? html`${tokens.map((t) => html`<div class="row static"><div class="meta"><div class="t">${t.label}</div><div class="s">${tr('Created')} ${fmtDate(t.created)} · ${t.lastUsed ? tr('last used') + ' ' + ago(t.lastUsed) : tr('not used yet')}</div></div><button class="btn danger" type="button" data-del="${t.id}">${tr('Delete')}</button></div>`)}`
  : html`<div class="empty">${tr('No keys yet.')}</div>`;

const ndState = (nd) => nd.env ? html`<p class="muted">${tr('Set through the server\'s environment variables.')}</p>`
  : nd.on ? html`<p>${tr('Connected to {url} as {user}.', { url: nd.url, user: nd.user })}</p>` : html`<p class="muted">${tr('Not connected yet.')}</p>`;

const imgText = (i) => i.albums + i.artists === 0
  ? tr('All albums and artists have a picture.')
  : tr('Without a picture: {a} and {b}.', { a: plural(i.albums, 'album', 'albums'), b: plural(i.artists, 'artist', 'artists') });
