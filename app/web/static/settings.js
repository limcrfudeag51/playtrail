import { seg, activate, segs, placeAll, bounce } from './seg.js';
import { MODES, appMode, setAppMode, LOGOS, logoMode, setLogoMode, logo, KNOWN, shownApp, setAppName, spell, oneEach } from './apps.js';
import { SCHEMES, PALETTES, STYLES, style, setStyle, scheme, palette, setScheme, setPalette, banner, setBanner, homeMoves, setHomeMoves, trackTimes, setTrackTimes, HEATS, heatColor, setHeatColor, blur, setBlur } from './theme.js';
import { AMBIENTS, ambient, setAmbientPref } from './ambient.js';
import { dupesCard, wireDupes } from './dupes.js';
import { splitsCard, wireSplits } from './splits.js';
import { wireImport } from './importing.js';
import { openPictures, picturesLeft } from './pictures.js';
import { mergeList } from './merge.js';
import { usersCard, wireUsers } from './users.js';
import { privacyCard, wirePrivacy } from './privacy.js';
import { gridsCard, wireGrids } from './homegrids.js';
import { twoStepCard, ssoCard, devicesCard, wireAccount } from './account.js';
import { tr, LANG, LANGS, setLang, WEEK, CALENDAR, CLOCK, NUMS, setPref, LOC } from './i18n.js';
import { ic, syncAvatar } from './app.js';
import { spring, still } from './spring.js';
import { picker, wirePickers } from './ctxmenu.js';
import { state, userAvatar, profileName, reveal, ls, ymd, foldSays, rewindYear, addViewObs } from './ui.js';
import { calHook } from './history.js';
import { timeHook } from './timepick.js';
import { html, raw, api, era, apiDownload, dropPictures, AuthError, fmtNum, plural, fmtDate, ago, toast, confirmModal, checkUpdate, morph, nudge } from './lib.js';
import { dropZone } from './drop.js';

const $ = (s) => document.querySelector(s);

/** A failed request becomes a readable sentence; a dead network is not "Something went wrong". */
const why = (e) => e.message || tr('Something went wrong');

/** Loads one block; if it fails the rest of the page still works and that block says so. */
const load = async (path) => { try { return await api(path); } catch (e) { if (e instanceof AuthError) throw e; return { failed: why(e) }; } };

/** Everything the page shows, in one request: { path: answer }. A server that does not answer that gets asked part by part. */
const loadAll = async () => {
  try {
    const all = await api('settings');
    return Object.fromEntries(Object.entries(all).map(([k, p]) => {
      if (p.status === 401) throw new AuthError('login');
      return [k, p.status === 200 ? p.data : { failed: tr(p.data.error || 'Something went wrong') }];
    }));
  } catch (e) {
    if (e instanceof AuthError) throw e;
    const paths = ['privacy', '2fa', 'oidc', 'sessions', 'tokens', 'importers', 'navidrome', 'images', 'me', 'apps', 'follow/listenbrainz', 'follow/lastfm', 'merges', 'ai'];
    const all = Object.fromEntries(await Promise.all(paths.map(async (p) => [p, await load(p)])));
    if (all.me.admin) all.users = await load('users');
    return all;
  }
};
let early = null; // asked for while the finger was still on the cog; used once, and only when it is this fresh
export const askEarly = () => { if (early?.era === era && Date.now() - early.at < 1500) return; const e = early = { at: Date.now(), era, all: loadAll() }; e.all.catch(() => {}); };
const takeEarly = () => { const e = early; early = null; return e && e.era === era && Date.now() - e.at < 3000 ? e.all : loadAll(); };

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

const CARD_IC = { 'tokens-card': 'key', 'nd-card': 'navidrome', 'img-card': 'image', 'imp-card': 'inbox', 'dup-card': 'copy', 'split-card': 'split', 'merged-card': 'clock', 'bk-card': 'box', 'view-card': 'palette', 'grids-card': 'home', 'lang-card': 'globe', 'upd-card': 'refresh', 'apps-card': 'music', 'users-card': 'users', 'acc-card': 'user', 'priv-card': 'shield', 'look-card': 'search', 'conn-card': 'plug', 'ai-card': 'spark', 'tfa-card': 'lock', 'sso-card': 'link', 'dev-card': 'devices', 'exp-card': 'table', 'res-card': 'upload', 'pw-card': 'key', 'idp-card': 'link' };
/** The menu: per group its parts as [section, title, icon, the cards it shows]. The Android app adds "This phone" to the group 'connect'. */
const GROUPS = [
  ['you', 'You', [['account', 'Account', 'user', ['acc-card', 'pw-card', 'tfa-card', 'sso-card', 'dev-card']], ['privacy', 'Privacy', 'shield', ['priv-card', 'look-card', 'conn-card', 'idp-card']], ['display', 'Display', 'palette', ['view-card']], ['homepage', 'Home page', 'home', ['grids-card']], ['language', 'Language and format', 'globe', ['lang-card']]]],
  ['connect', 'Music', [['connections', 'Connections', 'plug', ['tokens-card', 'nd-card', 'lb-card', 'fm-card', 'ai-card']], ['library', 'Library', 'disc', ['dup-card', 'split-card', 'merged-card', 'img-card', 'apps-card']], ['import', 'Import and backup', 'inbox', ['imp-card', 'exp-card', 'bk-card', 'res-card']]]],
  ['server', 'Server', [['users', 'Users', 'users', ['users-card']], ['updates', 'Updates', 'refresh', ['upd-card']]]]];
const SEC_OF = Object.fromEntries(GROUPS.flatMap(([, , xs]) => xs.flatMap(([sec, , , cards]) => cards.map((c) => [c, sec]))));
let cur = ls.get('playtrail-settings') || 'display'; // the open part is remembered on this device
/** Opens settings on one part. */
export function openSettings(sec, go) {
  if (sec === 'keys') { sec = 'connections'; openPart = 'tokens-card'; } // the first step on Home
  if (sec === 'sso') { sec = 'account'; openPart = 'sso-card'; }
  cur = sec; ls.set('playtrail-settings', cur); jumped = true; go();
}
const LOGO_CARD = { 'nd-card': 'navidrome', 'lb-card': 'listenbrainz', 'fm-card': 'Last.fm' };
const cic = (id) => (LOGO_CARD[id] ? html`<span class="cic">${raw(logo(LOGO_CARD[id], 'i'))}</span>` : CARD_IC[id] ? html`<span class="cic">${ic(CARD_IC[id])}</span>` : '');
const MANY = GROUPS.flatMap(([, , xs]) => xs.map(([, , , cards]) => cards)).filter((c) => c.length > 1).flat(); // these share one surface: stack()
let openPart = ''; // the part that is unfolded, so it stays open when the page is drawn again
/** One block of settings. In a stack it is a part of the shared surface; with `fold` ({ note, alarm }) that part is one line that unfolds. */
function card(id, title, intro, body, badge = '', fold = null) {
  const label = tr(title);
  const inner = html`${intro ? html`<p>${typeof intro === 'string' ? tr(intro) : intro}</p>` : ''}${body}`;
  if (fold) {
    const on = id === openPart;
    return html`<section class="part fold${on ? ' open' : ''}" id="${id}" aria-labelledby="${id}-h"><h3 class="fh"><button type="button" aria-expanded="${String(on)}" aria-controls="${id}-b">${cic(id)}<span class="ft"><span id="${id}-h">${label}</span><small class="${fold.alarm ? 'danger-t' : ''}" data-st="${fold.sw ? '' : tr(badge)}">${fold.note}</small></span><span class="fs${fold.sw ? ' room' : ''}">${fold.sw ? '' : tr(badge)}</span>${ic('down')}</button>${fold.sw ? html`<span class="fsw">${fold.sw}</span>` : ''}</h3>
      <div class="fw"><div class="fb" id="${id}-b">${inner}</div></div></section>`;
  }
  const many = MANY.includes(id);
  return html`<section class="${many ? 'part' : 'sec card'}" id="${id}"${many ? '' : raw(` data-s="${SEC_OF[id]}"`)} aria-labelledby="${id}-h"><div class="chead${WINDOW.includes(id) ? ' win' : ''}"><h3 id="${id}-h">${cic(id)}<span>${label}</span></h3>${badge ? html`<span class="badge">${tr(badge)}</span>` : ''}</div>${inner}</section>`;
}
const WINDOW = ['acc-card', 'priv-card', 'view-card', 'grids-card', 'lang-card', 'users-card', 'upd-card']; // their name is the name of the window
/** The name on top of a window whose blocks have names of their own; the same name and icon as in the menu. */
const winHead = (sec) => { const [, t, icon] = GROUPS.flatMap(([, , xs]) => xs).find(([s]) => s === sec); return html`<div class="part"><div class="chead win"><h3><span class="cic">${ic(icon)}</span><span>${tr(t)}</span></h3></div></div>`; };
/** A small name above a few settings that belong together. */
const gh = (title) => html`<h4 class="gh">${tr(title)}</h4>`;
const stack = (sec, ...parts) => html`<div class="sec card stack" data-s="${sec}">${parts}</div>`;
/** A setting with its name on the left and the control on the right (wraps under it on a phone). */
const srow = (title, control, note = '') => html`<div class="srow"><div><h4>${tr(title)}</h4>${note ? html`<p>${tr(note)}</p>` : ''}</div>${control}</div>`;
/** What Home shows on this device only; it stands with the rest of the home page. */
const onHome = () => html`${srow('Rank changes on Home', html`<button type="button" role="switch" class="tgl" id="homemoves" aria-checked="${String(homeMoves() === 'on')}" aria-label="${tr('Rank changes on Home')}"><i></i></button>`, 'The arrows next to Artists and Tracks that show how many places something moved.')}
      ${rewindYear() ? srow('Rewind on Home', html`<button type="button" role="switch" class="tgl" id="homerewind" aria-checked="${String(ls.get('playtrail-rewind-hidden') !== String(rewindYear()))}" aria-label="${tr('Rewind on Home')}"><i></i></button>`, 'The Playtrail Rewind button on Home from mid-December to mid-January.') : ''}`;
