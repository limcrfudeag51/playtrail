// Settings → Account: two-step login, single sign-on and the devices that are logged in.
import { html, api, ago, fmtDate, toast, morph, plural, confirmModal } from './lib.js';
import { tr } from './i18n.js';
import { ic, foldSays } from './ui.js';

const $ = (s) => document.querySelector(s);

/* ---------- two-step login ---------- */
const pwField = (me, ph = 'Your password') => html`<input type="text" name="username" value="${me.username || ''}" autocomplete="username" hidden><input class="field" name="password" type="password" placeholder="${tr(ph)}" required aria-label="${tr(ph)}" autocomplete="current-password">`;

export function twoStepCard(t, me, card, bad) {
  const few = t.on && t.codes < 3;
  return card('tfa-card', 'Two-step login', t.on ? '' : 'After your password you also enter a code from an app on your phone, such as Aegis, 2FAS or Apple Passwords. Someone who knows your password still cannot get in.', t.failed ? bad('Two-step login', t.failed) : t.on ? html`
      <p>${tr('You have {n} left, for when you lose your phone.', { n: plural(t.codes, 'recovery code', 'recovery codes') })}</p>
      <form id="tfaon"><div class="sfields">${pwField(me)}<input class="field" name="code" placeholder="${tr('Code from the app, or a recovery code')}" required maxlength="16" aria-label="${tr('Code from the app, or a recovery code')}" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false"></div>
        <div class="inline"><button class="btn ghost" type="submit" value="codes">${ic('refresh')}${tr('New recovery codes')}</button><button class="btn ghost danger-t" type="submit" value="off">${tr('Switch off')}</button></div></form>
      <div id="tfaout" aria-live="polite"></div>` : html`
      <form id="tfaset"><div class="inline">${pwField(me)}<button class="btn" type="submit">${ic('lock')}${tr('Set up')}</button></div></form>
      <div id="tfaout" aria-live="polite"></div>`, t.failed ? 'Not working' : t.on ? 'On' : 'Off', { note: few ? tr('Make new recovery codes') : tr('A code from your phone besides your password'), alarm: Boolean(t.failed || few) });
}

const groups = (s) => s.replace(/(.{4})(?=.)/g, '$1 ');
const setupStep = (s) => html`<div class="tfa">${s.qr ? html`<svg class="qr" viewBox="-3 -3 ${s.size + 6} ${s.size + 6}" role="img" aria-label="${tr('QR code for your authenticator app')}" shape-rendering="crispEdges"><path d="${s.qr}"/></svg>` : ''}
    <div><p><b>1.</b> ${tr('Scan this code with your authenticator app.')}</p>
      <p class="muted">${tr('On this phone?')} <a href="${s.link}">${tr('Open the app')}</a>. ${tr('Or type this key into it:')}</p>
      <div class="keyrow"><span class="code" id="tfakey">${groups(s.secret)}</span></div></div></div>
  <form id="tfacode"><p><b>2.</b> ${tr('Enter the 6 digits the app shows now.')}</p>
    <div class="inline"><input class="field" name="code" inputmode="numeric" pattern="[0-9 ]{6,7}" maxlength="7" placeholder="123456" required aria-label="${tr('Code from the app')}" autocomplete="one-time-code"><button class="btn" type="submit">${tr('Switch on')}</button></div></form>`;

// start: two-step login goes on with the last button and not before, so nobody has it on without having seen the codes
const codesStep = (codes, start) => html`<div class="newkey"><p>${tr('Save these recovery codes now, they are shown only once. Each works one time, when you do not have your phone.')}</p>
    <ul class="rcodes">${codes.map((c) => html`<li>${c}</li>`)}</ul>
    <div class="inline"><button class="btn ghost" type="button" data-codes="copy">${ic('copy')}${tr('Copy')}</button><button class="btn ghost" type="button" data-codes="file">${ic('download')}${tr('Download')}</button><button class="btn" type="button" data-codes="${start ? 'start' : 'done'}">${tr(start ? 'I saved them, switch on' : 'I saved them')}</button></div></div>`;

