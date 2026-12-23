// Settings → This phone: the app's own settings, added to the Settings page of whichever Playtrail server
// the app opens, so the server needs no change. Uses the page's own classes; the page's menu shows and hides it.
(() => {
  const A = window.PlaytrailAndroid;
  // no <html> yet: the page is still loading again (first start in Dutch or French); the app runs this once more when it is done
  if (window.__ptPhone || !A || !document.documentElement) return;
  window.__ptPhone = true;
  // MainActivity saves downloads from here; a minute longer than the page keeps them, a big backup needs that
  const blobs = window.__ptBlobs = new Map(), make = URL.createObjectURL, free = URL.revokeObjectURL;
  URL.createObjectURL = (b) => { const u = make.call(URL, b); if (b instanceof Blob) blobs.set(u, b); return u; };
  URL.revokeObjectURL = (u) => { free.call(URL, u); setTimeout(() => blobs.delete(u), 60000); };
  const lang = (localStorage.getItem('playtrail-lang') || document.documentElement.lang || '').slice(0, 2);
  const NL = {
    'This phone': 'Deze telefoon', 'On': 'Aan', 'Off': 'Uit', 'Follow your music': 'Meeluisteren', 'Turn on': 'Aanzetten', 'Turn off': 'Uitzetten',
    'Playtrail sees which song plays through the media notification of Spotify and other apps.': 'Playtrail ziet welk nummer speelt via de mediamelding van Spotify en andere apps.',
    'Battery optimisation': 'Batterijbeheer',
    'Otherwise Android may stop following your music when you do not open the app for a few days.': 'Anders kan Android het meeluisteren stilleggen als je de app een paar dagen niet opent.',
    'Home network': 'Thuisnetwerk', 'Other devices on your Wi-Fi open': 'Andere apparaten op je wifi openen',
    'Let other devices on your Wi-Fi open Playtrail on this phone. Only turn this on at home.': 'Laat andere apparaten op je wifi Playtrail op deze telefoon openen. Zet dit alleen thuis aan.',
    'Apps that count': 'Deze apps tellen mee', 'What you play in these apps is added to your history.': 'Wat je in deze apps afspeelt, komt in je geschiedenis.',
    'Server': 'Server', 'Playtrail runs on this phone.': 'Playtrail draait op deze telefoon.', 'This phone sends to your own server.': 'Deze telefoon stuurt naar je eigen server.',
    'System colours': 'Systeemkleuren', 'Follow the colours of your phone. Off: the colours and themes of Playtrail.': 'Volg de kleuren van je telefoon. Uit: de kleuren en thema’s van Playtrail.',
    'Change server': 'Server wijzigen', 'Saved': 'Opgeslagen', 'Playtrail restarts…': 'Playtrail start opnieuw…',
  };
  const FR = {
    'This phone': 'Ce téléphone', 'On': 'Activé', 'Off': 'Désactivé', 'Follow your music': 'Suivre ta musique', 'Turn on': 'Activer', 'Turn off': 'Désactiver',
    'Playtrail sees which song plays through the media notification of Spotify and other apps.': 'Playtrail voit le titre en cours grâce à la notification multimédia de Spotify et des autres apps.',
    'Battery optimisation': 'Optimisation de la batterie',
    'Otherwise Android may stop following your music when you do not open the app for a few days.': 'Sinon, Android peut arrêter de suivre ta musique si tu n’ouvres pas l’app pendant quelques jours.',
    'Home network': 'Réseau domestique', 'Other devices on your Wi-Fi open': 'Sur les autres appareils de ton Wi-Fi, ouvre',
    'Let other devices on your Wi-Fi open Playtrail on this phone. Only turn this on at home.': 'Permet aux autres appareils de ton Wi-Fi d’ouvrir Playtrail sur ce téléphone. À activer uniquement chez toi.',
    'Apps that count': 'Apps prises en compte', 'What you play in these apps is added to your history.': 'Ce que tu écoutes dans ces apps est ajouté à ton historique.',
    'Server': 'Serveur', 'Playtrail runs on this phone.': 'Playtrail fonctionne sur ce téléphone.', 'This phone sends to your own server.': 'Ce téléphone envoie tes écoutes à ton propre serveur.',
    'System colours': 'Couleurs du système', 'Follow the colours of your phone. Off: the colours and themes of Playtrail.': 'Suit les couleurs de ton téléphone. Désactivé : les couleurs et les thèmes de Playtrail.',
    'Change server': 'Changer de serveur', 'Saved': 'Enregistré', 'Playtrail restarts…': 'Playtrail redémarre…',
  };
  const DICT = { nl: NL, fr: FR }[lang] || {};
  const t = (s) => DICT[s] || s;
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
  const ic = (d) => `<svg class="i" aria-hidden="true" viewBox="0 0 24 24">${d}</svg>`;
  const IC = {
    phone: '<rect x="6.5" y="2.5" width="11" height="19" rx="2.5"/><path d="M10.5 18.5h3"/>',
    plug: '<path d="M9 3v5M15 3v5M6.5 8h11v3a5.5 5.5 0 0 1-11 0zM12 16.5V21"/>',
    down: '<path d="m6 9.5 6 6 6-6"/>', next: '<path d="m9.5 5.5 6.5 6.5-6.5 6.5"/>',
  };
  const srow = (title, control, note, beta) => `<div class="srow"><div><h4>${esc(title)}${beta ? '<span class="badge">Beta</span>' : ''}</h4>${note ? `<p>${esc(note)}</p>` : ''}</div>${control}</div>`;
  const tgl = (on, label, attr) => `<button type="button" role="switch" class="tgl" ${attr} aria-checked="${on}" aria-label="${esc(label)}"><i></i></button>`;
  const state = () => { try { return JSON.parse(A.phone()); } catch { return null; } };

  const inner = (p, list) => {
    const title = `<span class="cic">${ic(IC.phone)}</span>${esc(t('This phone'))}`;
    return `<div class="chead"><h3 id="phone-card-h">${list ? `<button type="button" class="sx" data-go="phone" aria-expanded="false">${title}${ic(IC.down)}</button>` : title}</h3><span class="badge">${t(p.listening ? 'On' : 'Off')}</span></div>
      <p${p.error ? ' class="danger-t"' : ''}>${esc(p.status || '')}</p>
      ${srow(t('Follow your music'), p.listening ? `<span class="muted">${t('On')}</span>` : `<button class="btn" type="button" data-ph="notif">${ic(IC.plug)}${t('Turn on')}</button>`, t('Playtrail sees which song plays through the media notification of Spotify and other apps.'))}
      ${p.battery ? '' : srow(t('Battery optimisation'), `<button class="btn ghost" type="button" data-ph="battery">${t('Turn off')}</button>`, t('Otherwise Android may stop following your music when you do not open the app for a few days.'))}
      ${p.local ? srow(t('Home network'), tgl(p.lan, t('Home network'), 'data-ph="lan"'), p.lan && p.address ? `${t('Other devices on your Wi-Fi open')} http://${p.address}` : t('Let other devices on your Wi-Fi open Playtrail on this phone. Only turn this on at home.')) : ''}
      <div class="sub"><h4>${t('Apps that count')}</h4><p>${t('What you play in these apps is added to your history.')}</p></div>
      ${(p.apps || []).map((a) => srow(a.name, tgl(a.on, a.name, `data-ph="app" data-app="${esc(a.name)}"`))).join('')}
      <div class="sub"><h4>${t('Server')}</h4><p>${t(p.local ? 'Playtrail runs on this phone.' : 'This phone sends to your own server.')}</p><div class="inline" style="margin-top:12px"><button class="btn ghost" type="button" data-ph="menu">${t('Change server')}</button></div></div>`;
  };

  const toast = (msg) => { // the page's own toast is not reachable from here; a short line under the card does the same
    const el = document.createElement('p'); el.className = 'note'; el.setAttribute('role', 'status'); el.textContent = msg;
    document.querySelectorAll('#phone-card').forEach((c) => { c.querySelector('[role=status]')?.remove(); c.append(el.cloneNode(true)); });
    setTimeout(() => document.querySelectorAll('#phone-card [role=status]').forEach((x) => x.remove()), 2500);
  };
  const flip = (b) => { const on = b.getAttribute('aria-checked') !== 'true'; b.setAttribute('aria-checked', String(on)); return on; };
  const onClick = (e) => {
    const b = e.target.closest('[data-ph]'); if (!b) return;
    const what = b.dataset.ph;
    if (what === 'notif') A.connectMusic();
    else if (what === 'battery') A.askBattery();
    else if (what === 'menu') A.openMenu();
    else if (what === 'app') { A.setApp(b.dataset.app, flip(b)); toast(t('Saved')); }
    else if (what === 'system') { const on = flip(b); themes(on); A.setSystemColors(on); }
    else if (what === 'lan') { A.setLan(flip(b)); toast(t('Playtrail restarts…')); setTimeout(() => location.reload(), 4000); }
  };

  // Settings → Display: a theme changes nothing while the phone's colours are on
  const themes = (on) => document.querySelectorAll('.sset #pals').forEach((x) => { x.closest('.sub').hidden = on; });
  const rgb = (sel) => { const m = /^rgba?\((\d+), (\d+), (\d+)/.exec(getComputedStyle(document.querySelector(sel) || document.body).backgroundColor); return m && (m[1] << 16 | m[2] << 8 | m[3]); };
  const bars = () => { const top = rgb('.top'), bottom = rgb('.tabbar'); if (top != null && bottom != null) A.bars(top, bottom, document.documentElement.dataset.theme === 'dark'); };
  document.addEventListener('playtrail:scheme', bars);
  document.addEventListener('playtrail:phone', bars);
  bars();

  const add = (root) => {
    const grid = root.querySelector('#connect .sgrid');
    if (!grid || root.querySelector('#phone-card')) return; // not Settings, already there, or the server has its own
    const p = state(); if (!p) return;
    const list = root.classList.contains('l-list');
    const sec = document.createElement('section');
    sec.className = 'sec card'; sec.id = 'phone-card'; sec.dataset.s = 'phone'; sec.setAttribute('aria-labelledby', 'phone-card-h');
    sec.hidden = root.classList.contains('l-side') || !!root.querySelector('.sback'); // these show one part at a time; the menu opens this one
    sec.innerHTML = inner(p, list);
    sec.addEventListener('click', onClick);
    grid.prepend(sec);
    const look = root.querySelector('#pals')?.closest('.sub');
    if (look) {
      look.insertAdjacentHTML('beforebegin', srow(t('System colours'), tgl(p.system, t('System colours'), 'data-ph="system"'), t('Follow the colours of your phone. Off: the colours and themes of Playtrail.'), true));
      look.previousElementSibling.addEventListener('click', onClick);
      look.hidden = p.system;
    }
    root.querySelector('.snav [data-gl="connect"]')?.insertAdjacentHTML('afterend',
      `<button type="button" data-go="phone"><span class="cic">${ic(IC.phone)}</span><span>${esc(t('This phone'))}</span>${ic(IC.next)}</button>`);
  };
  const scan = () => document.querySelectorAll('.sset').forEach(add);
  new MutationObserver(scan).observe(document.documentElement, { childList: true, subtree: true });
  scan();
  // back from an Android screen (notification access, battery): show what changed there
  document.addEventListener('playtrail:phone', () => {
    const p = state(); if (!p) return;
    document.querySelectorAll('#phone-card').forEach((sec) => { sec.innerHTML = inner(p, !!sec.closest('.l-list')); });
  });
})();