/** A file picker that looks like a button; the chosen file name replaces the label. */
const filePick = (attrs, label) => html`<label class="btn ghost filebtn"><input class="vh" type="file" name="file" ${raw(attrs)}>${ic('clip')}<span data-fname>${tr(label)}</span></label>`;
/** One app from the history with the name it is shown as. */
function appRow(a) {
  const own = spell(a.name), now = shownApp(a.name), same = now === own;
  const opts = [...new Map([...KNOWN, ...(same ? [] : [now])].filter((n) => n.toLowerCase() !== a.name.toLowerCase()).map((n) => [n.toLowerCase(), n])).values()];
  return srow(own, picker(html`data-app="${a.name}"`.__raw, tr('Show {app} as', { app: own }), [['', tr('Not changed')], ...opts.map((n) => [n, n])], opts.includes(now) ? now : ''), plural(a.count, 'listen', 'listens'));
}
const group = (id, title, cards) => html`<section class="sgroup" id="${id}" aria-labelledby="${id}-h"><h2 class="grp" id="${id}-h">${tr(title)}</h2><div class="sgrid">${cards}</div></section>`;

export async function settingsPage() {
  const { privacy, '2fa': twoStep, oidc: sso, sessions, tokens, importers, navidrome: nd, images: img, me, apps: appList, 'follow/listenbrainz': lb, 'follow/lastfm': fm, merges, users, ai } = await takeEarly();
  const apps = Array.isArray(appList) ? oneEach(appList) : appList;
  for (const [id, d] of [['listenbrainz', lb], ['lastfm', fm]]) d.locked = connLocked(privacy, id);
  if (!me.failed) { state.me = me; syncAvatar(); }
  const people = me.admin ? users : null;
  const url = location.origin + '/apis/listenbrainz/1';
  const imp = Array.isArray(importers) ? importers : [];
  const showUpdates = Boolean(me.admin && me.updates !== false);
  const groups = GROUPS.map(([g, label, xs]) => [g, label, xs.filter(([sec]) => (sec !== 'users' || people) && (sec !== 'updates' || showUpdates))]).filter(([, , xs]) => xs.length);
  if (!groups.some(([, , xs]) => xs.some(([sec]) => sec === cur))) cur = 'display';
  return { title: tr('Settings'), body: html`<div class="sset"><h1 class="ttl">${tr('Settings')}</h1>
    <div class="sbody">
    <nav class="snav" aria-label="${tr('Settings')}"><i class="spill" aria-hidden="true"></i>${groups.map(([g, label, xs]) => html`<p class="sgl" data-gl="${g}">${tr(label)}</p>${xs.map(([sec, t, icon]) => html`<button type="button" data-go="${sec}"><span class="cic">${ic(icon)}</span><span>${tr(t)}<i class="udot" aria-hidden="true"></i></span>${ic('next')}</button>`)}`)}</nav>
    <div class="spane"><button type="button" class="sback">${ic('back')}${tr('Settings')}</button>
    ${group('you', 'You', html`
    ${stack('account', html`
    ${card('acc-card', 'Account', me.username ? html`${tr('Logged in as')} <b id="accname">${profileName(me)}</b>.` : '', html`${me.authed ? html`${gh('Profile')}<div class="avrow">
      <div class="avprev" id="avprev">${userAvatar(me, 300)}</div>
      <div class="avact"><h4>${tr('Profile picture')}</h4><p>${tr('Shown in the top bar. JPEG, PNG or GIF.')}</p></div>
      <div class="inline">
        <label class="btn ghost filebtn" id="avpick"><input class="vh" type="file" name="file" accept="image/jpeg,image/png,image/gif" id="avfile">${ic('image')}<span id="avlabel">${tr(me.avatar ? 'Change photo' : 'Choose photo')}</span></label>
        <button class="btn ghost danger-t" type="button" id="avdel"${me.avatar ? '' : raw(' hidden')}>${tr('Remove')}</button>
      </div>
    </div>
      ${gh('Logging in')}` : ''}`)}
    ${me.authed && !me.admin ? card('pw-card', 'Change password', '', html`<form id="ownpw"><input type="text" name="username" value="${me.username}" autocomplete="username" hidden>
        <div class="sfields"><input class="field" name="current" type="password" placeholder="${tr('Current password')}" required aria-label="${tr('Current password')}" autocomplete="current-password">
        <input class="field" name="password" type="password" placeholder="${tr('New password')}" required minlength="8" aria-label="${tr('New password')}" autocomplete="new-password"></div><div class="inline"><button class="btn" type="submit">${tr('Save password')}</button></div></form>`, '', { note: tr('This logs you out on your other devices.') }) : ''}
    ${me.authed && twoStep.possible !== false ? twoStepCard(twoStep, me, card, bad) : ''}
    ${me.authed ? ssoCard(sso, me, twoStep, card, bad) : ''}
    ${me.authed ? devicesCard(sessions, card, bad) : ''}
    <section class="part"><div class="inline"><button class="btn ghost danger-t" id="logout" type="button">${ic('logout')}${tr('Log out')}</button></div></section>`)}
    ${stack('privacy', privacyCard(privacy, card, bad))}
    ${card('view-card', 'Display', '', html`${gh('Appearance')}${srow('Style', html`<div id="look">${seg(STYLES, style(), { attr: 'data-look', label: tr('Style') })}</div>`, 'Record shelf shows your covers and photos large.')}
      ${srow('Light or dark', html`<div id="scheme">${seg(SCHEMES, scheme(), { attr: 'data-scheme', label: tr('Light or dark') })}</div>`)}
      <div class="sub"><h4>${tr('Theme')}</h4><p>${tr('Every theme has a light and a dark side.')}</p><div class="sws" id="pals">${PALETTES.map(swatch)}</div></div>
      <fieldset class="gboth" id="heatset"${palette() === 'std' ? '' : raw(' disabled')}>${srow('Heatmap colour', html`<div id="heatcolor">${seg(HEATS, heatColor(), { attr: 'data-heat-pick', label: tr('Heatmap colour') })}</div>`, 'The days on Home and in the Year overview. Only for the Default theme.')}</fieldset>
      ${srow('Background', html`<div id="ambient">${seg(AMBIENTS, ambient(), { attr: 'data-ambient-pick', label: tr('Background') })}</div>`, 'New: soft colour behind every page. Classic: the glow at the top.')}
      ${srow('Blur', html`<button type="button" role="switch" class="tgl" id="blur" aria-checked="${String(blur() === 'on')}" aria-label="${tr('Blur')}"><i></i></button>`, 'Frosted menus and windows, and soft photos in the background. Off: plain solid surfaces.')}
      ${srow('Picture banner', html`<button type="button" role="switch" class="tgl" id="banner" aria-checked="${String(banner() === 'on')}" aria-label="${tr('Picture banner')}"><i></i></button>`, 'A large cover or artist photo on artist and album pages.')}
      ${gh('History')}${srow('App logos', html`<div id="logos">${seg(LOGOS, logoMode(), { attr: 'data-logo', label: tr('App logos') })}</div>`, 'How app logos look in your history and on suggested pictures.')}
      ${srow('Apps in your history', html`<div id="appmode">${seg(MODES, appMode(), { attr: 'data-appmode', label: tr('Show apps as') })}</div>`, 'Shown as an icon, a name or both.')}
      ${srow('Listening dates on albums', html`<button type="button" role="switch" class="tgl" id="tracktimes" aria-checked="${String(trackTimes() === 'on')}" aria-label="${tr('Listening dates on albums')}"><i></i></button>`, 'When you last played each track of an album. Click a track to see every time.')}`)}
    ${gridsCard(card, srow, gh, onHome())}
    ${card('lang-card', 'Language and format', '', html`${srow('Language', html`<div id="lang">${seg(LANGS, LANG, { attr: 'data-lang', label: tr('Language') })}</div>`)}
      ${srow('Week starts on', html`<div data-pref="playtrail-week">${seg([['mon', tr('Monday')], ['sun', tr('Sunday')]], WEEK, { attr: 'data-v', label: tr('Week starts on') })}</div>`, 'For the calendar and the grid of days on Home.')}
      ${srow('Count week and month as', html`<div data-pref="playtrail-periods">${seg([['rolling', tr('Last 7 and 30 days')], ['calendar', tr('Calendar')]], CALENDAR ? 'calendar' : 'rolling', { attr: 'data-v', label: tr('Count week and month as') })}</div>`, WEEK === 'sun' ? 'Calendar starts on Sunday and on the 1st.' : 'Calendar starts on Monday and on the 1st.')}
      ${srow('Time', html`<div data-pref="playtrail-clock">${seg([['24', '13:46'], ['12', '1:46 PM']], CLOCK, { attr: 'data-v', label: tr('Time') })}</div>`)}
      ${srow('Numbers', html`<div data-pref="playtrail-nums">${seg([['dot', '1.044'], ['comma', '1,044'], ['space', '1 044'], ['none', '1044']], NUMS, { attr: 'data-v', label: tr('Numbers') })}</div>`)}`)}`)}
    ${group('connect', 'Music', html`
    ${stack('connections', html`${winHead('connections')}
      ${card('nd-card', 'Navidrome', nd.on || nd.env ? '' : 'Playtrail stores the API key or a login token on your server.', nd.failed ? bad('Navidrome', nd.failed) : html`
      ${connBody('nd', nd, nd.on || nd.env, ndState(nd), nd.env ? '' : html`<form id="nd"><div class="sfields"><input class="field" name="url" value="${nd.url || 'http://' + location.hostname + ':4533'}" placeholder="${tr('Navidrome address')}" required aria-label="${tr('Navidrome address')}" autocomplete="off" inputmode="url" autocapitalize="off" spellcheck="false">
        ${picker('name="authMode"', tr('Navidrome sign-in method'), [['key', tr('API key')], ['password', tr('Username and password')]], nd.on && !nd.usesKey ? 'password' : 'key')}
        <input class="field" name="apiKey" type="password" placeholder="${tr('Navidrome API key')}" required aria-label="${tr('Navidrome API key')}" autocomplete="off" spellcheck="false">
        <input class="field" name="user" value="${nd.user}" placeholder="${tr('Username')}" required aria-label="${tr('Navidrome username')}" autocomplete="off" autocapitalize="off">
        <input class="field" name="password" type="password" placeholder="${tr('Password')}" required aria-label="${tr('Navidrome password')}" autocomplete="new-password"></div>
        <p id="ndhint" class="note">${tr('Create a key in Navidrome under Players & API keys. For older servers, choose Username and password.')}</p>
        <p id="ndpw" class="note">${tr(PW_GOES)}</p>
        <div class="inline"><button class="btn" type="submit" ${nd.on && nd.off ? 'disabled' : ''}>${ic('plug')}${tr(nd.on ? 'Reconnect' : 'Connect')}</button>${nd.on ? html`<button class="btn ghost" type="button" id="ndoff">${tr('Disconnect')}</button>` : ''}</div></form>`)}`, ...ndHead(nd))}
      ${followCard(FOLLOW[0], lb)}
      ${followCard(FOLLOW[1], fm)}
      ${aiCard(ai)}
      ${card('tokens-card', 'API keys', html`${tr('Use a key to send what you listen to to Playtrail (for example with multi-scrobbler). Address:')} <span class="code">${url}</span>`, Array.isArray(tokens) ? html`
      <div class="list" id="tokens">${tokenRows(tokens)}</div>
      <form class="inline" id="newtoken"><input class="field" name="label" placeholder="${tr('Name, e.g. multi-scrobbler')}" required maxlength="60" aria-label="${tr('Name of the key')}" autocomplete="off"><button class="btn" type="submit">${ic('plus')}${tr('Create key')}</button></form>
      <div id="newtokenout" aria-live="polite"></div>` : bad('API keys', tokens.failed), Array.isArray(tokens) ? plural(tokens.length, 'key', 'keys') : 'Not working', { note: tr('Let an app send what you listen to'), alarm: !Array.isArray(tokens) })}`)}
    ${stack('library', html`${winHead('library')}
      ${card('dup-card', 'Duplicates', '', dupesCard)}
      ${card('split-card', 'Split artists', '', splitsCard)}
      ${card('merged-card', 'Merged earlier', 'Every merge from version 0.6 on can be undone, also much later.', merges.failed ? bad('Merged earlier', merges.failed) : html`<div id="merged"></div>`,
    merges.failed ? 'Not working' : tr('{n} merged', { n: fmtNum(merges.total) }), { note: tr('See what you merged and undo it'), alarm: Boolean(merges.failed) })}
      ${card('img-card', 'Pictures', '', img.failed ? bad('Pictures', img.failed) : html`<p id="imgstate" aria-live="polite">${imgText(img)}</p>
      <div class="inline"><button class="btn" id="imgpick" type="button">${ic('image')}<span>${pickText(img)}</span></button><button class="btn ghost" id="imgretry" type="button">${ic('refresh')}${tr('Search again')}</button><button class="btn ghost" id="imgcheck" type="button">${ic('search')}${tr('Check covers')}</button></div>
      <p class="note">${tr('Runs in the background. "Check covers" looks for better covers for singles.')}</p>`)}
      ${card('apps-card', 'App names', 'Show an app under another name, for example history from Last.fm as Tidal. Only how it looks changes; your listens stay the same.', html`${apps.failed ? bad('Apps', apps.failed) : apps.length ? html`<div id="appnames">${apps.map(appRow)}</div>` : html`<p class="empty">${tr('No apps in your history yet.')}</p>`}`, apps.failed ? 'Not working' : plural(apps.length, 'app', 'apps'), { note: tr('Show an app under another name'), alarm: Boolean(apps.failed) })}`)}
    ${stack('import', html`${winHead('import')}
      ${card('imp-card', 'Import', 'Bring in your history from another service. You first see what is in it; listens already in Playtrail are skipped.', imp.length ? html`<form id="imp"><div class="inline">${picker('name="source"', tr('Source'), imp.map((i) => [i.id, i.name]))}
        ${filePick('multiple', 'Choose files')}<button class="btn" type="submit">${ic('search')}${tr('Preview')}</button></div>
        <p id="hint" class="note">${tr(imp[0].hint)}</p><p class="note droptip">${tr('You can also drop the files here.')}</p><div id="impout" class="muted" aria-live="polite"></div></form>` : bad('Import sources', importers.failed || tr('No sources found.')))}
      ${card('exp-card', 'Export', 'All your listens in an open format, for a spreadsheet, another app or simply to keep.', html`<form id="exp"><div class="inline">${picker('name="format"', tr('Format'), [['csv', tr('Table (CSV)')], ['json', 'ListenBrainz (JSON)']])}<button class="btn ghost" type="submit">${ic('download')}${tr('Download')}</button></div></form>`)}
      ${card('bk-card', 'Backup', 'One file with your listens, settings and pictures. Navidrome, API keys and the look of this browser, such as the theme, are left out.', html`
      <form id="backup">${srow('Protect with a password', html`<button type="button" role="switch" class="tgl" id="bklock" aria-checked="false" aria-controls="bkpw" aria-label="${tr('Protect with a password')}"><i></i></button>`, 'Nobody can open the file without it, on your computer or in the cloud.')}
        <div id="bkpw" hidden><div class="sfields"><input class="field" type="password" name="password" placeholder="${tr('Password for this backup')}" aria-label="${tr('Password for this backup')}" autocomplete="new-password"><input class="field" type="password" name="again" placeholder="${tr('The same password again')}" aria-label="${tr('The same password again')}" autocomplete="new-password"></div>
          <p class="note">${tr('Keep it somewhere safe: without this password nobody can restore the backup, not even you.')}</p></div>
        <div class="inline"><button class="btn ghost" id="expbtn" type="submit">${ic('download')}${tr('Download backup')}</button></div></form>`)}
      ${card('res-card', 'Restore', 'Replaces your current data. A copy is kept for up to 30 days.', html`<form id="restore"><div class="inline">${filePick('', 'Choose backup')}<button class="btn ghost danger-t" type="submit">${ic('upload')}${tr('Restore')}</button></div><p class="note droptip">${tr('You can also drop the backup here.')}</p>
        <div id="respw" hidden><div class="sfields"><input class="field" type="password" name="password" placeholder="${tr('Password of this backup')}" aria-label="${tr('Password of this backup')}" autocomplete="off"></div></div><div id="resout" class="muted" aria-live="polite"></div></form>`)}`)}`)}
    ${group('server', 'Server', html`
    ${people ? usersCard(people, card, bad) : ''}
    ${showUpdates ? card('upd-card', 'Updates', '', html`${srow('Check for updates', html`<button type="button" role="switch" class="tgl" id="upd" aria-checked="${String(me.checks)}" aria-label="${tr('Check for updates')}"><i></i></button>`, 'Your server asks GitHub every few hours whether a newer Playtrail is out.')}
      <div class="srow"><div class="updstate" id="updstate" aria-live="polite"></div><button type="button" class="btn ghost" id="updnow">${ic('refresh')}${tr('Check now')}</button></div>
      <div class="updnotes" id="updnotes" hidden></div>`) : ''}`)}
    </div></div></div>`,
  after() {
    const refresh = () => document.dispatchEvent(new Event('playtrail:refresh'));
    const hints = Object.fromEntries(imp.map((i) => [i.id, i.hint]));
    document.querySelectorAll('[data-reload]').forEach((b) => b.addEventListener('click', refresh));
    document.querySelectorAll('.filebtn input').forEach((i) => i.addEventListener('change', () => { const s = i.parentElement.querySelector('[data-fname]'); if (!s) return; s.dataset.empty ||= s.textContent; s.textContent = [...i.files].map((f) => f.name).join(', ') || s.dataset.empty; }));
    const root = [...document.querySelectorAll('.sset')].pop();
    reveal(root);
    const glide = wireLayout(root);
    let doubles;
    const merged = async (first) => {
      const box = root.querySelector('#merged'); if (!box) return; // it failed to load
      await mergeList(box, { first, done: () => doubles?.(), count: (n) => foldSays(root.querySelector('#merged-card'), null, tr('{n} merged', { n: fmtNum(n) })) }).catch((e) => { if (!(e instanceof AuthError)) box.textContent = why(e); });
    };
    merged(merges);
    doubles = wireDupes(why, merged);
    wireSplits(why);
    wireGrids(why, () => gridsCard(card, srow, gh, ''), () => { reveal(root); glide(); });
    wirePickers(root);
    wireUsers(act, refresh);
    wireAccount(act, refresh, me.username);
    const paintPrivacy = wirePrivacy(why, (p) => { // the parts that depend on it follow
      const on = p.services.some((s) => s.id === 'github' && s.on && !s.by) && !p.offline && !p.by;
      if (me.checks !== on && !me.failed) { me.checks = on; $('#upd')?.setAttribute('aria-checked', String(on)); updState(); }
      stale = true;
    });
    wireConns(paintPrivacy);
    document.querySelectorAll('[data-jump]').forEach((a) => a.addEventListener('click', (e) => {
      e.preventDefault(); document.getElementById(a.dataset.jump)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    }));
    $('#imp select')?.addEventListener('change', (e) => { $('#hint').textContent = tr(hints[e.target.value] || ''); });
    const reloadTokens = async () => { const xs = await api('tokens'); $('#tokens').innerHTML = tokenRows(xs).__raw; foldSays($('#tokens-card'), null, plural(xs.length, 'key', 'keys')); };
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
      const syncMode = () => {
        const key = mode.value === 'key';
        for (const name of ['apiKey', 'user', 'password']) {
          const field = ndForm.elements[name];
          field.disabled = field.hidden = (name === 'apiKey') !== key;
          if (field.disabled && name !== 'user') field.value = '';
        }
        $('#ndhint').hidden = !key; $('#ndpw').hidden = key;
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
      const r = await api('images/retry', { method: 'POST', body: {} }); showImages(r);
    }, tr('Searching again')));
    const pictures = (more) => openPictures({ all: !img.albums && !img.artists, done: () => api('images').then((r) => { Object.assign(img, r); showImages(r); }).catch(() => {}), ...more });
    $('#imgpick')?.addEventListener('click', () => pictures());
    const before = picturesLeft(); // back from the page of an artist or album
    if (before && $('#imgpick')) pictures(before);
    $('#imgcheck')?.addEventListener('click', (e) => act(e.currentTarget, async () => {
      return api('images/recheck', { method: 'POST', body: {} });
    }, (r) => tr('Checking {n}', { n: plural(r.checking, 'album', 'albums') }))); // the button says how many it checks
    $('#ndoff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('navidrome', { method: 'DELETE' }); refresh(); }));
    for (const v of FOLLOW) {
      const cal = $(`#${v.id}cal`), clr = $(`#${v.id}clr`);
      const setFrom = (day) => {
        if (day) cal.dataset.day = day; else delete cal.dataset.day;
        cal.querySelector('.btn span').textContent = day ? new Date(day + 'T12:00:00').toLocaleDateString(LOC, { day: 'numeric', month: 'long', year: 'numeric' }) : tr('Everything');
        clr.hidden = $(`#${v.id}at`).hidden = !day; // a time only means something with a day
      };
      if (cal) {
        const [day] = followFrom(v.id === 'lb' ? lb : fm);
        calHook(cal, day, setFrom, 'day', { any: true, float: true }); // hooked once: hooking again would double its listeners
        timeHook($(`#${v.id}clk`), $(`#${v.id}f`).elements.at);
        setFrom(day);
        clr.addEventListener('click', () => { setFrom(''); cal.querySelector('.btn').focus(); });
      }
      $(`#${v.id}hist`)?.addEventListener('click', (e) => { const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true'; b.setAttribute('aria-checked', String(on)); $(`#${v.id}from`).hidden = !on; });
      $(`#${v.id}f`)?.addEventListener('submit', (e) => {
        e.preventDefault(); const f = e.target, body = { user: f.user.value, history: $(`#${v.id}hist`).getAttribute('aria-checked') === 'true' };
        if (f.apiKey) body.apiKey = f.apiKey.value.trim();
        const from = $(`#${v.id}cal`).dataset.day;
        if (body.history && from) body.from = Math.floor(new Date(`${from}T${f.at.value || '00:00'}`).getTime() / 1000); // in the time zone of this device
        act(f.querySelector('button[type=submit]'), () => api('follow/' + v.path, { method: 'POST', body }), tr('Connected'))
          .then((ok) => { if (ok) setTimeout(refresh, 1500); }); // the first fetch runs meanwhile, so the status line has news
      });
      for (const what of ['new', 'similar']) {
        $(`#${v.id}${what}`)?.addEventListener('click', async (e) => {
          const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
          b.setAttribute('aria-checked', String(on));
          try { await api(`follow/${v.path}/${what}`, { method: 'POST', body: { on } }); }
          catch (err) { b.setAttribute('aria-checked', String(!on)); if (!(err instanceof AuthError)) toast(why(err)); }
        });
      }
      $(`#${v.id}off`)?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('follow/' + v.path, { method: 'DELETE' }); refresh(); }));
    }
    $('#aif')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-ai]');
      if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); $('#aifields').innerHTML = aiFields(b.dataset.ai, ai).__raw; }
    });
    $('#aif')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target;
      act(f.querySelector('[type=submit]'), () => api('ai', { method: 'POST', body: { url: f.url.value.trim(), key: f.key.value.trim(), model: f.model.value.trim() } }), tr('Saved')).then((ok) => { if (ok) refresh(); });
    });
    $('#aioff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('ai', { method: 'DELETE' }); refresh(); }));
    wireImport(why);
    $('#exp')?.addEventListener('submit', (e) => {
      e.preventDefault(); const format = e.target.format.value;
      act(e.target.querySelector('[type=submit]'), () => apiDownload('export/listens', 'playtrail-listens.' + format, { format }), tr('Downloaded'));
    });
    /** Files dropped on a card are chosen, as with its button; importing or restoring still takes a click. */
    const dropFiles = (f, many) => { if (f) dropZone(f.closest('.part'), { signal: leaves(), text: many ? 'Drop your files here' : 'Drop your backup here', ready: () => !f.file.disabled, drop: (dt) => {
      if ([...dt.items].some((i) => i.webkitGetAsEntry?.()?.isDirectory)) { toast(tr('Drop the files themselves, not the folder')); return; }
      if (!many && dt.files.length > 1) { toast(tr('Drop one file')); return; }
      f.file.files = dt.files; f.file.dispatchEvent(new Event('change'));
    } }); };
    dropFiles($('#imp'), true); dropFiles($('#restore'), false);
    const pwOf = (s) => s.normalize('NFC'); // é typed on another keyboard must stay the same password
    $('#bklock')?.addEventListener('click', (e) => {
      const on = e.currentTarget.getAttribute('aria-checked') !== 'true', f = $('#backup');
      e.currentTarget.setAttribute('aria-checked', String(on)); $('#bkpw').hidden = !on;
      f.password.required = f.again.required = on; if (on) f.password.focus();
    });
    $('#backup')?.addEventListener('input', (e) => e.currentTarget.again.setCustomValidity(''));
    $('#backup')?.addEventListener('submit', (e) => {
      e.preventDefault(); const f = e.target, on = !$('#bkpw').hidden;
      if (on && f.password.value !== f.again.value) { f.again.setCustomValidity(tr('The two passwords are not the same.')); f.again.reportValidity(); return; }
      act($('#expbtn'), async () => { await apiDownload('export', 'playtrail-backup.zip' + (on ? '.age' : ''), on ? { password: pwOf(f.password.value) } : {}); }, tr('Downloaded'));
    });
    const askPw = (on) => { const box = $('#respw'); box.hidden = !on; box.querySelector('input').required = on; if (!on) box.querySelector('input').value = ''; };
    $('#restore')?.file.addEventListener('change', (e) => { if (e.target.files[0]) $('#resout').textContent = ''; askPw(/\.age$/i.test(e.target.files[0]?.name || '')); });
    $('#restore')?.addEventListener('submit', async (e) => {
      e.preventDefault(); const f = e.target, out = $('#resout');
      if (!f.file.files[0]?.size) { out.textContent = ''; nudge(f.querySelector('[type=submit]'), f.file.files.length ? tr('This file is empty') : tr('Choose a file first')); return; }
      if (!(await confirmModal(tr('All current data will be replaced by the backup. Continue?'), { okLabel: tr('Restore'), danger: true }))) return;
      const lock = (on) => f.querySelectorAll('input,button').forEach((x) => (x.disabled = on));
      const body = new FormData(); // the password first: the server needs it before the file
      if (!$('#respw').hidden) body.append('password', pwOf(f.password.value));
      body.append('file', f.file.files[0]);
      lock(true); out.textContent = tr('Restoring… keep this page open.');
      try {
        const r = await api('restore', { method: 'POST', body });
        out.textContent = tr('Restored: {n}.', { n: plural(r.listens, 'listen', 'listens') });
        if (r.missing) toast(tr('This backup misses {n}. Playtrail looks for them again.', { n: plural(r.missing, 'picture', 'pictures') }), { action: [tr('Close'), () => {}] }); // stays longer, also when the page is made again
        f.file.value = ''; f.file.dispatchEvent(new Event('change'));
        setTimeout(refresh, 1200);
      } catch (err) {
        if (!(err instanceof AuthError)) out.innerHTML = html`<p class="err" role="alert">${why(err)}</p>`.__raw;
        if (err.need === 'password') { lock(false); askPw(true); f.password.select(); return; }
      }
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
      if (!me.checks) {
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
      b.setAttribute('aria-checked', String(on)); // answers the click at once
      api('privacy', { method: 'POST', body: { service: 'github', on } }).then((p) => {
        paintPrivacy(p); me.checks = on && !p.offline && !p.by; b.setAttribute('aria-checked', String(me.checks));
        updState(); toast(tr(me.checks === on ? 'Saved' : 'This is switched off in Settings → Privacy'));
      }).catch((err) => { b.setAttribute('aria-checked', String(!on)); if (!(err instanceof AuthError)) toast(why(err)); });
    });
    $('#homerewind')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); ls.set('playtrail-rewind-hidden', on ? '' : String(rewindYear() || new Date().getFullYear())); toast(tr('Saved'));
    });
    $('#ambient')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-ambient-pick]'); if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); setAmbientPref(b.dataset.ambientPick); toast(tr('Saved')); }
    });
    $('#heatcolor')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-heat-pick]'); if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); setHeatColor(b.dataset.heatPick); toast(tr('Saved')); }
    });
    $('#blur')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setBlur(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    $('#homemoves')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setHomeMoves(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    $('#tracktimes')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setTrackTimes(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    $('#banner')?.addEventListener('click', (e) => {
      const b = e.currentTarget, on = b.getAttribute('aria-checked') !== 'true';
      b.setAttribute('aria-checked', String(on)); setBanner(on ? 'on' : 'off'); toast(tr('Saved'));
    });
    document.querySelectorAll('[data-pref]').forEach((p) => p.addEventListener('click', (e) => {
      const b = e.target.closest('[data-v]'); if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); setPref(p.dataset.pref, b.dataset.v); } // reloads, so every list follows
    }));
    $('#lang')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-lang]'); if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); setLang(b.dataset.lang); }
    });
    $('#scheme')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-scheme]'); if (b && !b.classList.contains('on')) setScheme(b.dataset.scheme);
    });
    $('#look')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-look]'); if (b && !b.classList.contains('on')) { activate(b.closest('.seg'), b); setStyle(b.dataset.look); }
    });
    $('#pals')?.addEventListener('click', (e) => {
      const b = e.target.closest('[data-skin]'); if (!b || b.classList.contains('on')) return;
      setPalette(b.dataset.skin); $('#heatset').disabled = b.dataset.skin !== 'std'; // the other themes have a heatmap of their own colour
      $('#pals').querySelectorAll('.sw').forEach((x) => { x.classList.toggle('on', x === b); x.setAttribute('aria-pressed', String(x === b)); });
    });
    const avText = () => { const l = root.querySelector('#avlabel'); if (l) l.textContent = tr(me.avatar ? 'Change photo' : 'Choose photo'); };
    const paintAvatar = (id) => {
      me.avatar = id || '';
      if (state.me) state.me.avatar = me.avatar;
      syncAvatar();
      const prev = root.querySelector('#avprev');
      if (prev) { prev.innerHTML = userAvatar(me, 300).__raw; reveal(prev); }
      avText();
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
      finally { input.value = ''; input.disabled = false; avText(); } // removed again while the button still said "Updated"
    });
    const avFile = root.querySelector('#avfile');
    if (avFile) dropZone(avFile.closest('.avrow'), { signal: leaves(), text: 'Drop your picture here', ready: () => !avFile.disabled, drop: (dt) => { // a dropped photo goes the way of a chosen one
      if (!/^image\/(png|jpeg|gif)$/.test(dt.files[0]?.type)) { toast(tr('Choose a JPEG, PNG or GIF')); return; }
      avFile.files = dt.files; avFile.dispatchEvent(new Event('change'));
    } });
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

