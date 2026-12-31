// Settings → Users: the main user adds and removes the others.
import { html, api, toast, confirmModal, fmtDate } from './lib.js';
import { tr, LOC } from './i18n.js';

const $ = (s) => document.querySelector(s);

const row = (n, secured) => html`<div class="row static"><div class="meta"><div class="t">${n}</div>${secured ? html`<div class="s">${tr('Two-step login is on')} · <button class="tbtn" type="button" data-tfa="${n}">${tr('Switch off')}</button></div>` : ''}</div><button class="btn ghost" type="button" data-pw="${n}">${tr('New password')}</button><button class="btn danger" type="button" data-rm="${n}">${tr('Remove')}</button></div>`;

const size = (b) => (b / 1e6).toLocaleString(LOC, { maximumFractionDigits: b < 1e7 ? 1 : 0 }) + ' MB';
const goneRow = (u) => html`<div class="row static"><div class="meta"><div class="t">${u.name}</div><div class="s">${tr('Removed on {date}', { date: fmtDate(u.at) })} · ${size(u.size)}</div></div><button class="btn danger" type="button" data-gone="${u.id}" data-name="${u.name}">${tr('Delete for good')}</button></div>`;

export const usersCard = (r, card, bad) => card('users-card', 'Users', 'Everyone has their own history, settings and API keys. Others cannot see yours.', r.failed ? bad('Users', r.failed) : html`
  <div class="list" id="users">${r.users.length ? r.users.map((n) => row(n, r.twofactor?.includes(n))) : html`<div class="empty">${tr('Just you, so far.')}</div>`}</div>
  <form class="inline" id="newuser" style="margin-top:14px"><input class="field" name="user" placeholder="${tr('Name')}" required maxlength="32" pattern="[A-Za-z0-9][A-Za-z0-9_\\-]*" title="${tr('Letters, digits, - or _')}" aria-label="${tr('Name of the user')}" autocomplete="off" autocapitalize="off" spellcheck="false">
    <input class="field" name="password" type="password" placeholder="${tr('Password')}" required minlength="8" aria-label="${tr('Password for the user')}" autocomplete="new-password"><button class="btn" type="submit">${tr('Add user')}</button><button class="btn ghost" type="button" data-cancel hidden>${tr('Cancel')}</button></form>
  ${r.removed?.length ? html`<div class="sub"><h4>${tr('Data of removed users')}</h4><p>${tr('Still on the server, in a folder of its own.')}</p><div class="list" id="gone">${r.removed.map(goneRow)}</div></div>` : ''}`);

export function wireUsers(act, refresh) {
  const form = $('#newuser');
  if (!form) return;
  const btn = form.querySelector('button'), cancel = form.querySelector('[data-cancel]');
  cancel.addEventListener('click', () => { form.reset(); form.user.readOnly = false; btn.textContent = tr('Add user'); cancel.hidden = true; });
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const name = form.user.value.trim(), password = form.password.value, change = form.user.readOnly;
    act(btn, async () => {
      if (change) await api(`users/${name}/password`, { method: 'POST', body: { password } });
      else await api('users', { method: 'POST', body: { name, password } });
    }, tr(change ? 'Password changed' : 'User added')).then((ok) => { if (ok) refresh(); }); // the button says it first, then the list updates
  });
  $('#gone')?.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-gone]');
    if (b && await confirmModal(tr('Delete everything of "{name}"? Listens, pictures and settings are gone for good. This can\'t be undone.', { name: b.dataset.name }), { okLabel: tr('Delete for good'), danger: true })) {
      act(b, async () => { await api('users/removed/' + b.dataset.gone, { method: 'DELETE' }); toast(tr('Deleted')); refresh(); });
    }
  });
  $('#users').addEventListener('click', async (e) => {
    const pw = e.target.closest('[data-pw]'), rm = e.target.closest('[data-rm]'), tfa = e.target.closest('[data-tfa]');
    if (tfa) { // lost their phone and recovery codes
      if (await confirmModal(tr('Switch off two-step login for "{name}"? They can then log in with only their password.', { name: tfa.dataset.tfa }), { okLabel: tr('Switch off'), danger: true })) act(tfa, async () => { await api('2fa/' + tfa.dataset.tfa, { method: 'DELETE' }); toast(tr('Two-step login is off')); refresh(); });
      return;
    }
    if (pw) { // the form below now sets a new password for this user
      form.user.value = pw.dataset.pw; form.user.readOnly = true; btn.textContent = tr('Set password'); cancel.hidden = false; form.password.value = ''; form.password.focus();
    } else if (rm) {
      const sure = await confirmModal(tr('Remove "{name}"? They can no longer log in. Their data stays on the server, in a folder of its own, unless you delete it as well.', { name: rm.dataset.rm }), { okLabel: tr('Remove'), danger: true, check: tr('Also delete all their data for good') });
      if (sure) act(rm, async () => { await api('users/' + rm.dataset.rm + (sure.checked ? '?data=erase' : ''), { method: 'DELETE' }); toast(tr(sure.checked ? 'User and data deleted' : 'User removed')); refresh(); });
    }
  });
}
