// App files + image cache. The server adds a fingerprint of all files to the name of the shell (server.go), so every new version is noticed.
// API calls are never cached (they hold private data).
const SHELL = 'playtrail-shell-v177', IMG = 'playtrail-img-v1', IMG_MAX = 600; // pictures are cached for good, so keep the newest ones only
const FILES = ['/', '/glass.css', '/app.css', '/overlays.css', '/settings.css', '/app.js', '/ui.js', '/library.js', '/loved.js', '/loved.css', '/heartsync.js', '/charts.css', '/homegrids.css', '/homegrids.js', '/homemove.js', '/homerows.js', '/gridrows.js', '/rankings.js', '/year.css', '/fontclassic.css', '/ambient.css', '/ambient.js', '/history.js', '/timepick.js', '/detail.js', '/year.js', '/lib.js', '/palette.js', '/ctxmenu.js', '/settings.js', '/dupes.js', '/splits.js', '/importing.js', '/users.js', '/privacy.js', '/account.js', '/edit.js', '/pictures.js', '/merge.js', '/drop.js', '/spring.js', '/crate.js', '/startup.js', '/seg.js', '/apps.js', '/logos.js', '/logos/amperfy.png', '/logos/apple-music.svg', '/logos/arpeggi.png', '/logos/bandcamp.svg', '/logos/deezer.svg', '/logos/feishin.png', '/logos/finamp.png', '/logos/foobar2000.png', '/logos/jellyfin.png', '/logos/kodi.png', '/logos/lastfm.svg', '/logos/listenbrainz.svg', '/logos/mopidy.png', '/logos/multi-scrobbler.png', '/logos/music-assistant.png', '/logos/narjo.png', '/logos/navidrome.png', '/logos/pano-scrobbler.png', '/logos/play-sub.png', '/logos/plex.png', '/logos/plexamp.png', '/logos/sonora.png', '/logos/soundcloud.svg', '/logos/spotify.svg', '/logos/substreamer.png', '/logos/supersonic.png', '/logos/symfonium.png', '/logos/tempus.png', '/logos/tidal.svg', '/logos/web-scrobbler.png', '/logos/youtube-music.svg', '/logos/youtube.svg', '/logos/mono/amperfy.png', '/logos/mono/apple-music.svg', '/logos/mono/arpeggi.png', '/logos/mono/bandcamp.png', '/logos/mono/deezer.svg', '/logos/mono/feishin.png', '/logos/mono/finamp.png', '/logos/mono/foobar2000.png', '/logos/mono/jellyfin.svg', '/logos/mono/kodi.png', '/logos/mono/lastfm.svg', '/logos/mono/listenbrainz.svg', '/logos/mono/mopidy.png', '/logos/mono/multi-scrobbler.png', '/logos/mono/music-assistant.png', '/logos/mono/narjo.png', '/logos/mono/navidrome.png', '/logos/mono/pano-scrobbler.png', '/logos/mono/play-sub.png', '/logos/mono/plex.svg', '/logos/mono/plexamp.png', '/logos/mono/sonora.svg', '/logos/mono/soundcloud.svg', '/logos/mono/spotify.svg', '/logos/mono/substreamer.png', '/logos/mono/supersonic.png', '/logos/mono/symfonium.png', '/logos/mono/tempus.png', '/logos/mono/tidal.svg', '/logos/mono/web-scrobbler.png', '/logos/mono/youtube-music.svg', '/logos/mono/youtube.png', '/theme.js', '/boot.js', '/themes.css', '/shelf.css', '/color.js', '/wrapped.js', '/wrapart.js', '/wrapmotion.js', '/wrapdeck.js', '/wrapcinema.js', '/wrapedition.js', '/wrapcard.js', '/wrapped.css', '/wrapclassic.js', '/wrapclassiccard.js', '/wrapclassic.css', '/wrappill.js', '/i18n.js', '/nl.js', '/fr.js', '/zh-TW.js', '/mattone.woff2', '/year-mattone.woff2', '/year-bricolage.woff2', '/ronzino-regular.woff2', '/ronzino-medium.woff2', '/ronzino-bold.woff2', '/icons/mark.svg', '/icons/rewind.svg', '/icons/rewind-mono.svg', '/icons/favicon.svg', '/icons/logo-light.svg', '/icons/logo-dark.svg'];
let trimming = Promise.resolve();
async function trim(c) { // oldest entries first (keys come in insertion order)
  const keys = await c.keys();
  await Promise.all(keys.slice(0, Math.max(0, keys.length - IMG_MAX)).map((k) => c.delete(k)));
}
self.addEventListener('install', (e) => e.waitUntil(caches.open(SHELL).then((c) => c.addAll(FILES.map((f) => new Request(f, { cache: 'no-cache' }))))));
self.addEventListener('message', (e) => { if (e.data === 'take over') self.skipWaiting(); }); // app.js: nobody is using the old version
self.addEventListener('activate', (e) => e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => ![SHELL, IMG].includes(k)).map((k) => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener('fetch', (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== 'GET' || u.origin !== location.origin || u.pathname.startsWith('/api/') || u.pathname.startsWith('/apis/') || u.pathname.startsWith('/1/') || u.pathname === '/healthz') return;
  if (u.pathname.startsWith('/img/')) {
    e.respondWith(caches.open(IMG).then(async (c) => (await c.match(e.request)) || fetch(e.request).then((r) => {
      if (r.ok) { const kept = c.put(e.request, r.clone()); trimming = trimming.then(() => kept).then(() => trim(c)).catch(() => {}); e.waitUntil(trimming); } // the picture does not wait for this; one cleanup at a time
      return r;
    }).catch(() => Response.error()))); // offline and not cached: a normal failed picture, no unhandled rejection
    return;
  }
  // the page itself: network first, so a login page in front of Playtrail (Authelia, Cloudflare Access) still comes up
  // when Playtrail itself answers, the page of this version is used, so it always fits the files below
  if (e.request.mode === 'navigate') {
    const own = () => caches.open(SHELL).then((c) => c.match('/'));
    e.respondWith(fetch(e.request).then(async (r) => (r.ok && (await r.clone().text()).includes('src="/app.js"') && (await own())) || r).catch(async () => (await own()) || Response.error()));
    return;
  }
  // its files: from this version, which was fetched as a whole. A new version of Playtrail is a new worker with a new cache.
  e.respondWith(caches.open(SHELL).then((c) => c.match(e.request)).then((hit) => hit || fetch(e.request)).catch(() => Response.error()));
});