const calm = still;
const EASE = 'cubic-bezier(.2,.8,.2,1)';
let stale = false; // something was switched in Privacy that another part shows as well
let jumped = false; // came for one part (a link on Home): on a phone open it straight away
/** The menu on the left chooses which part is shown; on a phone the menu comes first. */
function wireLayout(root) {
  const phone = () => matchMedia('(max-width:760px)').matches;
  const cards = () => [...root.querySelectorAll('.sec.card')]; // looked up each time: a card can be drawn again
  let pillY = null, pillSpring = null;
  const movePill = (pill, y) => {
    const set = (v) => { pillY = v; pill.style.transform = `translateY(${v}px)`; };
    const velocity = pillSpring?.velocity ?? 0; pillSpring?.stop();
    if (pillY === null || !root.classList.contains('ready')) set(y);
    else pillSpring = spring({ ...bounce(y - pillY), from: pillY, to: y, velocity, onUpdate: set });
  };
  const glide = () => { // the menu highlight moves to the chosen one
    placeAll(segs(root)); // cards that just became visible or changed width were measured at width 0 or at another size
    const on = root.querySelector('.snav .on'), pill = root.querySelector('.spill');
    if (on && pill) { movePill(pill, on.offsetTop); pill.style.height = on.offsetHeight + 'px'; const t = on.children[1]; pill.style.setProperty('--x', t.offsetLeft + 'px'); pill.style.setProperty('--w', t.offsetWidth + 'px'); } // --x, --w: the words, for the line under them (shelf.css)
  };
  const gone = new AbortController();
  document.addEventListener('playtrail:style', () => { if (root.isConnected) glide(); }, { signal: gone.signal }); // the words have moved
  let growing = null, settle = () => {}; // the running change of part; settle() finishes it at once
  /** Another part: the window itself stays and springs to its new height. The old content fades out, the new one comes in from the side of the menu you go to. */
  const change = (was, height, dir) => {
    const speed = growing?.velocity ?? 0; settle();
    const now = cards().find((c) => !c.hidden);
    if (calm() || !was || !now || was === now) return;
    const full = now.offsetHeight, moves = [];
    was.hidden = false; was.inert = true; was.classList.add('going'); now.classList.add('coming');
    const mine = settle = () => {
      settle = () => {}; growing?.stop(); growing = null; moves.forEach((m) => m.cancel());
      was.hidden = was.dataset.s !== cur; was.inert = false; was.classList.remove('going'); now.classList.remove('coming'); now.style.height = '';
    };
    const out = was.animate([{ opacity: 1, transform: 'none' }, { opacity: 0, transform: `translateY(${dir * -8}px)` }], { duration: 100, easing: 'ease-out', fill: 'forwards' });
    out.onfinish = () => { was.hidden = true; };
    moves.push(out, ...[...now.children].map((c, k) => c.animate([{ opacity: 0, transform: `translateY(${dir * 16}px)` }, { opacity: 1, transform: 'none' }],
      { duration: 280, delay: 70 + Math.min(k, 6) * 20, easing: EASE, fill: 'backwards' })));
    growing = spring({ ...bounce(full - height), from: height, to: full, velocity: speed, onUpdate: (h) => { now.style.height = h + 'px'; }, onDone: () => Promise.allSettled(moves.map((m) => m.finished)).then(() => { if (settle === mine) settle(); }) });
  };
  root.addEventListener('click', (e) => { if (growing && e.target.closest('.sec [aria-expanded]')) settle(); }, true); // what unfolds needs a height that is free
  const paint = () => {
    root.querySelectorAll('[data-go]').forEach((b) => {
      const on = b.dataset.go === cur; b.classList.toggle('on', on);
      b.setAttribute('aria-current', String(on));
    });
    cards().forEach((c) => { c.hidden = c.dataset.s !== cur; });
    glide();
  };
  const slide = (el, dx) => { if (!calm()) el.animate([{ opacity: 0, transform: `translateX(${dx}px)` }, { opacity: 1, transform: 'none' }], { duration: 300, easing: EASE }); };
  const unfold = (part) => { // one open at a time
    const box = part.parentElement, old = box.querySelector('.fold.open'), top = part.getBoundingClientRect().top;
    const gone = old && old !== part && old.compareDocumentPosition(part) & Node.DOCUMENT_POSITION_FOLLOWING ? old.querySelector('.fw').offsetHeight : 0;
    openPart = part === old ? '' : part.id;
    box.querySelectorAll('.fold').forEach((x) => { const on = x.id === openPart; x.classList.toggle('open', on); x.querySelector('.fh > button').setAttribute('aria-expanded', String(on)); });
    if (top - gone < 72) window.scrollBy({ top: top - gone - 84, behavior: calm() ? 'auto' : 'smooth' }); // the one above closes: keep this line in sight
  };
  root.addEventListener('click', (e) => {
    const line = e.target.closest('.fh > button'); if (line) { unfold(line.closest('.fold')); return; }
    const go = e.target.closest('[data-go]');
    if (go) {
      const order = [...root.querySelectorAll('[data-go]')], was = cards().find((c) => !c.hidden && !c.inert), height = was?.offsetHeight, dir = Math.sign(order.indexOf(go) - order.findIndex((b) => b.dataset.go === cur));
      cur = go.dataset.go; ls.set('playtrail-settings', cur); paint();
      if (phone()) { ls.set('playtrail-settings-open', '1'); root.classList.add('open'); glide(); slide(root.querySelector('.spane'), 40); window.scrollTo(0, 0); root.querySelector('.sback').focus({ preventScroll: true }); } else change(was, height, dir);
      if (stale) { stale = false; document.dispatchEvent(new Event('playtrail:refresh')); }
    } else if (e.target.closest('.sback')) { ls.set('playtrail-settings-open', ''); root.classList.remove('open'); slide(root.querySelector('.snav'), -40); glide(); root.querySelector(`[data-go="${cur}"]`)?.focus(); }
  });
  if (jumped || ls.get('playtrail-settings-open')) { // on a phone: back in the part you left open
    root.classList.add('open'); jumped = false;
    if (phone()) ls.set('playtrail-settings-open', '1');
  }
  paint();
  requestAnimationFrame(() => root.classList.add('ready')); // from now on the highlight glides; not on the first paint
  let width = 0; // only when the width changes: the height moves along with every change of part
  const sized = new ResizeObserver(() => { if (root.isConnected && root.offsetWidth !== width) { width = root.offsetWidth; glide(); } });
  sized.observe(root);
  addViewObs({ disconnect() { gone.abort(); sized.disconnect(); } }); // otherwise every visit to Settings stays in memory
  return glide;
}

