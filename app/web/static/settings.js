import { seg, activate } from './seg.js';
import { MODES, appMode, setAppMode } from './apps.js';
import { SCHEMES, PALETTES, scheme, palette, setScheme, setPalette } from './theme.js';
import { dupesCard, wireDupes } from './dupes.js';
import { usersCard, wireUsers } from './users.js';
import { html, raw, api, apiDownload, dropPictures, AuthError, fmtNum, plural, fmtDate, ago, toast, confirmModal } from './lib.js';

const $ = (s) => document.querySelector(s);

/** A failed request becomes a readable sentence; a dead network is not "Something went wrong". */
const why = (e) => e.message || 'Something went wrong';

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

const bad = (what, msg) => html`<div class="warn" role="alert"><div><b>${what} failed to load.</b><div>${msg}</div></div><button class="btn ghost" type="button" data-reload>Try again</button></div>`;

const card = (id, title, intro, body, badge = '') => html`<section class="sec card" id="${id}" aria-labelledby="${id}-h"><div class="chead"><h3 id="${id}-h">${title}</h3>${badge ? html`<span class="badge">${badge}</span>` : ''}</div>${intro ? html`<p>${intro}</p>` : ''}${body}</section>`;

export async function settingsPage() {
  const [tokens, importers, nd, img, me] = await Promise.all([load('tokens'), load('importers'), load('navidrome'), load('images'), load('me')]);
  const people = me.admin ? await load('users') : null;
  const url = location.origin + '/apis/listenbrainz/1';
  const imp = Array.isArray(importers) ? importers : [];
  return { title: 'Settings', body: html`<h1 class="ttl">Settings</h1>
    <nav class="jump" aria-label="Jump to section">${[['connect', 'Connect'], ['data', 'Data'], ['appinst', 'App']].map(([i, l]) => html`<a href="#${i}" data-jump="${i}">${l}</a>`)}</nav>
    <h2 class="grp" id="connect">Connect</h2>
    ${card('tokens-card', 'API keys', html`Use these to send music to Playtrail (for example with multi-scrobbler). Address: <span class="code">${url}</span>`, Array.isArray(tokens) ? html`
      <div class="list" id="tokens">${tokenRows(tokens)}</div>
      <form class="inline" id="newtoken" style="margin-top:14px"><input class="field" name="label" placeholder="Name, e.g. multi-scrobbler" required maxlength="60" aria-label="Name of the key" autocomplete="off"><button class="btn" type="submit">Create key</button></form>
      <div id="newtokenout" aria-live="polite"></div>` : bad('API keys', tokens.failed))}
    ${card('nd-card', 'Navidrome', 'This lets Playtrail see which app (Arpeggi, Sonora, …) plays through Navidrome and put that name in your history. Your password is not stored.', nd.failed ? bad('Navidrome', nd.failed) : html`
      <div id="ndstate">${ndState(nd)}</div>
      ${nd.env ? '' : html`<form id="nd" style="margin-top:14px"><div class="inline"><input class="field" name="url" value="${nd.url || 'http://' + location.hostname + ':4533'}" placeholder="Navidrome address" required aria-label="Navidrome address" autocomplete="off" inputmode="url" autocapitalize="off" spellcheck="false">
        <input class="field" name="user" value="${nd.user}" placeholder="Username" required aria-label="Navidrome username" autocomplete="off" autocapitalize="off">
        <input class="field" name="password" type="password" placeholder="Password" required aria-label="Navidrome password" autocomplete="new-password">
        <button class="btn" type="submit">${nd.on ? 'Reconnect' : 'Connect'}</button>${nd.on ? html`<button class="btn ghost" type="button" id="ndoff">Disconnect</button>` : ''}</div></form>`}`, nd.failed ? '' : nd.on ? 'Connected' : nd.env ? 'Set on the server' : 'Not connected')}
    <h2 class="grp" id="data">Data</h2>
    ${card('img-card', 'Pictures', '', img.failed ? bad('Pictures', img.failed) : html`<p id="imgstate" aria-live="polite">${imgText(img)}</p>
      <div class="inline"><button class="btn ghost" id="imgretry" type="button">Search again</button><button class="btn ghost" id="imgcheck" type="button">Check covers</button></div>
      <p class="muted" style="margin-top:8px">This runs in the background and takes a few minutes per hundred pictures. Refresh the page afterwards. "Check covers" looks up albums named after a single track again, in case they have the wrong cover.</p>`)}
    ${card('imp-card', 'Import', 'Bring in your history from another service. Duplicate listens are skipped.', imp.length ? html`<form id="imp"><div class="inline"><select class="field" name="source" aria-label="Source">${imp.map((i) => html`<option value="${i.id}">${i.name}</option>`)}</select>
        <input class="field" type="file" name="file" multiple required aria-label="File"><button class="btn" type="submit">Import</button></div>
        <p id="hint" style="margin-top:10px">${imp[0].hint}</p><div id="impout" class="muted" aria-live="polite"></div></form>` : bad('Import sources', importers.failed || 'No sources found.'))}
    ${card('dup-card', 'Duplicates', '', dupesCard)}
    ${card('bk-card', 'Backup', 'One file with all your listens, settings and pictures. For safety your Navidrome connection and API keys are not in it; a restore leaves those as they are.', html`
      <div class="inline"><button class="btn" id="expbtn" type="button">Download backup</button></div>
      <form id="restore" class="sub"><h4>Restore</h4><p>Restoring replaces your current data. A copy of the current state is put in the data folder first.</p>
        <div class="inline"><input class="field" type="file" name="file" accept=".zip,application/zip" required aria-label="Backup file"><button class="btn ghost" type="submit">Restore</button></div><div id="resout" class="muted" aria-live="polite" style="margin-top:8px"></div></form>`)}
    <h2 class="grp" id="appinst">App</h2>
    ${card('view-card', 'Display', 'Light, dark or whatever your system does.', html`<div id="scheme">${seg(SCHEMES, scheme(), { attr: 'data-scheme', label: 'Light or dark' })}</div>
      <div class="sub"><h4>Theme</h4><p>Every theme has a light and a dark side.</p><div class="sws" id="pals">${PALETTES.map(swatch)}</div></div>
      <div class="sub"><h4>Apps in your history</h4><p>How to show what you listened with, such as Tidal or Arpeggi.</p><div id="appmode">${seg(MODES, appMode(), { attr: 'data-appmode', label: 'Show apps as' })}</div></div>`)}
    ${people ? usersCard(people, card, bad) : ''}
    ${card('acc-card', 'Account', me.username ? html`Logged in as <b>${me.username}</b>.` : '', html`${me.authed && !me.admin ? html`
      <form class="sub" id="ownpw" style="margin-bottom:22px"><h4>Change password</h4><p>This logs you out on your other devices.</p><input type="text" name="username" value="${me.username}" autocomplete="username" hidden>
        <div class="inline"><input class="field" name="current" type="password" placeholder="Current password" required aria-label="Current password" autocomplete="current-password">
        <input class="field" name="password" type="password" placeholder="New password" required minlength="8" aria-label="New password" autocomplete="new-password"><button class="btn" type="submit">Change</button></div></form>` : ''}<button class="btn ghost" id="logout" type="button">Log out</button>`)}`,
  after() {
    const refresh = () => document.dispatchEvent(new Event('playtrail:refresh'));
    const hints = Object.fromEntries(imp.map((i) => [i.id, i.hint]));
    document.querySelectorAll('[data-reload]').forEach((b) => b.addEventListener('click', refresh));
    wireDupes(why);
    wireUsers(act, refresh);
    document.querySelectorAll('[data-jump]').forEach((a) => a.addEventListener('click', (e) => {
      e.preventDefault(); document.getElementById(a.dataset.jump)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    }));
    $('#imp select')?.addEventListener('change', (e) => ($('#hint').textContent = hints[e.target.value] || ''));
    const reloadTokens = async () => { $('#tokens').innerHTML = tokenRows(await api('tokens')).__raw; };
    $('#tokens')?.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-del]'); if (!b) return;
      if (!(await confirmModal('Delete this key? Apps that use it can no longer scrobble.', { okLabel: 'Delete', danger: true }))) return;
      await act(b, async () => { await api('tokens/' + b.dataset.del, { method: 'DELETE' }); await reloadTokens(); });
    });
    $('#newtoken')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button'), async () => {
        const r = await api('tokens', { method: 'POST', body: { label: f.label.value.trim() } });
        $('#newtokenout').innerHTML = html`<div class="newkey"><p>Copy this key now, it is shown only once:</p><div class="keyrow"><span class="code">${r.token}</span><button class="btn ghost" type="button" data-copy="${r.token}">Copy</button></div></div>`.__raw;
        f.reset();
        try { await reloadTokens(); } catch (err) { toast(why(err)); } // the key exists even if the list refresh fails
      });
    });
    $('#newtokenout')?.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-copy]'); if (!b) return;
      try { await navigator.clipboard.writeText(b.dataset.copy); b.textContent = 'Copied'; }
      catch { // no clipboard access (plain http): select the key so it can be copied by hand
        const sel = getSelection(), r = document.createRange(); r.selectNodeContents(b.previousElementSibling); sel.removeAllRanges(); sel.addRange(r);
        toast('Copying does not work here; the key is selected, copy it yourself');
      }
    });
    $('#nd')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('button[type=submit]'), async () => {
        await api('navidrome', { method: 'POST', body: { url: f.url.value, user: f.user.value, password: f.password.value } });
        f.password.value = ''; toast('Connected to Navidrome'); refresh();
      });
    });
    $('#imgretry')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const r = await api('images/retry', { method: 'POST', body: {} }); $('#imgstate').textContent = imgText(r); toast('Searching again');
    }));
    $('#imgcheck')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      const r = await api('images/recheck', { method: 'POST', body: {} }); toast(`Checking ${plural(r.checking, 'album', 'albums')}`);
    }));
    $('#ndoff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('navidrome', { method: 'DELETE' }); refresh(); }));
    $('#imp')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target, out = $('#impout');
      if (![...f.file.files].some((x) => x.size)) { out.textContent = 'Choose a file that is not empty first.'; return; }
      const lock = (on) => f.querySelectorAll('select,input,button').forEach((x) => (x.disabled = on));
      const body = new FormData(f), source = f.source.value; // read before lock(): disabled fields are left out of a form
      lock(true); out.textContent = 'Importing… keep this page open, this can take a while.';
      api('import/' + source, { method: 'POST', body })
        .then((r) => { out.textContent = `Done: ${fmtNum(r.added)} added, ${fmtNum(r.skipped)} already there, ${fmtNum(r.invalid)} skipped (incomplete).`; f.file.value = ''; })
        .catch((err) => { if (!(err instanceof AuthError)) out.textContent = why(err); })
        .finally(() => lock(false));
    });
    $('#expbtn')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await apiDownload('export', 'playtrail-backup.zip'); }));
    $('#restore')?.addEventListener('submit', async (e) => {
      e.preventDefault(); const f = e.target, out = $('#resout');
      if (!f.file.files[0]?.size) { out.textContent = 'Choose a backup file (.zip) first.'; return; }
      if (!(await confirmModal('All current data will be replaced by the backup. Continue?', { okLabel: 'Restore', danger: true }))) return;
      const lock = (on) => f.querySelectorAll('input,button').forEach((x) => (x.disabled = on));
      const body = new FormData(f); // read before lock(): disabled fields are left out of a form
      lock(true); out.textContent = 'Restoring… keep this page open.';
      try {
        const r = await api('restore', { method: 'POST', body });
        out.textContent = `Restored: ${plural(r.listens, 'listen', 'listens')}.`; f.file.value = '';
        setTimeout(refresh, 1200);
      } catch (err) { if (!(err instanceof AuthError)) out.textContent = why(err); }
      lock(false);
    });
    $('#appmode')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-appmode]'); if (!b || b.classList.contains('on')) return;
      setAppMode(b.dataset.appmode); activate(b.closest('.seg'), b); toast('Saved');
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
        f.reset(); toast('Password changed');
      });
    });
    $('#logout')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('logout', { method: 'POST', body: {} }); await dropPictures(); location.assign('/'); }));
  } };
}

