// The demo has no server: this answers Playtrail's own questions (/api/v1/…) in the browser.
// build.mjs puts `const CATALOG = {…}` in front. Same clock, same music: the history is worked out from the date, so a reload never changes it.
// The answers copy what app/internal/server and app/internal/store give.

/** A repeatable dice for one seed (mulberry32). */
function dice(seed) {
  let a = seed >>> 0;
  return () => { a = (a + 0x6d2b79f5) | 0; let t = Math.imul(a ^ (a >>> 15), 1 | a); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}
const DAY = 86400;
const startOfDay = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const addDays = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
const unix = (d) => Math.floor(d.getTime() / 1000);
const serial = (d) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / (DAY * 1000); // whole days, also across the clock change
const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;

function makeLibrary(catalog) {
  const roll = dice(7);
  const artists = catalog.artists.map((a, i) => ({ id: i + 1, title: a.name, image: 'artist/' + a.pic }));
  // a third of the artists is only discovered along the way
  const found = artists.map((_, i) => (i % 3 === 2 ? Math.floor(60 + roll() * 560) : 0));
  const albums = [], tracks = [];
  for (const al of catalog.albums) {
    const artist = artists[al.artist - 1];
    const album = { id: albums.length + 1, title: al.title, sub: artist.title, image: 'cover/' + al.cover, artistId: artist.id, year: al.year, like: al.like, from: found[artist.id - 1], tracks: [] };
    albums.push(album);
    for (const [title, dur] of al.tracks) {
      const t = { id: tracks.length + 1, title, sub: artist.title, image: album.image, albumId: album.id, artistId: artist.id, dur, year: al.year, like: 0.25 + roll() ** 3 * 4 };
      tracks.push(t); album.tracks.push(t);
    }
  }
  return { artists, albums, tracks };
}

function pick(list, weight, roll) {
  let r = roll() * list.reduce((s, x) => s + weight(x), 0);
  return list.find((x) => (r -= weight(x)) < 0) || list[list.length - 1];
}

/** Plays music from `start` until `end` (unix seconds). */
function session(lib, roll, start, end, age, month) {
  const out = [], open = lib.albums.filter((a) => a.from <= age);
  const mood = (a) => a.like * (0.3 + dice(a.id * 1000 + month)() ** 2 * 3); // favourites change every month
  const client = pick([['Spotify', 5], ['Navidrome', 3], ['Tidal', 2], ['Apple Music', 1]], (c) => c[1], roll)[0];
  let ts = start;
  while (ts < end) {
    const album = pick(open, mood, roll), whole = roll() < 0.3;
    const first = whole ? Math.floor(roll() * 3) : 0;
    const set = whole ? album.tracks.slice(first, first + 3 + Math.floor(roll() * 5)) : [pick(album.tracks, (t) => t.like, roll)];
    if (!whole && roll() < 0.03) set.push(set[0], set[0], set[0]); // on repeat
    for (const t of set) {
      if (ts >= end) break;
      out.push({ t, ts, client });
      ts += t.dur + 2;
    }
  }
  return out;
}

/** One day of listening: a bit in the morning, some in the afternoon, most in the evening. */
function dayOf(lib, date, age) {
  const roll = dice(serial(date) * 7919), out = [], base = unix(date), weekend = date.getDay() % 6 === 0;
  if (roll() < 0.03) return out;
  const month = date.getFullYear() * 12 + date.getMonth();
  // [chance, starts around (hour), spread, minutes]
  const plan = [[weekend ? 0.3 : 0.65, weekend ? 9 : 7, 2.2, 25], [0.4, 11, 2.5, 25], [weekend ? 0.6 : 0.4, 13.5, 4, 40], [0.8, 17.5, 3.5, 50], [0.4, 20.5, 2.5, 35]];
  let free = base;
  for (const [chance, hour, spread, mins] of plan) {
    const go = roll() < chance, start = Math.max(free, base + Math.round((hour + roll() * spread) * 3600)), end = start + Math.round(mins * (0.5 + roll()) * 60);
    if (!go) continue;
    const played = session(lib, roll, start, Math.min(end, base + 23 * 3600 + 2400), age, month);
    out.push(...played);
    if (played.length) { const l = played[played.length - 1]; free = l.ts + l.t.dur + 60; }
  }
  return out;
}

/** The demo server. clock() is the time in unix seconds; visit remembers when this visitor came in. */
function makeDemo(catalog, clock, visit) {
  const lib = makeLibrary(catalog);
  const albumById = new Map(lib.albums.map((a) => [a.id, a])), artistById = new Map(lib.artists.map((a) => [a.id, a]));
  let built = '', all = [];
  const nowDate = () => new Date(clock() * 1000);

  /** Everything up to the end of today. From the moment a visitor comes in the gaps are filled too, so there is (nearly) always something playing.
   *  Worked out from that moment, not from now: a reload gives the same tracks, so the counter never goes down. */
  function history() {
    const now = clock(), came = visit() && now >= visit() && now - visit() < DAY ? visit() : visit(now), today = startOfDay(nowDate()), key = iso(today) + came;
    if (built === key) return all;
    built = key;
    const plan = [], first = new Date(today.getFullYear() - 1, 0, 1);
    for (let d = first, n = 0; d <= today; d = addDays(d, 1), n++) plan.push(...dayOf(lib, d, n));
    const extra = [], stop = came + DAY;
    for (let i = -1; i < plan.length; i++) {
      const start = Math.max(came - 70, i < 0 ? 0 : plan[i].ts + plan[i].t.dur + 3), end = Math.min(plan[i + 1]?.ts ?? stop, stop);
      if (end > start) extra.push(...session(lib, dice(start), start, end, 1e9, 0).filter((l) => l.ts + l.t.dur < end));
    }
    return (all = [...plan, ...extra].sort((a, b) => a.ts - b.ts));
  }
  const done = () => { const now = clock(); return history().filter((l) => l.ts + l.t.dur <= now); };
  const playing = () => { const now = clock(); return history().find((l) => l.ts <= now && now < l.ts + l.t.dur); };

  const play = (l) => ({ ts: l.ts, client: l.client, trackId: l.t.id, title: l.t.title, sub: l.t.sub, albumId: l.t.albumId, image: l.t.image });
  const between = (ls, from, to = Infinity) => ls.filter((l) => l.ts >= from && l.ts < to);
  const seconds = (ls) => ls.reduce((s, l) => s + l.t.dur, 0);
  const KINDS = { artist: [lib.artists, (t) => t.artistId], album: [lib.albums, (t) => t.albumId], track: [lib.tracks, (t) => t.id] };
  /** Every artist, album or track with how often and when it was last played. */
  function tally(kind, ls) {
    const [items, idOf] = KINDS[kind], c = new Map();
    for (const l of ls) { const k = idOf(l.t), x = c.get(k) || { n: 0, last: 0 }; x.n++; x.last = Math.max(x.last, l.ts); c.set(k, x); }
    return items.map((it) => ({ id: it.id, title: it.title, sub: it.sub, image: it.image, albumId: kind === 'album' ? it.id : it.albumId, count: c.get(it.id)?.n || 0, last: c.get(it.id)?.last || 0 }));
  }
  const byPlays = (a, b) => b.count - a.count || a.title.localeCompare(b.title);
  const top = (kind, ls, n) => tally(kind, ls).filter((x) => x.count).sort(byPlays).slice(0, n);
  function since(p) {
    const d = startOfDay(nowDate());
    return { day: unix(d), week: unix(addDays(d, -6)), month: unix(addDays(d, -29)), year: unix(new Date(d.getFullYear(), 0, 1)), all: 0 }[p] ?? unix(addDays(d, -6));
  }
  function streaks(ls) {
    const days = [...new Set(ls.map((l) => serial(new Date(l.ts * 1000))))].sort((a, b) => a - b);
    let run = 0, best = 0;
    days.forEach((d, i) => { run = i && d === days[i - 1] + 1 ? run + 1 : 1; best = Math.max(best, run); });
    return { current: days.at(-1) >= serial(nowDate()) - 1 ? run : 0, best };
  }
  const library = (ls) => ({ listens: ls.length, ...Object.fromEntries(Object.keys(KINDS).map((k) => [k + 's', tally(k, ls).filter((x) => x.count).length])) });
  const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
  const num = (q, k, def) => { const n = parseInt(q.get(k), 10); return Number.isFinite(n) ? n : def; };

  function list(kind, q) {
    const find = fold(q.get('q') || ''), sort = q.get('sort'), off = Math.max(0, num(q, 'offset', 0)), az = (a, b) => a.title.localeCompare(b.title);
    const order = { least: (a, b) => a.count - b.count || az(a, b), recent: (a, b) => b.last - a.last || az(a, b), oldest: (a, b) => a.last - b.last || az(a, b), new: (a, b) => b.id - a.id, az }[sort] || byPlays;
    return tally(kind, done()).filter((x) => x.count && fold(x.title).includes(find)).sort(order).slice(off, off + num(q, 'limit', 60));
  }
  function search(q) {
    const s = fold((q.get('q') || '').trim());
    if (!s) return [];
    const rank = (x) => { const t = fold(x.title); return t === s ? 0 : t.startsWith(s) ? 1 : t.includes(' ' + s) ? 2 : 3; }, ls = done();
    return Object.keys(KINDS).flatMap((kind) => tally(kind, ls).filter((x) => x.count && fold(x.title).includes(s)).sort((a, b) => rank(a) - rank(b) || byPlays(a, b)).slice(0, 6).map((x) => ({ kind, ...x })));
  }
  function monthly(q) {
    const artist = num(q, 'artist', 0), n = nowDate(), first = new Date(n.getFullYear(), n.getMonth() - 11, 1), counts = Array(12).fill(0);
    for (const l of between(done(), unix(first))) if (!artist || l.t.artistId === artist) { const d = new Date(l.ts * 1000); counts[(d.getFullYear() - first.getFullYear()) * 12 + d.getMonth() - first.getMonth()]++; }
    return { from: iso(first).slice(0, 7), counts };
  }
  function heatmap() {
    const first = addDays(nowDate(), -26 * 7 + 1), counts = Array(26 * 7).fill(0);
    for (const l of between(done(), unix(first))) counts[serial(new Date(l.ts * 1000)) - serial(first)]++;
    return { from: iso(first), counts };
  }
  const inYear = (ls, y) => between(ls, unix(new Date(y, 0, 1)), unix(new Date(y + 1, 0, 1)));
  function year(q) {
    const y = num(q, 'y', nowDate().getFullYear()), every = done(), ls = inYear(every, y), thisYear = nowDate().getFullYear(), years = [thisYear, thisYear - 1];
    if (!ls.length) return { year: y, years, total: 0 };
    const months = Array(12).fill(0), known = new Set(every.filter((l) => l.ts < ls[0].ts).map((l) => l.t.artistId));
    for (const l of ls) months[new Date(l.ts * 1000).getMonth()]++;
    const fresh = top('artist', ls, Infinity).filter((a) => !known.has(a.id));
    return { year: y, years, total: ls.length, seconds: seconds(ls), activeDays: new Set(ls.map((l) => iso(new Date(l.ts * 1000)))).size, months,
      artists: top('artist', ls, 5), albums: top('album', ls, 5), tracks: top('track', ls, 5), summer: top('track', between(ls, unix(new Date(y, 5, 1)), unix(new Date(y, 8, 1))), 1),
      discoveries: fresh.slice(0, 5), discoveryCount: fresh.length, firstPlay: [play(ls[0])], lastPlay: [play(ls.at(-1))] };
  }
  function wrapped(q) {
    const y = num(q, 'y', nowDate().getFullYear()), ls = inYear(done(), y), hours = Array(24).fill(0), best = top('track', ls, 1)[0], count = (key) => {
      const m = new Map(); for (const l of ls) m.set(key(l), (m.get(key(l)) || 0) + 1); return [...m].sort((a, b) => b[1] - a[1]);
    };
    if (!ls.length) return { hours, apps: [], topTrackMonth: -1 };
    const day = (l) => iso(new Date(l.ts * 1000));
    for (const l of ls) hours[new Date(l.ts * 1000).getHours()]++;
    const [busy, repeat] = [count(day)[0], count((l) => day(l) + ' ' + l.t.id)[0]], [rDay, rId] = repeat[0].split(' ');
    const months = Array(12).fill(0); for (const l of ls) if (l.t.id === best.id) months[new Date(l.ts * 1000).getMonth()]++;
    const dated = ls.filter((l) => l.t.year <= y), ageYear = Math.round(dated.reduce((s, l) => s + l.t.year, 0) / dated.length);
    return { hours, apps: count((l) => l.client).map(([name, n]) => ({ name, count: n })), busiestDay: busy[0], busiestCount: busy[1],
      repeat: repeat[1] > 1 ? play(ls.find((l) => l.t.id === Number(rId))) : null, repeatCount: repeat[1] > 1 ? repeat[1] : 0, repeatDay: rDay, longestStreak: streaks(ls).best,
      topTrackMonth: months.indexOf(Math.max(...months)), listenAge: dated.length >= 20 ? y - ageYear + 18 : 0, ageYear, ageShare: Math.floor(dated.length * 100 / ls.length) };
  }
  function artist(id) {
    const a = artistById.get(id), ls = done().filter((l) => l.t.artistId === id);
    return a && { id, name: a.title, image: a.image, plays: ls.length, first: ls[0]?.ts || 0, last: ls.at(-1)?.ts || 0, seconds: seconds(ls), tracks: top('track', ls, 10),
      albums: tally('album', ls).filter((x) => albumById.get(x.id).artistId === id).sort(byPlays) };
  }
  function album(id) {
    const a = albumById.get(id), ls = done().filter((l) => l.t.albumId === id);
    const plays = new Map(tally('track', ls).map((x) => [x.id, x.count]));
    return a && { id, title: a.title, image: a.image, artists: [{ id: a.artistId, title: a.sub }], plays: ls.length, seconds: seconds(ls), last: ls.at(-1)?.ts || 0,
      tracks: a.tracks.map((t, i) => ({ id: t.id, title: t.title, dur: t.dur, count: plays.get(t.id), n: i + 1 })) };
  }
  function home(q) {
    const p = q.get('period') || 'week', ls = done(), cut = between(ls, since(p)), s = streaks(ls);
    return { period: p, total: cut.length, seconds: seconds(cut), streak: s.current, bestStreak: s.best, topArtists: top('artist', cut, 5), topTracks: top('track', cut, 5), topAlbums: top('album', cut, 8),
      recent: ls.slice(-40).reverse().map(play), counts: library(ls) };
  }
  function past(q) {
    const ts = num(q, 'ts', 0) || Infinity, track = num(q, 'track', 0), ls = done();
    return { items: ls.filter((l) => l.ts < ts || (l.ts === ts && l.t.id < track)).slice(-num(q, 'limit', 60)).reverse().map(play), total: ls.length };
  }
  const importers = [['spotify', 'Spotify', 'Streaming_History_Audio_*.json from your Spotify data download (one file at a time)'], ['listenbrainz', 'ListenBrainz', 'JSON export of your listens (ListenBrainz → Settings → Export data)'],
    ['lastfm', 'Last.fm', 'CSV or JSON export of your scrobbles'], ['maloja', 'Maloja', 'JSON export from Maloja (Admin → Export scrobbles)'], ['tidal', 'Tidal', 'streaming.csv from your Tidal data download']].map(([id, name, hint]) => ({ id, name, hint }));
  const routes = {
    me: () => ({ authed: true, gate: false, username: 'demo', admin: false, multi: false }),
    now: () => { const p = playing(); return { now: p ? play(p) : null, ver: done().length }; },
    counts: () => library(done()),
    top: (q) => top(q.get('kind'), between(done(), since(q.get('period'))), num(q, 'limit', 15)),
    artists: (q) => list('artist', q), albums: (q) => list('album', q), tracks: (q) => list('track', q),
    home, history: past, monthly, heatmap, year, wrapped, search,
    // Settings
    tokens: () => [], importers: () => importers, images: () => ({ albums: 0, artists: 0 }), duplicates: () => ({ artists: [], albums: [], tracks: [] }),
    navidrome: () => ({ on: true, env: false, url: 'http://navidrome:4533', user: 'demo' }),
  };
  /** Answers one question: [status, data]. */
  return (path, method = 'GET') => {
    if (method !== 'GET') return [403, { error: 'This is a demo, so nothing can be changed.' }];
    const [name, query = ''] = path.split('?'), q = new URLSearchParams(query), one = /^(artist|album)\/(\d+)$/.exec(name);
    const data = one ? { artist, album }[one[1]](Number(one[2])) : Object.hasOwn(routes, name) ? routes[name](q) : null;
    return data ? [200, data] : [404, { error: 'Not found' }];
  };
}

if (typeof window !== 'undefined') {
  let came = 0;
  const visit = (set) => { // when this visitor came in; survives a reload
    try { if (set) sessionStorage.setItem('demo-came', set); came = Number(sessionStorage.getItem('demo-came')) || set || came; } catch { came = set || came; }
    return came;
  };
  const answer = makeDemo(CATALOG, () => Math.floor(Date.now() / 1000), visit), realFetch = window.fetch.bind(window);
  window.fetch = async (url, opts = {}) => {
    const path = /^\/api\/v1\/(.*)/.exec(String(url))?.[1];
    if (path === undefined) return realFetch(url, opts);
    const [status, data] = answer(path, opts.method);
    return new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } });
  };
  /** Covers come straight from Deezer, which has them in fixed sizes. */
  window.demoImg = (image, size) => `https://cdn-images.dzcdn.net/images/${image}/${Array(2).fill([120, 250, 500, 1000].find((s) => s >= size) || 1000).join('x')}-000000-80-0-0.jpg`;
}
