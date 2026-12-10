// Offline shell + image cache. API calls are never cached (they hold private data).
const SHELL = 'playtrail-shell-v22', IMG = 'playtrail-img-v1', IMG_MAX = 600; // pictures are cached for good, so keep the newest ones only
const FILES = ['/', '/app.css', '/app.js', '/lib.js', '/palette.js', '/ctxmenu.js', '/settings.js', '/dupes.js', '/users.js', '/edit.js', '/spring.js', '/seg.js', '/apps.js', '/logos.js', '/logos/spotify.svg', '/logos/tidal.svg', '/logos/apple-music.svg', '/logos/deezer.svg', '/logos/youtube.svg', '/logos/youtube-music.svg', '/logos/soundcloud.svg', '/logos/bandcamp.svg', '/logos/lastfm.svg', '/logos/navidrome.png', '/logos/listenbrainz.svg', '/theme.js', '/boot.js', '/themes.css', '/color.js', '/wrapped.js', '/wrapcard.js', '/wrapped.css', '/i18n.js', '/nl.js', '/bricolage.woff2', '/icons/icon.svg', '/icons/mark.svg', '/icons/favicon.svg', '/icons/logo-light.svg', '/icons/logo-dark.svg'];
let trimming = Promise.resolve();
async function trim(c) { // oldest entries first (keys come in insertion order)
  const keys = await c.keys();
  await Promise.all(keys.slice(0, Math.max(0, keys.length - IMG_MAX)).map((k) => c.delete(k)));
}
self.addEventListener('install', (e) => e.waitUntil(caches.open(SHELL).then((c) => c.addAll(FILES)).then(() => self.skipWaiting())));
self.addEventListener('activate', (e) => e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => ![SHELL, IMG].includes(k)).map((k) => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener('fetch', (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== 'GET' || u.origin !== location.origin || u.pathname.startsWith('/api/') || u.pathname.startsWith('/apis/') || u.pathname.startsWith('/1/') || u.pathname === '/healthz') return;
  if (u.pathname.startsWith('/img/')) {
    e.respondWith(caches.open(IMG).then(async (c) => (await c.match(e.request)) || fetch(e.request).then(async (r) => {
      if (r.ok) { await c.put(e.request, r.clone()); trimming = trimming.then(() => trim(c)).catch(() => {}); } // one cleanup at a time
      return r;
    }).catch(() => Response.error()))); // offline and not cached: a normal failed picture, no unhandled rejection
    return;
  }
  // shell: network first so updates show up immediately, cache as the offline fallback
  e.respondWith(fetch(e.request).then(async (r) => {
    if (r.ok) { const c = await caches.open(SHELL); await c.put(e.request.mode === 'navigate' ? '/' : e.request, r.clone()); }
    return r;
  }).catch(async () => (await caches.match(e.request.mode === 'navigate' ? '/' : e.request)) || Response.error()));
});