/** A theme button with a light and a dark half; themes.css colours each half through data-palette + data-theme. */
const swatch = ([k, name]) => html`<button type="button" class="sw${k === palette() ? ' on' : ''}" data-skin="${k}" aria-pressed="${String(k === palette())}"><span class="sw-p" aria-hidden="true">${['light', 'dark'].map((m) => html`<span data-palette="${k}" data-theme="${m}"><b></b><i></i><i></i></span>`)}</span>${tr(name)}</button>`;

const tokenRows = (tokens) => tokens.length
  ? html`${tokens.map((t) => html`<div class="row static"><div class="meta"><div class="t">${t.label}</div><div class="s">${tr('Created')} ${fmtDate(t.created)} · ${t.lastUsed ? tr('last used') + ' ' + ago(t.lastUsed) : tr('not used yet')}</div></div><button class="btn danger" type="button" data-del="${t.id}">${tr('Delete')}</button></div>`)}`
  : html`<div class="empty">${tr('No keys yet.')}</div>`;

/** Switched off from higher up (Send nothing out, the main user or the server), so the connection's own switch cannot turn it on. */
const connLocked = (p, id) => Boolean(p.offline || p.by || p.services?.find((s) => s.id === id)?.by);
/** The switch on the line of a connection pauses it (the same one as in Privacy). */
const connSw = (service, name, d) => html`<button type="button" role="switch" class="tgl" data-conn="${service}" aria-checked="${String(!d.off)}" aria-label="${tr('Use {name}', { name })}" ${d.locked ? 'disabled' : ''}><i></i></button>`;
/** Connected: how it is doing and what you can do; the form only opens with Edit. Not connected yet: just the form. */
const connBody = (id, d, on, stateText, form) => !on ? form : html`<div class="cstate" id="${id}state" aria-live="polite">${stateText}</div>
      <div class="inline"><button class="btn" type="button" data-now ${d.off ? 'disabled' : ''}>${ic('refresh')}${tr('Fetch now')}</button>${form ? html`<button class="btn ghost" type="button" data-edit aria-expanded="false" aria-controls="${id}edit">${tr('Edit')}</button>` : ''}</div>
      ${form ? html`<div class="cedit" id="${id}edit"><div>${form}</div></div>` : ''}`;