/** A theme button with a light and a dark half; themes.css colours each half through data-palette + data-theme. */
const swatch = ([k, name]) => html`<button type="button" class="sw${k === palette() ? ' on' : ''}" data-skin="${k}" aria-pressed="${String(k === palette())}"><span class="sw-p" aria-hidden="true">${['light', 'dark'].map((m) => html`<span data-palette="${k}" data-theme="${m}"><b></b><i></i><i></i></span>`)}</span>${name}</button>`;

const tokenRows = (tokens) => tokens.length
  ? html`${tokens.map((t) => html`<div class="row static"><div class="meta"><div class="t">${t.label}</div><div class="s">Created ${fmtDate(t.created)} · ${t.lastUsed ? 'last used ' + ago(t.lastUsed) : 'not used yet'}</div></div><button class="btn danger" type="button" data-del="${t.id}">Delete</button></div>`)}`
  : html`<div class="empty">No keys yet.</div>`;

const ndState = (nd) => nd.env ? html`<p class="muted">Set through the server's environment variables.</p>`
  : nd.on ? html`<p><b>Connected</b> to ${nd.url} as ${nd.user}.</p>` : html`<p class="muted">Not connected yet.</p>`;

const imgText = (i) => i.albums + i.artists === 0
  ? 'All albums and artists have a picture.'
  : `Without a picture: ${plural(i.albums, 'album', 'albums')} and ${plural(i.artists, 'artist', 'artists')}.`;
