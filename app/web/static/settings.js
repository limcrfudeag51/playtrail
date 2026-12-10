import { seg, activate } from './seg.js';
import { MODES, appMode, setAppMode } from './apps.js';
import { SCHEMES, PALETTES, scheme, palette, setScheme, setPalette } from './theme.js';
import { dupesCard, wireDupes } from './dupes.js';
import { usersCard, wireUsers } from './users.js';
import { tr, LANG, LANGS, setLang } from './i18n.js';
import { ic } from './app.js';
import { html, raw, api, apiDownload, dropPictures, AuthError, fmtNum, plural, fmtDate, ago, toast, confirmModal } from './lib.js';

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

const CARD_IC = { 'tokens-card': 'key', 'nd-card': 'navidrome', 'img-card': 'image', 'imp-card': 'inbox', 'dup-card': 'copy', 'bk-card': 'box', 'view-card': 'palette', 'users-card': 'users', 'acc-card': 'user' };
const card = (id, title, intro, body, badge = '') => html`<section class="sec card" id="${id}" aria-labelledby="${id}-h"><div class="chead"><h3 id="${id}-h">${CARD_IC[id] ? html`<span class="cic">${ic(CARD_IC[id])}</span>` : ''}${tr(title)}</h3>${badge ? html`<span class="badge">${tr(badge)}</span>` : ''}</div>${intro ? html`<p>${typeof intro === 'string' ? tr(intro) : intro}</p>` : ''}${body}</section>`;
/** A setting with its name on the left and the control on the right (wraps under it on a phone). */
const srow = (title, control, note = '') => html`<div class="srow"><div><h4>${tr(title)}</h4>${note ? html`<p>${tr(note)}</p>` : ''}</div>${control}</div>`;
/** A file picker that looks like a button; the chosen file name replaces the label. */
const filePick = (attrs, label) => html`<label class="btn ghost filebtn"><input class="vh" type="file" name="file" ${raw(attrs)}>${ic('clip')}<span data-fname>${tr(label)}</span></label>`;
const group = (id, title, cards) => html`<section class="sgroup" id="${id}" aria-labelledby="${id}-h"><h2 class="grp" id="${id}-h">${tr(title)}</h2><div class="sgrid">${cards}</div></section>`;

export async function settingsPage() {
  const [tokens, importers, nd, img, me] = await Promise.all([load('tokens'), load('importers'), load('navidrome'), load('images'), load('me')]);
  const people = me.admin ? await load('users') : null;
  const url = location.origin + '/apis/listenbrainz/1';
  const imp = Array.isArray(importers) ? importers : [];
  return { title: tr('Settings'), body: html`<div class="sset"><h1 class="ttl">${tr('Settings')}</h1>
    <div class="sbody">
    ${group('connect', 'Connect', html`
    ${card('tokens-card', 'API keys', html`${tr('Use these to send music to Playtrail (for example with multi-scrobbler). Address:')} <span class="code">${url}</span>`, Array.isArray(tokens) ? html`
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
      <p class="note">${tr('Runs in the background. "Check covers" looks again at albums named after one track.')}</p>`)}
    ${card('imp-card', 'Import', 'Bring in your history from another service. Duplicate listens are skipped.', imp.length ? html`<form id="imp"><div class="inline"><select class="field" name="source" aria-label="${tr('Source')}">${imp.map((i) => html`<option value="${i.id}">${i.name}</option>`)}</select>
        ${filePick('multiple', 'Choose files')}<button class="btn" type="submit">${ic('inbox')}${tr('Import')}</button></div>
        <p id="hint" class="note">${imp[0].hint}</p><div id="impout" class="muted" aria-live="polite"></div></form>` : bad('Import sources', importers.failed || tr('No sources found.')))}
    ${card('dup-card', 'Duplicates', '', dupesCard)}
    ${card('bk-card', 'Backup', 'One file with your listens, settings and pictures. Navidrome and API keys are left out.', html`
      <div class="inline"><button class="btn ghost" id="expbtn" type="button">${ic('download')}${tr('Download backup')}</button></div>
      <form id="restore" class="sub risky">${srow('Restore', html`<div class="inline">${filePick('accept=".zip,application/zip"', 'Choose backup')}<button class="btn ghost danger-t" type="submit">${ic('upload')}${tr('Restore')}</button></div>`, 'Replaces your current data. A copy is saved first.')}<div id="resout" class="muted" aria-live="polite"></div></form>`)}`)}
    ${group('appinst', 'App', html`
    ${card('view-card', 'Display', '', html`${srow('Light or dark', html`<div id="scheme">${seg(SCHEMES, scheme(), { attr: 'data-scheme', label: tr('Light or dark') })}</div>`)}
      ${srow('Language', html`<div id="lang">${seg(LANGS, LANG, { attr: 'data-lang', label: tr('Language') })}</div>`)}
      ${srow('Apps in your history', html`<div id="appmode">${seg(MODES, appMode(), { attr: 'data-appmode', label: tr('Show apps as') })}</div>`, 'Shown as an icon, a name or both.')}
      <div class="sub"><h4>${tr('Theme')}</h4><p>${tr('Every theme has a light and a dark side.')}</p><div class="sws" id="pals">${PALETTES.map(swatch)}</div></div>`)}
    ${people ? usersCard(people, card, bad) : ''}
    ${card('acc-card', 'Account', me.username ? html`${tr('Logged in as')} <b>${me.username}</b>.` : '', html`${me.authed && !me.admin ? html`
      <form class="sub" id="ownpw"><h4>${tr('Change password')}</h4><p>${tr('This logs you out on your other devices.')}</p><input type="text" name="username" value="${me.username}" autocomplete="username" hidden>
        <div class="sfields"><input class="field" name="current" type="password" placeholder="${tr('Current password')}" required aria-label="${tr('Current password')}" autocomplete="current-password">
        <input class="field" name="password" type="password" placeholder="${tr('New password')}" required minlength="8" aria-label="${tr('New password')}" autocomplete="new-password"></div><div class="inline"><button class="btn" type="submit">${tr('Change')}</button></div></form>` : ''}<div class="sub risky"><button class="btn ghost danger-t" id="logout" type="button">${ic('logout')}${tr('Log out')}</button></div>`)}`)}
    </div></div>`,
  after() {
    const refresh = () => document.dispatchEvent(new Event('playtrail:refresh'));
    const hints = Object.fromEntries(imp.map((i) => [i.id, i.hint]));
    document.querySelectorAll('[data-reload]').forEach((b) => b.addEventListener('click', refresh));
    document.querySelectorAll('.filebtn input').forEach((i) => i.addEventListener('change', () => { const s = i.nextElementSibling; s.dataset.empty ||= s.textContent; s.textContent = [...i.files].map((f) => f.name).join(', ') || s.dataset.empty; }));
    wireDupes(why);
    wireUsers(act, refresh);
    document.querySelectorAll('[data-jump]').forEach((a) => a.addEventListener('click', (e) => {
      e.preventDefault(); document.getElementById(a.dataset.jump)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    }));
    $('#imp select')?.addEventListener('change', (e) => ($('#hint').textContent = hints[e.target.value] || ''));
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