const CONNS = () => [...FOLLOW.map((v) => ({ card: v.card, id: v.id, path: 'follow/' + v.path, service: v.path, state: (d) => followState(v, d), head: (d) => followHead(v, d) })),
  { card: 'nd-card', id: 'nd', path: 'navidrome', service: 'navidrome', state: ndState, head: ndHead }];
function wireConns(paintPrivacy) {
  for (const c of CONNS()) {
    const box = $('#' + c.card), sw = box?.querySelector('[data-conn]'), now = box?.querySelector('[data-now]');
    if (!sw) continue;
    const paint = (d) => { // in place, so the switch glides and the focus stays
      d.locked = sw.disabled;
      $(`#${c.id}state`).innerHTML = c.state(d).__raw;
      const [, { note, alarm }] = c.head(d), small = box.querySelector('.ft small');
      foldSays(box, note); small.classList.toggle('danger-t', alarm);
      box.querySelectorAll('[data-now],[type=submit]').forEach((b) => { b.disabled = Boolean(d.off); });
    };
    box.querySelector('[data-edit]')?.addEventListener('click', (e) => {
      const on = box.querySelector('.cedit').classList.toggle('open');
      e.currentTarget.setAttribute('aria-expanded', String(on));
    });
    sw.addEventListener('click', async () => {
      if (sw.dataset.busy) return;
      const on = sw.getAttribute('aria-checked') !== 'true';
      sw.setAttribute('aria-checked', String(on)); sw.dataset.busy = '1'; // answers the click at once
      try {
        paintPrivacy(await api('privacy', { method: 'POST', body: { service: c.service, on } }));
        paint(await api(c.path));
        if (on) setTimeout(() => api(c.path).then((d) => { if (box.isConnected && !d.off) paint(d); }).catch(() => {}), 2500); // it fetches at once: show what came in
      } catch (e) {
        sw.setAttribute('aria-checked', String(!on));
        if (!(e instanceof AuthError)) toast(why(e));
      }
      delete sw.dataset.busy;
    });
    now.addEventListener('click', () => act(now, async () => {
      const r = await api(c.path + '/now', { method: 'POST', body: {} });
      if (r.user) paint(r);
      now.disabled = true; // until the button has told how it went
      if (r.status?.error) throw new Error(tr(r.status.error));
      return r;
    }, (r) => (r.running ? tr('Still fetching') : c.id === 'nd' ? (r.playing ? tr('{n} playing', { n: fmtNum(r.playing) }) : tr('Nothing playing'))
      : r.status?.added ? tr('{n} new', { n: fmtNum(r.status.added) }) : tr('Nothing new'))));
  }
}