/* ---------- single sign-on ---------- */
// Not in the Android app: it opens other addresses in the browser of the phone, and a login there does not reach the app.
export function ssoCard(s, me, twoStep, card, bad) {
  if (window.PlaytrailAndroid || !(s.failed || s.name)) return '';
  const vars = { name: s.name }, title = s.failed ? 'Single sign-on' : s.name;
  return card('sso-card', title, s.failed ? '' : s.linked ? (s.label ? html`${tr('Linked with')} <b>${s.label}</b>.` : 'Linked.') : tr('Link your account once, then you no longer need your password here. From then on {name} decides how you prove who you are. Your password keeps working.', vars),
    s.failed ? bad('Single sign-on', s.failed) : s.linked ? html`<div class="inline"><button class="btn ghost danger-t" type="button" id="ssooff">${tr('Unlink')}</button></div>` : html`
      <form id="ssoon"><div class="sfields">${pwField(me)}${twoStep.on ? html`<input class="field" name="code" placeholder="${tr('Code from the app, or a recovery code')}" required maxlength="16" aria-label="${tr('Code from the app, or a recovery code')}" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false">` : ''}</div>
        <div class="inline"><button class="btn" type="submit">${ic('link')}${tr('Link')}</button></div></form>`,
    s.failed ? 'Not working' : s.linked ? 'Linked' : 'Not linked', { note: tr('Log in without your password'), alarm: Boolean(s.failed) });
}

/* ---------- devices ---------- */
const device = (d) => (d.browser && d.system ? tr('{browser} on {system}', d) : d.browser || d.system || tr('Unknown device'));
const deviceRow = (d) => html`<div class="row static"><div class="meta"><div class="t">${device(d)}</div><div class="s">${d.this ? tr('This device') : d.seen ? `${tr('last used')} ${ago(d.seen)}` : tr('not used since the update')}${d.created ? ` · ${tr('logged in on {date}', { date: fmtDate(d.created) })}` : ''}</div></div>${d.this ? '' : html`<button class="btn danger" type="button" data-end="${d.id}">${tr('Log out')}</button>`}</div>`;
const FEW = 5;
let allDevs = false; // a long list starts short
const deviceList = (list) => html`<div class="list">${(allDevs || list.length <= FEW + 1 ? list : list.slice(0, FEW)).map(deviceRow)}</div>${list.length > 2 ? html`<div class="inline">${!allDevs && list.length > FEW + 1 ? html`<button class="btn ghost" type="button" id="alldevs">${tr('Show all {n}', { n: list.length })}</button>` : ''}<button class="btn ghost danger-t" type="button" id="endall">${ic('logout')}${tr('Log out everywhere else')}</button></div>` : ''}`;

export const devicesCard = (list, card, bad) => card('dev-card', 'Logged-in devices', 'Only the browser and system are kept, no address. A login ends by itself after 30 days.',
  list.failed ? bad('Logged-in devices', list.failed) : html`<div id="devs">${deviceList(list)}</div>`, list.failed ? 'Not working' : plural(list.length, 'device', 'devices'),
  { note: tr('Where you are logged in'), alarm: Boolean(list.failed) });

/** Asks for your password in a window; '' when you cancel. */
const askPassword = (msg, name, okLabel) => confirmModal(msg, { okLabel, body: html`<form class="confirm-pw">${pwField({ username: name })}<button type="submit" hidden></button></form>`,
  read: (dlg) => dlg.querySelector('[name=password]').value,
  wire: (dlg) => {
    const ok = dlg.querySelector('[value="ok"]'), field = dlg.querySelector('[name=password]');
    ok.disabled = true;
    field.addEventListener('input', () => { ok.disabled = !field.value; });
    dlg.querySelector('form').addEventListener('submit', (e) => { e.preventDefault(); ok.click(); }); // Enter
    setTimeout(() => field.focus()); // after the window put it on its button
  } });

export function wireAccount(act, refresh, name) {
  allDevs = false;
  const out = $('#tfaout');
  let codes = [];
  $('#ssoon')?.addEventListener('submit', (e) => {
    e.preventDefault(); const f = e.target;
    act(f.querySelector('button'), async () => location.assign((await api('oidc/link', { method: 'POST', body: { password: f.password.value, code: f.code?.value || '' } })).url));
  });
  $('#ssooff')?.addEventListener('click', (e) => act(e.currentTarget, async () => { await api('oidc/link', { method: 'DELETE' }); toast(tr('Unlinked')); refresh(); }));
  const showCodes = (list, start) => { codes = list; $('#tfaon')?.setAttribute('hidden', ''); out.innerHTML = codesStep(list, start).__raw; out.querySelector('[data-codes]').focus({ preventScroll: true }); };
  $('#tfaset')?.addEventListener('submit', (e) => {
    e.preventDefault(); const f = e.target;
    act(f.querySelector('button'), async () => {
      const s = await api('2fa/setup', { method: 'POST', body: { password: f.password.value } });
      f.reset(); f.hidden = true; out.innerHTML = setupStep(s).__raw; $('#tfacode input').focus({ preventScroll: true });
    });
  });
  out?.addEventListener('submit', (e) => {
    e.preventDefault(); const f = e.target;
    act(f.querySelector('button'), async () => {
      try { showCodes((await api('2fa/prove', { method: 'POST', body: { code: f.code.value } })).codes, true); }
      catch (err) { f.code.select(); throw err; }
    });
  });
  out?.addEventListener('click', async (e) => {
    const what = e.target.closest('[data-codes]')?.dataset.codes, text = 'Playtrail, ' + location.host + (name ? ', ' + name : '') + '\n\n' + codes.join('\n') + '\n';
    if (what === 'done') refresh();
    else if (what === 'start') act(e.target.closest('button'), async () => { await api('2fa/on', { method: 'POST' }); toast(tr('Two-step login is on')); refresh(); });
    else if (what === 'copy') {
      try { await morph(e.target.closest('button'), () => navigator.clipboard.writeText(text), tr('Copied')); }
      catch { // no clipboard access (plain http): select them so they can be copied by hand
        const sel = getSelection(), r = document.createRange(); r.selectNodeContents(out.querySelector('.rcodes')); sel.removeAllRanges(); sel.addRange(r);
        toast(tr('Copying does not work here; the codes are selected, copy them yourself'));
      }
    } else if (what === 'file') {
      const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(new Blob([text], { type: 'text/plain' })), download: 'playtrail-recovery-codes.txt' });
      a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    }
  });
  $('#tfaon')?.addEventListener('submit', (e) => {
    e.preventDefault(); const f = e.target, btn = e.submitter || f.querySelector('button'), body = { password: f.password.value, code: f.code.value };
    act(btn, async () => {
      if (btn.value === 'off') { await api('2fa/off', { method: 'POST', body }); toast(tr('Two-step login is off')); refresh(); }
      else { showCodes((await api('2fa/codes', { method: 'POST', body })).codes); f.reset(); }
    });
  });
  const reload = async () => { const list = await api('sessions'); $('#devs').innerHTML = deviceList(list).__raw; foldSays($('#dev-card'), null, plural(list.length, 'device', 'devices')); };
  $('#devs')?.addEventListener('click', (e) => {
    if (e.target.closest('#alldevs')) { allDevs = true; reload().then(() => $('#devs').querySelectorAll('[data-end]')[FEW - 1]?.focus({ preventScroll: true })).catch((err) => toast(err.message)); return; }
    const b = e.target.closest('[data-end],#endall'); if (!b) return;
    const label = b.dataset.end ? tr('Log out') : tr('Log out everywhere else');
    askPassword(b.dataset.end ? tr('Enter your password to log out this device.') : tr('Enter your password to log out all other devices.'), name, label).then((password) => {
      if (password) act(b, async () => { await api(b.dataset.end ? 'sessions/' + b.dataset.end : 'sessions', { method: 'DELETE', body: { password } }); await reload(); toast(tr('Logged out there')); });
    });
  });
}
