// Settings → App → Users: the main user adds and removes the others.
import { html, api, toast, confirmModal } from './lib.js';
import { tr } from './i18n.js';

const $ = (s) => document.querySelector(s);

const row = (n) => html`<div class="row static"><div class="meta"><div class="t">${n}</div></div><button class="btn ghost" type="button" data-pw="${n}">${tr('New password')}</button><button class="btn danger" type="button" data-rm="${n}">${tr('Remove')}</button></div>`;

export const usersCard = (r, card, bad) => card('users-card', 'Users', 'Everyone has their own history, settings and API keys. Others cannot see yours.', r.failed ? bad('Users', r.failed) : html`
  <div class="list" id="users">${r.users.length ? r.users.map(row) : html`<div class="empty">${tr('Just you, so far.')}</div>`}</div>
  <form class="inline" id="newuser" style="margin-top:14px"><input class="field" name="user" placeholder="${tr('Name')}" required maxlength="32" pattern="[A-Za-z0-9][A-Za-z0-9_\\-]*" title="${tr('Letters, digits, - or _')}" aria-label="${tr('Name of the user')}" autocomplete="off" autocapitalize="off" spellcheck="false">
    <input class="field" name="password" type="password" placeholder="${tr('Password')}" required minlength="8" aria-label="${tr('Password for the user')}" autocomplete="new-password"><button class="btn" type="submit">${tr('Add user')}</button><button class="btn ghost" type="button" data-cancel hidden>${tr('Cancel')}</button></form>`);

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
  $('#users').addEventListener('click', async (e) => {
    const pw = e.target.closest('[data-pw]'), rm = e.target.closest('[data-rm]');
    if (pw) { // the form below now sets a new password for this user
      form.user.value = pw.dataset.pw; form.user.readOnly = true; btn.textContent = tr('Set password'); cancel.hidden = false; form.password.value = ''; form.password.focus();
    } else if (rm && await confirmModal(tr('Remove "{name}"? They can no longer log in. Their data is kept in a separate folder on the server.', { name: rm.dataset.rm }), { okLabel: tr('Remove'), danger: true })) {
      act(rm, async () => { await api('users/' + rm.dataset.rm, { method: 'DELETE' }); toast(tr('User removed')); refresh(); });
    }
  });
}