/** ListenBrainz and Last.fm: a user name (and for Last.fm a key) whose listens Playtrail fetches every few minutes. */
const FOLLOW = [
  { id: 'lb', path: 'listenbrainz', card: 'lb-card', name: 'ListenBrainz', short: 'Fetches plays from Spotify and more', intro: 'Playtrail also keeps the app each track was played in.',
    user: () => tr('ListenBrainz user name'), hist: 'Off: only what you play from now on. Leave it off if you already imported a ListenBrainz export.',
    note: () => tr('Using Spotify? Connect it once on listenbrainz.org under Settings → Connect services. Spotify asks you to reconnect there every six months.') },
  { id: 'fm', path: 'lastfm', card: 'fm-card', name: 'Last.fm', short: 'Fetches your scrobbles', intro: 'Last.fm does not say which app played them.',
    user: () => tr('Last.fm user name'), hist: 'Off: only what you play from now on. Leave it off if you already imported a Last.fm export.',
    note: () => html`${tr('Reading scrobbles needs an API key from a Last.fm Pro account.')} <a href="https://www.last.fm/api/account/create" target="_blank" rel="noopener">${tr('Create a key')}</a>. ${tr('No Pro? Connect Last.fm to ListenBrainz on listenbrainz.org under Settings → Connect services, and connect ListenBrainz here. Your scrobbles then come in that way.')}`, key: true },
];
const followBad = (d) => Boolean(d.failed || (d.status?.error && !d.status.wait && !d.off)); // wait: it passes by itself
/** What the folded card says: [status, { note, alarm }]. */
const followHead = (v, d) => [followBad(d) ? 'Not working' : d.user ? (d.off ? 'Paused' : 'Connected') : 'Not connected',
  { note: !d.user ? tr(v.short) : d.off ? tr(d.locked ? 'Switched off in Privacy' : 'Paused') : followBad(d) ? tr(d.status.error) : tr('Connected as {user}', { user: d.user }), alarm: followBad(d), sw: d.user ? connSw(v.path, v.name, d) : '' }];
