import { seg, activate, segs, place, bounce } from './seg.js';
import { MODES, appMode, setAppMode, LOGOS, logoMode, setLogoMode, logo, KNOWN, shownApp, setAppName, spell } from './apps.js';
import { SCHEMES, PALETTES, scheme, palette, setScheme, setPalette, banner, setBanner, homeMoves, setHomeMoves, layout } from './theme.js';
import { ambient, setAmbientPref } from './ambient.js';
import { dupesCard, wireDupes } from './dupes.js';
import { usersCard, wireUsers } from './users.js';
import { tr, LANG, LANGS, setLang, WEEK, CLOCK, NUMS, setPref } from './i18n.js';
import { ic, navigate, syncAvatar } from './app.js';
import { spring } from './spring.js';
import { state, userAvatar, reveal, ls } from './ui.js';
import { html, raw, esc, api, apiDownload, dropPictures, AuthError, fmtNum, plural, fmtDate, ago, toast, confirmModal, updatesOn, setUpdates, checkUpdate, morph } from './lib.js';

const $ = (s) => document.querySelector(s);

/** A failed request becomes a readable sentence; a dead network is not "Something went wrong". */
const why = (e) => e.message || tr('Something went wrong');

/** Loads one block; if it fails the rest of the page still works and that block says so. */
const load = async (path) => { try { return await api(path); } catch (e) { if (e instanceof AuthError) throw e; return { failed: why(e) }; } };

/** Runs a button action once at a time, always re-enables the button and never swallows a failure.
 * With `done` the button spins and then says it (for saving). Resolves true when it worked. */
async function act(btn, fn, done) {
  if (btn.disabled) return false;
  btn.disabled = true;
  try { await (done ? morph(btn, fn, done) : fn()); return true; }
  catch (e) { if (!(e instanceof AuthError)) toast(why(e)); return false; }
  finally { btn.disabled = false; }
}

const bad = (what, msg) => html`<div class="warn" role="alert"><div><b>${tr('{what} failed to load.', { what: tr(what) })}</b><div>${msg}</div></div><button class="btn ghost" type="button" data-reload>${tr('Try again')}</button></div>`;