const followState = (v, d) => !d.user ? ''
  : html`<p>${d.off ? tr(d.locked ? 'Paused: switched off in Privacy. Listens from this time come in later.' : 'Paused. Listens from this time come in later.') : !d.status ? tr('Fetching listens…')
    : d.status.error ? tr(d.status.error) : tr('Checked {when} · {n} new', { when: ago(d.status.at), n: fmtNum(d.status.added) })}${d.off ? '' : ` · ${tr('checks every 2 minutes')}`}</p>`;
const keyField = (d) => html`<input class="field" name="apiKey" type="password" ${d.hasKey || d.serverKey ? '' : 'required'} maxlength="32" autocomplete="off" spellcheck="false" aria-label="${tr('Last.fm API key')}"
  placeholder="${d.hasKey ? tr('Key saved; leave empty to keep it') : d.serverKey ? tr('Optional: the server has a key') : tr('Last.fm API key')}">`;
const followFrom = (d) => { if (!d.history || !(d.from > 0)) return ['', '00:00']; const t = new Date(d.from * 1000); return [ymd(t), t.toTimeString().slice(0, 5)]; }; // the day and time chosen when connecting
const followCard = (v, d) => card(v.card, v.name, d.user ? '' : v.intro, d.failed ? bad(v.name, d.failed) : html`
      ${connBody(v.id, d, d.user, followState(v, d), html`<form id="${v.id}f"><div class="sfields"><input class="field" name="user" value="${d.user || ''}" placeholder="${v.user()}" required maxlength="64" aria-label="${v.user()}" autocomplete="off" autocapitalize="off" spellcheck="false">${v.key ? keyField(d) : ''}</div>
        ${srow('Also fetch earlier listens', html`<button type="button" role="switch" class="tgl" id="${v.id}hist" aria-checked="${String(Boolean(d.history))}" aria-label="${tr('Also fetch earlier listens')}"><i></i></button>`, v.hist)}
        <div class="sfrom" id="${v.id}from" ${d.history ? '' : 'hidden'}>${srow('From', html`<div class="inline"><button class="btn ghost sq" type="button" id="${v.id}clr" aria-label="${tr('Everything')}" hidden>${ic('close')}</button><div class="menu" id="${v.id}cal"><button class="btn ghost" type="button" aria-haspopup="dialog" aria-expanded="false"><span>${tr('Everything')}</span>${ic('down')}</button><div class="pop cal" role="dialog" aria-label="${tr('Fetch listens from')}" hidden></div></div></div>`)}
          <div id="${v.id}at" hidden>${srow('Time', html`<div class="menu" id="${v.id}clk"><input type="hidden" name="at" value="${followFrom(d)[1]}"><button class="btn ghost" type="button" aria-haspopup="dialog" aria-expanded="false"><span></span>${ic('down')}</button><div class="pop clk" role="dialog" aria-label="${tr('Fetch listens from')}: ${tr('Time')}" hidden></div></div>`)}</div></div>
        <p class="note">${v.note()}</p>
        <div class="inline"><button class="btn" type="submit" ${d.user && d.off ? 'disabled' : ''}>${ic('plug')}${tr(d.user ? 'Reconnect' : 'Connect')}</button>${d.user ? html`<button class="btn ghost" type="button" id="${v.id}off">${tr('Disconnect')}</button>` : ''}</div></form>`)}${v.key && d.user ? html`${srow('Suggest new music', html`<button type="button" role="switch" class="tgl" id="${v.id}new" aria-checked="${String(Boolean(d.new))}" aria-label="${tr('Suggest new music')}"><i></i></button>`, 'Shows artists and albums on For you that you do not know yet. Last.fm gets the names of the artists you play most.')}${srow('Look up similar artists', html`<button type="button" role="switch" class="tgl" id="${v.id}similar" aria-checked="${String(Boolean(d.similar))}" aria-label="${tr('Look up similar artists')}"><i></i></button>`, 'Shows them at the bottom of an artist page. Sends the names of your artists to Last.fm and Deezer, one a second.')}` : ''}`, ...followHead(v, d));
/** An AI service for new music on For you: the address of any service with the chat completions API of OpenAI. */
// Ready-made AI services: only a key to fill in. The first one is chosen when nothing is connected.
const AI_READY = [
  { id: 'openrouter', name: 'OpenRouter', url: 'https://openrouter.ai/api/v1', model: '~openai/gpt-luna-latest', keys: 'https://openrouter.ai/settings/keys' },
  { id: 'gemini', name: 'Google Gemini', url: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-flash-latest', keys: 'https://aistudio.google.com/apikey' },
];
const aiId = (d) => (d.url ? AI_READY.find((a) => a.url === d.url)?.id || 'custom' : AI_READY[0].id);
const aiFields = (id, d) => {
  const a = AI_READY.find((x) => x.id === id), saved = id === aiId(d) && d.url; // a saved key stays with its own address
  return html`<div class="sfields">${a ? html`<input type="hidden" name="url" value="${a.url}">` : html`<input class="field" name="url" type="url" value="${saved ? d.url : ''}" placeholder="https://api.openai.com/v1" required maxlength="500" list="aiurls" aria-label="${tr('Address of the service')}" autocomplete="off" spellcheck="false">
        <datalist id="aiurls"><option value="https://api.openai.com/v1">OpenAI</option><option value="https://api.anthropic.com/v1">Claude</option></datalist>`}
        <input class="field" name="key" type="password" maxlength="500" ${raw(a && !(saved && d.hasKey) ? 'required' : '')} placeholder="${tr(saved && d.hasKey ? 'Key saved; leave empty to keep it' : 'API key')}" aria-label="${tr('API key')}" autocomplete="off" spellcheck="false">
        <input class="field" name="model" value="${saved ? d.model : a?.model || ''}" placeholder="${tr('Model')}" required maxlength="200" aria-label="${tr('Model')}" autocomplete="off" autocapitalize="off" spellcheck="false"></div>
        <p class="note">${a ? html`<a href="${a.keys}" target="_blank" rel="noopener">${tr('Get a key from {service}', { service: a.name })}</a>. ${tr('The key stays on your server and is never sent back to the browser.')}` : tr('A service at home, such as Ollama, works too and needs no key. Leave the key empty then.')}</p>`;
};
const aiCard = (d) => card('ai-card', 'AI suggestions', 'New music on the page For you, from an AI service of your choice with your own key. It is asked only when you press the button there, and gets the names of your most played artists.', d.failed ? bad('AI suggestions', d.failed) : html`
      <form id="aif">${seg([...AI_READY.map((x) => [x.id, x.name]), ['custom', tr('Other service')]], aiId(d), { attr: 'data-ai', label: tr('AI service') })}
        <div id="aifields">${aiFields(aiId(d), d)}</div>
        <div class="inline"><button class="btn" type="submit">${ic('plug')}${tr('Save')}</button>${d.url ? html`<button class="btn ghost" type="button" id="aioff">${tr('Disconnect')}</button>` : ''}</div></form>`,
  d.failed ? 'Not working' : !d.url ? 'Not connected' : d.off ? 'Paused' : 'Connected', { note: d.url ? (d.off ? tr('Switched off in Privacy') : d.model) : tr('Suggests new music, with your own key') });
// shortcut: username and password still work in 0.6.0; remove them, this notice and the password code in navidrome.go in 0.6.1
const PW_GOES = 'Username and password stop working in Playtrail 0.6.1, because Playtrail moves to API keys, which are safer. Create a key in Navidrome under Players & API keys.';
const ndHead = (nd) => [nd.failed ? 'Not working' : !nd.on && !nd.env ? 'Not connected' : nd.off ? 'Paused' : nd.env ? 'Set on the server' : 'Connected',
  { ...(nd.on && !nd.env && !nd.usesKey ? { note: tr('Needs an API key before Playtrail 0.6.1'), alarm: true }
    : { note: nd.failed || (!nd.on && !nd.env) ? tr('Shows which app is playing') : nd.off ? tr('Paused') : nd.env ? tr('Set on the server') : tr('Connected as {user}', { user: nd.user }), alarm: Boolean(nd.failed) }),
  sw: nd.on || nd.env ? connSw('navidrome', 'Navidrome', nd) : '' }];
const ndState = (nd) => html`<p>${nd.off ? tr('Paused. What Navidrome sends itself with an API key still comes in.') : nd.env ? tr('Shows which app is playing. Set through the server\'s environment variables.') : tr('Shows which app is playing, from {url}.', { url: nd.url })}</p>${nd.on && !nd.env && !nd.usesKey ? html`<p>${tr(PW_GOES)}</p>` : ''}`;

/** Goes off when you leave the page, so a drop zone does not keep its card in memory. */
const leaves = () => { const c = new AbortController(); addViewObs({ disconnect: () => c.abort() }); return c.signal; };

/** Turns simple GitHub release notes (headings, bullets, code blocks, links, **bold**, `code`) into escaped HTML. */
function releaseNotes(md) {
  const inline = (s) => {
    const out = []; let i = 0;
    for (const m of s.matchAll(/\*\*([^*\n]+)\*\*|`([^`\n]+)`|\[([^\]\n]+)\]\((https:\/\/[^)\s]+)\)/g)) { // another kind of link stays text
      if (m.index > i) out.push(html`${s.slice(i, m.index)}`);
      out.push(m[1] ? html`<b>${inline(m[1])}</b>` : m[2] ? html`<code>${m[2]}</code>` : html`<a href="${m[4]}" target="_blank" rel="noopener">${m[3]}</a>`);
      i = m.index + m[0].length;
    }
    if (i < s.length) out.push(html`${s.slice(i)}`);
    return out;
  };
  const blocks = []; let items = [], code = null;
  const flush = () => { if (items.length) { blocks.push(html`<ul>${items}</ul>`); items = []; } };
  const endCode = () => { blocks.push(html`<pre><code>${code.join('\n')}</code></pre>`); code = null; };
  for (const rawLine of String(md || '').replace(/\r/g, '').split('\n')) {
    const line = rawLine.trim();
    if (line.startsWith('```')) { flush(); if (code) endCode(); else code = []; continue; }
    if (code) { code.push(rawLine); continue; }
    if (!line || /^full changelog:/i.test(line) || /^!\[[^\]]*\]\([^)]*\)$/.test(line)) { flush(); continue; } // a picture is only for GitHub
    if (/^#{1,4}\s+/.test(line)) { flush(); blocks.push(html`<h5>${inline(line.replace(/^#{1,4}\s+/, ''))}</h5>`); continue; }
    if (/^[-*•]\s+/.test(line)) { items.push(html`<li>${inline(line.replace(/^[-*•]\s+/, ''))}</li>`); continue; }
    flush(); blocks.push(html`<p>${inline(line)}</p>`);
  }
  if (code) endCode();
  flush();
  return blocks;
}

const pickText = (i) => (i.albums + i.artists ? tr('View {n} missing', { n: fmtNum(i.albums + i.artists) }) : tr('Replace pictures'));
const showImages = (i) => { const p = $('#imgstate'); if (p) { p.textContent = imgText(i); $('#imgpick span').textContent = pickText(i); } };
const imgText = (i) => i.albums + i.artists === 0
  ? tr(i.any === false ? 'There are no albums or artists in your library yet.' : 'All albums and artists have a picture.')
  : tr('Without a picture: {a} and {b}.', { a: plural(i.albums, 'album', 'albums'), b: plural(i.artists, 'artist', 'artists') });