const CARD_IC = { 'tokens-card': 'key', 'nd-card': 'navidrome', 'img-card': 'image', 'imp-card': 'inbox', 'dup-card': 'copy', 'bk-card': 'box', 'view-card': 'palette', 'upd-card': 'refresh', 'apps-card': 'music', 'beta-card': 'flask', 'users-card': 'users', 'acc-card': 'user' };
/** The parts of the page: [section, card id, title], per group. */
const GROUPS = [['app', 'General', [['display', 'view-card', 'Display'], ['apps', 'apps-card', 'Apps'], ['updates', 'upd-card', 'Updates']]], ['labs', 'Beta', [['beta', 'beta-card', 'Beta features']]], ['connect', 'Connect', [['keys', 'tokens-card', 'API keys'], ['navidrome', 'nd-card', 'Navidrome']]],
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
const card = (id, title, intro, body, badge = '') => html`<section class="sec card" id="${id}" data-s="${SEC_OF[id]}" aria-labelledby="${id}-h"><div class="chead"><h3 id="${id}-h">${lay === 'list' ? html`<button type="button" class="sx" data-go="${SEC_OF[id]}" aria-expanded="false">${cic(id)}${tr(title)}${id === 'upd-card' ? raw('<i class="udot" aria-hidden="true"></i>') : ''}${ic('down')}</button>` : html`${cic(id)}${tr(title)}`}</h3>${badge ? html`<span class="badge">${tr(badge)}</span>` : ''}</div>${intro ? html`<p>${typeof intro === 'string' ? tr(intro) : intro}</p>` : ''}${body}</section>`;
/** A setting with its name on the left and the control on the right (wraps under it on a phone). */
const srow = (title, control, note = '') => html`<div class="srow"><div><h4>${tr(title)}</h4>${note ? html`<p>${tr(note)}</p>` : ''}</div>${control}</div>`;
/** A file picker that looks like a button; the chosen file name replaces the label. */
const filePick = (attrs, label) => html`<label class="btn ghost filebtn"><input class="vh" type="file" name="file" ${raw(attrs)}>${ic('clip')}<span data-fname>${tr(label)}</span></label>`;
/** One app from the history with the name it is shown as. */
function appRow(a) {
  const own = spell(a.name), now = shownApp(a.name), same = now === own;
  const opts = [...new Map([...KNOWN, ...(same ? [] : [now])].filter((n) => n.toLowerCase() !== a.name.toLowerCase()).map((n) => [n.toLowerCase(), n])).values()];
  return srow(own, html`<select class="field" data-app="${a.name}" aria-label="${tr('Show {app} as', { app: own })}"><option value="">${tr('Its own name')}</option>${opts.map((n) => html`<option value="${n}" ${n === now ? 'selected' : ''}>${n}</option>`)}</select>`, plural(a.count, 'listen', 'listens'));
}
const group = (id, title, cards) => html`<section class="sgroup" id="${id}" data-g="${id}" aria-labelledby="${id}-h"><h2 class="grp" id="${id}-h">${tr(title)}</h2><div class="sgrid">${cards}</div></section>`;

export async function settingsPage(win = false) {
  const [tokens, importers, nd, img, me, apps] = await Promise.all([load('tokens'), load('importers'), load('navidrome'), load('images'), load('me'), load('apps')]);
  if (!me.failed) { state.me = me; syncAvatar(); }
  const people = me.admin ? await load('users') : null;
  const url = location.origin + '/apis/listenbrainz/1';
  const imp = Array.isArray(importers) ? importers : [];
  lay = win ? 'side' : layout();
  const showUpdates = Boolean(me.admin && me.updates !== false);
  const groups = GROUPS.map(([g, label, xs]) => [g, label, xs.filter(([sec]) => (sec !== 'users' || people) && (sec !== 'updates' || showUpdates))]);
  if (!groups.some(([, , xs]) => xs.some(([sec]) => sec === cur))) cur = 'display';
  return { title: tr('Settings'), body: html`<div class="sset l-${lay}${win ? ' win' : ''}"><h1 class="ttl">${tr('Settings')}</h1>
    <div class="stabs" role="tablist" aria-label="${tr('Settings')}"><i class="sbar" aria-hidden="true"></i>${groups.map(([g, label, xs]) => html`<button type="button" role="tab" data-sg="${g}" data-first="${xs[0][0]}">${tr(label)}${g === 'app' ? raw('<i class="udot" aria-hidden="true"></i>') : ''}</button>`)}</div>
    <div class="sbody">
    <nav class="snav" aria-label="${tr('Settings')}"><i class="spill" aria-hidden="true"></i>${groups.map(([g, label, xs]) => html`<p class="sgl" data-gl="${g}">${tr(label)}</p>${xs.map(([sec, id, t]) => html`<button type="button" data-go="${sec}">${cic(id)}<span>${tr(t)}${sec === 'updates' ? raw('<i class="udot" aria-hidden="true"></i>') : ''}</span>${ic('next')}</button>`)}`)}</nav>
    <div class="spane"><button type="button" class="sback">${ic('back')}${tr('Settings')}</button>
    ${group('app', 'General', html`
    ${card('view-card', 'Display', '', html`${srow('Light or dark', html`<div id="scheme">${seg(SCHEMES, scheme(), { attr: 'data-scheme', label: tr('Light or dark') })}</div>`)}
      ${srow('Language', html`<div id="lang">${seg(LANGS, LANG, { attr: 'data-lang', label: tr('Language') })}</div>`)}
      ${srow('Week starts on', html`<div data-pref="playtrail-week">${seg([['mon', tr('Monday')], ['sun', tr('Sunday')]], WEEK, { attr: 'data-v', label: tr('Week starts on') })}</div>`, 'For the calendar and the grid of days on Home.')}
      ${srow('Time', html`<div data-pref="playtrail-clock">${seg([['24', '13:46'], ['12', '1:46 PM']], CLOCK, { attr: 'data-v', label: tr('Time') })}</div>`)}
      ${srow('Numbers', html`<div data-pref="playtrail-nums">${seg([['dot', '1.044'], ['comma', '1,044'], ['none', '1044']], NUMS, { attr: 'data-v', label: tr('Numbers') })}</div>`)}
      ${srow('Picture banner', html`<button type="button" role="switch" class="tgl" id="banner" aria-checked="${String(banner() === 'on')}" aria-label="${tr('Picture banner')}"><i></i></button>`, 'A large cover or artist photo on artist and album pages.')}
      <div class="sub"><h4>${tr('Theme')}</h4><p>${tr('Every theme has a light and a dark side.')}</p><div class="sws" id="pals">${PALETTES.map(swatch)}</div></div>`)}
    ${card('apps-card', 'Apps', '', html`${srow('App logos', html`<div id="logos">${seg(LOGOS, logoMode(), { attr: 'data-logo', label: tr('App logos') })}</div>`, 'How the app logos in your history look.')}
      ${srow('Apps in your history', html`<div id="appmode">${seg(MODES, appMode(), { attr: 'data-appmode', label: tr('Show apps as') })}</div>`, 'Shown as an icon, a name or both.')}
      <div class="sub"><h4>${tr('Names')}</h4><p>${tr('Show an app under another name, for example history from Last.fm as Tidal. Only how it looks changes; your listens stay the same.')}</p></div>
      ${apps.failed ? bad('Apps', apps.failed) : apps.length ? html`<div id="appnames">${apps.map(appRow)}</div>` : html`<p class="empty">${tr('No apps in your history yet.')}</p>`}`)}
    ${showUpdates ? card('upd-card', 'Updates', '', html`${srow('Check for updates', html`<button type="button" role="switch" class="tgl" id="upd" aria-checked="${String(updatesOn())}" aria-label="${tr('Check for updates')}"><i></i></button>`, 'Your server asks GitHub every few hours whether a newer Playtrail is out.')}
      <div class="srow"><div class="updstate" id="updstate" aria-live="polite"></div><button type="button" class="btn ghost" id="updnow">${ic('refresh')}${tr('Check now')}</button></div>
      <div class="updnotes" id="updnotes" hidden></div>`) : ''}`)}
    ${group('labs', 'Beta', html`
    ${card('beta-card', 'Beta features', 'New in 0.6.0 and still being fine-tuned. Switch off what you do not want to use.', html`      ${srow('Ambient background', html`<button type="button" role="switch" class="tgl" id="ambient" aria-checked="${String(ambient() === 'on')}" aria-label="${tr('Ambient background')}"><i></i></button>`, 'A soft background in the Playtrail colour. Off: the classic glow at the top.')}
      ${srow('Rank changes on Home', html`<button type="button" role="switch" class="tgl" id="homemoves" aria-checked="${String(homeMoves() === 'on')}" aria-label="${tr('Rank changes on Home')}"><i></i></button>`, 'The arrows next to Artists and Tracks that show how many places something moved.')}
      ${srow('Rewind on Home', html`<button type="button" role="switch" class="tgl" id="homerewind" aria-checked="${String(ls.get('playtrail-rewind-hidden') !== String(new Date().getFullYear()))}" aria-label="${tr('Rewind on Home')}"><i></i></button>`, 'The Playtrail Rewind button on Home in December.')}`)}`)}
    ${group('connect', 'Connect', html`
    ${card('tokens-card', 'API keys', html`${tr('Use a key to send what you listen to to Playtrail (for example with multi-scrobbler). Address:')} <span class="code">${url}</span>`, Array.isArray(tokens) ? html`
      <div class="list" id="tokens">${tokenRows(tokens)}</div>
      <form class="inline" id="newtoken"><input class="field" name="label" placeholder="${tr('Name, e.g. multi-scrobbler')}" required maxlength="60" aria-label="${tr('Name of the key')}" autocomplete="off"><button class="btn" type="submit">${ic('plus')}${tr('Create key')}</button></form>
      <div id="newtokenout" aria-live="polite"></div>` : bad('API keys', tokens.failed))}
    ${card('nd-card', 'Navidrome', 'Shows which app plays through Navidrome. Playtrail stores the API key or a login token on your server.', nd.failed ? bad('Navidrome', nd.failed) : html`
      <div id="ndstate">${ndState(nd)}</div>
      ${nd.env ? '' : html`<form id="nd"><div class="sfields"><input class="field" name="url" value="${nd.url || 'http://' + location.hostname + ':4533'}" placeholder="${tr('Navidrome address')}" required aria-label="${tr('Navidrome address')}" autocomplete="off" inputmode="url" autocapitalize="off" spellcheck="false">
        <select class="field" name="authMode" aria-label="${tr('Navidrome sign-in method')}">
          <option value="key">${tr('API key')}</option>
          <option value="password">${tr('Username and password')}</option>
        </select>
        <input class="field" name="apiKey" type="password" placeholder="${tr('Navidrome API key')}" required aria-label="${tr('Navidrome API key')}" autocomplete="off" spellcheck="false">
        <input class="field" name="user" value="${nd.user}" placeholder="${tr('Username')}" required aria-label="${tr('Navidrome username')}" autocomplete="off" autocapitalize="off">
        <input class="field" name="password" type="password" placeholder="${tr('Password')}" required aria-label="${tr('Navidrome password')}" autocomplete="new-password"></div>
        <p id="ndhint" class="note">${tr('Create a key in Navidrome under Players & API keys. For older servers, choose Username and password.')}</p>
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
    ${card('acc-card', 'Account', me.username ? html`${tr('Logged in as')} <b>${me.username}</b>.` : '', html`${me.authed ? html`<div class="avrow">
      <div class="avprev" id="avprev">${userAvatar(me, 300)}</div>
      <div class="avact">
        <h4>${tr('Profile picture')}</h4>
        <p>${tr('Shown in the top bar. JPEG, PNG or GIF.')}</p>
        <div class="inline">
          <label class="btn ghost filebtn" id="avpick"><input class="vh" type="file" name="file" accept="image/jpeg,image/png,image/gif" id="avfile">${ic('image')}<span id="avlabel">${tr(me.avatar ? 'Change photo' : 'Choose photo')}</span></label>
          <button class="btn ghost danger-t" type="button" id="avdel"${me.avatar ? '' : raw(' hidden')}>${tr('Remove')}</button>
        </div>
      </div>
    </div>` : ''}${me.authed && !me.admin ? html`
      <form class="sub" id="ownpw"><h4>${tr('Change password')}</h4><p>${tr('This logs you out on your other devices.')}</p><input type="text" name="username" value="${me.username}" autocomplete="username" hidden>
        <div class="sfields"><input class="field" name="current" type="password" placeholder="${tr('Current password')}" required aria-label="${tr('Current password')}" autocomplete="current-password">
        <input class="field" name="password" type="password" placeholder="${tr('New password')}" required minlength="8" aria-label="${tr('New password')}" autocomplete="new-password"></div><div class="inline"><button class="btn" type="submit">${tr('Save password')}</button></div></form>` : ''}<div class="sub risky"><button class="btn ghost danger-t" id="logout" type="button">${ic('logout')}${tr('Log out')}</button></div>`)}
    ${people ? usersCard(people, card, bad) : ''}`)}
    </div></div></div>`,
  after() {
    const refresh = () => document.dispatchEvent(new Event('playtrail:refresh'));
    const hints = Object.fromEntries(imp.map((i) => [i.id, i.hint]));
    document.querySelectorAll('[data-reload]').forEach((b) => b.addEventListener('click', refresh));
    document.querySelectorAll('.filebtn input').forEach((i) => i.addEventListener('change', () => { const s = i.parentElement.querySelector('[data-fname]'); if (!s) return; s.dataset.empty ||= s.textContent; s.textContent = [...i.files].map((f) => f.name).join(', ') || s.dataset.empty; }));
    const root = [...document.querySelectorAll('.sset')].pop();
    reveal(root);
    const glide = wireLayout(root);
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
      try { await morph(b, () => navigator.clipboard.writeText(b.dataset.copy), tr('Copied')); }
      catch { // no clipboard access (plain http): select the key so it can be copied by hand
        const sel = getSelection(), r = document.createRange(); r.selectNodeContents(b.previousElementSibling); sel.removeAllRanges(); sel.addRange(r);
        toast(tr('Copying does not work here; the key is selected, copy it yourself'));
      }
    });
    const ndForm = $('#nd');
    if (ndForm) {
      const mode = ndForm.elements.authMode;
      mode.value = nd.on && !nd.usesKey ? 'password' : 'key';
      const syncMode = () => {
        const key = mode.value === 'key';
        for (const name of ['apiKey', 'user', 'password']) {
          const field = ndForm.elements[name];
          field.disabled = field.hidden = (name === 'apiKey') !== key;
          if (field.disabled && name !== 'user') field.value = '';
        }
        $('#ndhint').hidden = !key;
      };
      mode.addEventListener('change', syncMode);
      syncMode();
    }
    ndForm?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button[type=submit]'), async () => {
        const credentials = f.elements.authMode.value === 'key'
          ? { apiKey: f.elements.apiKey.value.trim() }
          : { user: f.user.value, password: f.password.value };
        await api('navidrome', { method: 'POST', body: { url: f.url.value, ...credentials } });
        f.elements.apiKey.value = f.password.value = '';
      }, tr('Connected')).then((ok) => { if (ok) refresh(); });
    });
    $('#imgretry')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const r = await api('images/retry', { method: 'POST', body: {} }); $('#imgstate').textContent = imgText(r);
    }, tr('Searching again')));
    $('#imgcheck')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      return api('images/recheck', { method: 'POST', body: {} });
    }, (r) => tr('Checking {n}', { n: plural(r.checking, 'album', 'albums') }))); // the button says how many it checks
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
    $('#expbtn')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await apiDownload('export', 'playtrail-backup.zip'); }, tr('Downloaded')));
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
    $('#appnames')?.addEventListener('change', (e) => {
      const sel = e.target.closest('[data-app]'); if (!sel) return;
      setAppName(sel.dataset.app, sel.value); toast(tr('Saved'));
    });
    $('#logos')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-logo]'); if (!b || b.classList.contains('on')) return;
      setLogoMode(b.dataset.logo); activate(b.closest('.seg'), b); toast(tr('Saved'));
    });
    const setDot = (on) => { root?.classList.toggle('has-upd', on); $('#cog')?.classList.toggle('has-upd', on); glide(); };
    const updState = (now = false) => {
      const box = root?.querySelector('#updstate'), notes = root?.querySelector('#updnotes'); if (!box) return;
      const showNotes = (u) => {
        if (!notes) return;
        if (!u?.latest) { notes.hidden = true; notes.innerHTML = ''; return; }
        const body = u.notes ? releaseNotes(u.notes) : [];
        notes.hidden = false;
        notes.innerHTML = html`<div class="updnotes-h"><h4>${tr("What's new in {v}", { v: u.latest })}</h4><a class="updnotes-gh" href="${u.url}" target="_blank" rel="noopener">${tr('View on GitHub')}${ic('newtab')}</a></div>${body.length ? html`<div class="updnotes-b clamp">${body}</div><button type="button" class="updnotes-more" aria-expanded="false" hidden><span>${tr('Read more')}</span>${ic('down')}</button>` : ''}`.__raw;
        const b = notes.querySelector('.updnotes-b'), more = notes.querySelector('.updnotes-more');
        if (!b || !more) return;
        const fit = () => {
          if (!b.clientHeight || b.classList.contains('open') || b.getAnimations().length) return;
          b.classList.add('clamp');
          const tall = b.scrollHeight > b.clientHeight + 8;
          more.hidden = !tall;
          if (!tall) b.classList.remove('clamp');
        };
        new ResizeObserver(fit).observe(b);
        fit();
        more.addEventListener('click', () => {
          const from = b.offsetHeight;
          b.getAnimations().forEach((a) => a.cancel());
          const open = b.classList.toggle('open');
          b.classList.toggle('clamp', !open);
          if (!calm()) {
            b.style.overflow = 'hidden';
            b.animate([{ maxHeight: from + 'px' }, { maxHeight: b.offsetHeight + 'px' }], { duration: 340, easing: EASE }).onfinish = () => b.style.removeProperty('overflow');
          }
          more.classList.toggle('open', open);
          more.setAttribute('aria-expanded', String(open));
          more.querySelector('span').textContent = tr(open ? 'Show less' : 'Read more');
        });
      };
      if (!now && !updatesOn()) {
        box.innerHTML = html`<span class="upd-title">${tr('Automatic checks are off.')}</span>${me.version ? html`<span class="upd-ver num">Playtrail ${me.version}</span>` : ''}`.__raw;
        setDot(false); showNotes(null); return;
      }
      box.innerHTML = html`<span class="upd-ver">${tr('Checking…')}</span>`.__raw;
      return checkUpdate(now).then((u) => {
        setDot(Boolean(u?.newer));
        box.innerHTML = !u
          ? html`<span class="upd-ver">${tr('Could not check for updates.')}</span>`.__raw
          : u.newer
            ? html`<span class="upd-title"><i class="upd-pip" aria-hidden="true"></i>${tr('Update available')}</span><span class="upd-ver num">${u.current} → <b>${u.latest}</b></span>`.__raw
            : html`<span class="upd-title">${tr('Up to date')}</span><span class="upd-ver num">${tr('You have the newest version ({v}).', { v: u.current })}</span>`.__raw;
        showNotes(u);
        return u;
      });
    };
    updState();
    $('#updnow')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const [u] = await Promise.all([updState(true), new Promise((ok) => setTimeout(ok, 700))]); // spins a moment, so a fast answer still shows it looked
      if (!u) throw new Error(tr('Could not check for updates.'));
      return u;
    }, (u) => (u.newer ? tr('New update found: {v}', { v: u.latest }) : tr('No new update')))); // the answer shows in the button
    $('#upd')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setUpdates(on); updState(); toast(tr('Saved'));
    });
    $('#homerewind')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); ls.set('playtrail-rewind-hidden', on ? '' : String(new Date().getFullYear())); toast(tr('Saved'));
    });
    $('#ambient')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setAmbientPref(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    $('#homemoves')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setHomeMoves(on ? 'on' : 'off'); toast(tr('Saved'));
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
    const paintAvatar = (id) => {
      me.avatar = id || '';
      if (state.me) state.me.avatar = me.avatar;
      syncAvatar();
      const prev = root.querySelector('#avprev');
      if (prev) { prev.innerHTML = userAvatar(me, 300).__raw; reveal(prev); }
      const lbl = root.querySelector('#avlabel');
      if (lbl) lbl.textContent = tr(me.avatar ? 'Change photo' : 'Choose photo');
      const del = root.querySelector('#avdel');
      if (del) del.hidden = !me.avatar;
    };
    const avPick = root.querySelector('#avpick');
    root.querySelector('#avfile')?.addEventListener('change', async (e) => {
      const input = e.target, file = input.files?.[0];
      if (!file || input.disabled) return;
      input.disabled = true;
      try {
        await morph(avPick, async () => {
          const body = new FormData(); body.append('file', file);
          paintAvatar((await api('avatar', { method: 'POST', body })).avatar);
        }, tr('Updated'));
      } catch (err) { if (!(err instanceof AuthError)) toast(why(err)); }
      finally { input.value = ''; input.disabled = false; }
    });
    root.querySelector('#avdel')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      await api('avatar', { method: 'DELETE' });
      paintAvatar('');
      toast(tr('Profile picture removed'));
    }));
    $('#ownpw')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button'), async () => {
        await api('password', { method: 'POST', body: { current: f.current.value, password: f.password.value } });
        f.reset();
      }, tr('Password changed')); // the button says it, no toast as well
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
  let pillY = null, pillSpring = null;
  const movePill = (pill, y) => {
    const set = (v) => { pillY = v; pill.style.transform = `translateY(${v}px)`; };
    const velocity = pillSpring?.velocity ?? 0; pillSpring?.stop();
    if (pillY === null || !root.classList.contains('ready')) set(y);
    else pillSpring = spring({ ...bounce(y - pillY), from: pillY, to: y, velocity, onUpdate: set });
  };
  const glide = () => { // the menu highlight and the tab underline move to the chosen one
    segs(root).forEach((s) => place(s, s)); // cards that just became visible, sit in the window or changed width were measured at width 0 or at another size
    const on = root.querySelector('.snav .on'), pill = root.querySelector('.spill');
    if (on && pill) { movePill(pill, on.offsetTop); pill.style.height = on.offsetHeight + 'px'; }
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
  return glide;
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

/** Turns simple GitHub release notes (headings, bullets, **bold**, `code`) into escaped HTML. */
function releaseNotes(md) {
  const inline = (s) => {
    const out = []; let i = 0;
    for (const m of s.matchAll(/\*\*([^*\n]+)\*\*|`([^`\n]+)`/g)) {
      if (m.index > i) out.push(html`${s.slice(i, m.index)}`);
      out.push(m[1] ? html`<b>${m[1]}</b>` : html`<code>${m[2]}</code>`);
      i = m.index + m[0].length;
    }
    if (i < s.length) out.push(html`${s.slice(i)}`);
    return out;
  };
  const blocks = []; let items = [];
  const flush = () => { if (items.length) { blocks.push(html`<ul>${items}</ul>`); items = []; } };
  for (const rawLine of String(md || '').replace(/\r/g, '').split('\n')) {
    const line = rawLine.trim();
    if (!line || /^full changelog:/i.test(line)) { flush(); continue; }
    if (/^#{1,4}\s+/.test(line)) { flush(); blocks.push(html`<h5>${inline(line.replace(/^#{1,4}\s+/, ''))}</h5>`); continue; }
    if (/^[-*•]\s+/.test(line)) { items.push(html`<li>${inline(line.replace(/^[-*•]\s+/, ''))}</li>`); continue; }
    flush(); blocks.push(html`<p>${inline(line)}</p>`);
  }
  flush();
  return blocks;
}

const imgText = (i) => i.albums + i.artists === 0
  ? tr('All albums and artists have a picture.')
  : tr('Without a picture: {a} and {b}.', { a: plural(i.albums, 'album', 'albums'), b: plural(i.artists, 'artist', 'artists') });
