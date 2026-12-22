package app.playtrail.local;

import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.media.MediaMetadata;
import android.media.session.MediaController;
import android.media.session.MediaSession;
import android.media.session.MediaSessionManager;
import android.media.session.PlaybackState;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import android.service.notification.NotificationListenerService;
import android.util.Log;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileReader;
import java.io.FileWriter;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * Reads what music apps on this phone are playing (via notification access) and sends each listen to the
 * local Playtrail server, like a ListenBrainz scrobbler. Rule: counted after half the track or 4 minutes.
 */
public class MediaListener extends NotificationListenerService {
    static final String KEY_LABEL = "Playtrail Android"; // same as PhoneKeyLabel in internal/server/lb.go
    // On a normal Playtrail (your NAS) a key named like a relay keeps the app name each listen carries ("Spotify")
    // instead of the key's own name: see isRelayName in internal/server/lb.go.
    static final String NAS_KEY_LABEL = "ListenBrainz";
    private static final String TAG = "Playtrail";
    private static final String BASE = "http://127.0.0.1:" + ServerService.PORT;

    // shortcut: only these players count (others such as YouTube or podcasts would add non-music), add more here when asked
    static final Map<String, String> APPS = new HashMap<>();
    static {
        APPS.put("com.spotify.music", "Spotify");
        APPS.put("com.google.android.apps.youtube.music", "YouTube Music");
        APPS.put("tunein.player", "TuneIn");
        APPS.put("radiotime.player", "TuneIn");
        APPS.put("com.aspiro.tidal", "Tidal");
        APPS.put("deezer.android.app", "Deezer");
        APPS.put("com.apple.android.music", "Apple Music");
        APPS.put("com.soundcloud.android", "SoundCloud");
        APPS.put("com.amazon.mp3", "Amazon Music");
    }

    private final Handler main = new Handler(Looper.getMainLooper());
    private final ExecutorService net = Executors.newSingleThreadExecutor();
    private final Map<MediaSession.Token, Tracker> trackers = new HashMap<>();
    private MediaSessionManager msm;
    private final MediaSessionManager.OnActiveSessionsChangedListener onChange = this::sync;


    @Override
    public void onListenerConnected() {
        try {
            if (StartMenu.LOCAL.equals(mode(this)))
                startForegroundService(new Intent(this, ServerService.class)); // the server must run to receive listens
        } catch (Exception e) {
            Log.w(TAG, "cannot start server from listener", e);
        }
        msm = getSystemService(MediaSessionManager.class);
        ComponentName cn = new ComponentName(this, MediaListener.class);
        msm.addOnActiveSessionsChangedListener(onChange, cn, main);
        sync(msm.getActiveSessions(cn));
    }

    @Override
    public void onListenerDisconnected() {
        if (msm != null) msm.removeOnActiveSessionsChangedListener(onChange);
        for (Tracker t : trackers.values()) t.close();
        trackers.clear();
    }

    private void sync(List<MediaController> list) {
        // the demo, or a NAS without a key, has nowhere to send listens to
        if (list == null || target(this) == null) return;
        Map<MediaSession.Token, Tracker> keep = new HashMap<>();
        for (MediaController c : list) {
            String app = APPS.get(c.getPackageName());
            if (app == null || !appOn(this, app)) continue;
            MediaSession.Token k = c.getSessionToken();
            Tracker t = trackers.remove(k);
            keep.put(k, t != null ? t : new Tracker(c, app));
        }
        for (Tracker gone : trackers.values()) gone.close();
        trackers.clear();
        trackers.putAll(keep);
    }

    /** Follows one player: which track, and how long it has really been playing. */
    private final class Tracker extends MediaController.Callback {
        final MediaController c;
        final String app;
        String artist, title, album;
        long durMs, startedWall, playedMs, playingSince = -1;
        boolean sent, nowSent;
        final Runnable check = this::check;

        Tracker(MediaController c, String app) {
            this.c = c;
            this.app = app;
            c.registerCallback(this, main);
            onMetadataChanged(c.getMetadata());
        }

        @Override
        public void onMetadataChanged(MediaMetadata m) {
            String a = m == null ? null : first(m, MediaMetadata.METADATA_KEY_ARTIST, MediaMetadata.METADATA_KEY_ALBUM_ARTIST);
            String t = m == null ? null : m.getString(MediaMetadata.METADATA_KEY_TITLE);
            if (eq(a, artist) && eq(t, title)) return; // same track, e.g. only the cover changed
            pause();
            check();
            artist = a;
            title = t;
            album = m == null ? null : m.getString(MediaMetadata.METADATA_KEY_ALBUM);
            durMs = m == null ? 0 : m.getLong(MediaMetadata.METADATA_KEY_DURATION);
            playedMs = 0;
            sent = nowSent = false;
            startedWall = System.currentTimeMillis();
            onPlaybackStateChanged(c.getPlaybackState());
        }

        @Override
        public void onPlaybackStateChanged(PlaybackState s) {
            boolean playing = s != null && s.getState() == PlaybackState.STATE_PLAYING;
            if (playing && playingSince < 0) {
                playingSince = SystemClock.elapsedRealtime();
                if (!nowSent && appOn(MediaListener.this, app) && artist != null && title != null && !artist.isEmpty() && !title.isEmpty()) {
                    nowSent = true;
                    nowPlaying(app, artist, title, album, durMs);
                }
                main.removeCallbacks(check);
                long left = threshold() - playedMs;
                if (left > 0) main.postDelayed(check, left + 500);
            } else if (!playing) {
                pause();
                check();
            }
        }

        @Override
        public void onSessionDestroyed() {
            close();
        }

        long threshold() {
            return durMs > 0 ? Math.max(30_000, Math.min(durMs / 2, 240_000)) : 60_000;
        }

        void pause() {
            if (playingSince >= 0) {
                playedMs += SystemClock.elapsedRealtime() - playingSince;
                playingSince = -1;
            }
            main.removeCallbacks(check);
        }

        void check() {
            long total = playedMs + (playingSince >= 0 ? SystemClock.elapsedRealtime() - playingSince : 0);
            if (sent || artist == null || title == null || artist.isEmpty() || title.isEmpty() || total < threshold()) return;
            if (!appOn(MediaListener.this, app)) return; // switched off in the start menu while this track played
            sent = true;
            submit(app, artist, title, album, durMs, startedWall / 1000);
        }

        void close() {
            pause();
            check();
            c.unregisterCallback(this);
        }
    }

    private static String first(MediaMetadata m, String... keys) {
        for (String k : keys) {
            String v = m.getString(k);
            if (v != null && !v.isEmpty()) return v;
        }
        return null;
    }

    private static boolean eq(String a, String b) {
        return a == null ? b == null : a.equals(b);
    }

    private static JSONObject meta(String app, String artist, String title, String album, long durMs) throws Exception {
        JSONObject info = new JSONObject().put("submission_client", app).put("media_player", app);
        if (durMs > 0) info.put("duration_ms", durMs);
        JSONObject meta = new JSONObject().put("artist_name", artist).put("track_name", title).put("additional_info", info);
        if (album != null && !album.isEmpty()) meta.put("release_name", album);
        return meta;
    }

    /** Tells the server what plays right now; not kept when it fails, it is only useful at this moment. */
    private void nowPlaying(String app, String artist, String title, String album, long durMs) {
        net.execute(() -> {
            String[] t = target(this);
            if (t == null) return;
            try {
                JSONObject body = new JSONObject().put("listen_type", "playing_now")
                        .put("payload", new JSONArray().put(new JSONObject().put("track_metadata", meta(app, artist, title, album, durMs))));
                post(t[0], "/1/submit-listens", body.toString(), "Token " + t[1], null, t[0].equals(BASE) ? null : cfHeaders(this));
            } catch (Exception e) {
                Log.i(TAG, "now playing not sent: " + e);
            }
        });
    }

    private void submit(String app, String artist, String title, String album, long durMs, long ts) {
        try {
            JSONObject listen = new JSONObject().put("listened_at", ts).put("track_metadata", meta(app, artist, title, album, durMs));
            Log.i(TAG, "listen from " + app); // never the title: what you play stays out of the phone's log
            net.execute(() -> send(listen));
        } catch (Exception e) {
            Log.w(TAG, "cannot build listen", e);
        }
    }

    /** Sends the listen plus any that failed before; keeps them on disk until the server accepts them. */
    private void send(JSONObject listen) {
        File queue = new File(getFilesDir(), "pending.jsonl");
        JSONArray payload = new JSONArray();
        try (BufferedReader r = new BufferedReader(new FileReader(queue))) {
            for (String line; (line = r.readLine()) != null; ) if (!line.isEmpty()) payload.put(new JSONObject(line));
        } catch (Exception ignored) {
            // no queue yet
        }
        payload.put(listen);
        String[] t = target(this);
        boolean ok = false;
        String err = null;
        try {
            if (t != null) {
                int code = post(t[0], "/1/submit-listens", new JSONObject().put("listen_type", payload.length() > 1 ? "import" : "single").put("payload", payload).toString(), "Token " + t[1], null, t[0].equals(BASE) ? null : cfHeaders(this));
                ok = code / 100 == 2;
                if (!ok) err = code / 100 == 3 ? T.t("loginpagina voor de server (Cloudflare-token verlopen?)", "login page in front of the server (Cloudflare token expired?)") : code == 401 ? T.t("API-sleutel geweigerd", "API key refused") : T.t("server gaf ", "server returned ") + code;
            }
        } catch (Exception e) {
            Log.w(TAG, "submit failed, kept for later", e);
            err = T.t("niet bereikbaar", "not reachable");
        }
        // for the status line in the start menu
        android.content.SharedPreferences.Editor st = prefs(this).edit().putInt("st_queue", ok ? 0 : payload.length());
        if (ok) {
            JSONObject m = listen.optJSONObject("track_metadata");
            st.putString("st_last", m == null ? "" : m.optString("track_name") + " – " + m.optString("artist_name"))
                    .putLong("st_time", System.currentTimeMillis()).remove("st_err");
        } else {
            st.putString("st_err", err == null ? "geen server" : err);
        }
        st.apply();
        try (FileWriter w = new FileWriter(queue, false)) {
            if (!ok) for (int i = 0; i < payload.length(); i++) w.write(payload.getJSONObject(i).toString() + "\n");
        } catch (Exception e) {
            Log.e(TAG, "cannot write queue", e);
        }
    }

    /** Whether listens from this app count; all do until switched off in the start menu. */
    static boolean appOn(Context c, String app) {
        return !prefs(c).getStringSet("apps_off", java.util.Collections.emptySet()).contains(app);
    }

    /** One line on how listening goes, for the start menu. */
    static String status(Context c) {
        SharedPreferences p = prefs(c);
        String last = p.getString("st_last", null), err = p.getString("st_err", null);
        int q = p.getInt("st_queue", 0);
        StringBuilder b = new StringBuilder();
        if (last == null) b.append(T.t("Nog niets ingestuurd", "Nothing sent yet"));
        else b.append(T.t("Laatst ingestuurd: ", "Last sent: ")).append(last).append(", ")
                .append(new java.text.SimpleDateFormat("d MMM HH:mm", java.util.Locale.getDefault()).format(new java.util.Date(p.getLong("st_time", 0))));
        if (q > 0) b.append(" · ").append(q).append(T.t(" in wachtrij", " waiting"));
        if (err != null) b.append(T.t(" · laatste poging: ", " · last try: ")).append(err);
        return b.toString();
    }

    static String mode(Context c) {
        return prefs(c).getString("mode", StartMenu.LOCAL);
    }

    /** Where listens go now: {base URL, API key} of the server on this phone or of your own server; null for none. */
    static String[] target(Context c) {
        SharedPreferences p = prefs(c);
        String mode = mode(c);
        if (StartMenu.LOCAL.equals(mode)) {
            String tok = Secret.get(p, "token", null);
            return tok == null ? null : new String[]{BASE, tok};
        }
        if (StartMenu.REMOTE.equals(mode)) {
            String url = p.getString("url", ""), tok = Secret.get(p, "nas_token", null);
            // the key belongs to the server it was made on; a new address needs a new key
            if (tok == null || !url.equals(p.getString("nas_token_url", ""))) return null;
            if (!Net.allowed(url)) return null; // an http address on the internet: the key would go over the internet unencrypted
            return new String[]{url.replaceAll("/+$", ""), tok};
        }
        return null;
    }

    /** Cloudflare Access service token for your own server, sent so the app gets past the Access login; empty when not set. */
    static java.util.Map<String, String> cfHeaders(Context c) {
        SharedPreferences p = prefs(c);
        return cfHeaders(p.getString("cf_id", ""), Secret.get(p, "cf_secret", ""));
    }

    static java.util.Map<String, String> cfHeaders(String id, String secret) {
        java.util.Map<String, String> h = new java.util.HashMap<>();
        if (!id.isEmpty() && !secret.isEmpty()) {
            h.put("CF-Access-Client-Id", id);
            h.put("CF-Access-Client-Secret", secret);
        }
        return h;
    }

    static SharedPreferences prefs(Context c) {
        return c.getSharedPreferences("cfg", Context.MODE_PRIVATE);
    }

    /** POSTs JSON to a Playtrail server; returns the status code. cookieOut[0] receives the session cookie, if any. */
    static int post(String base, String path, String json, String auth, String[] cookieOut, java.util.Map<String, String> extra) throws Exception {
        HttpURLConnection h = (HttpURLConnection) new URL(base + path).openConnection();
        h.setInstanceFollowRedirects(false); // a login page in front of the server (Cloudflare Access) shows up as a 3xx, not as HTML
        if (extra != null) for (java.util.Map.Entry<String, String> e : extra.entrySet()) h.setRequestProperty(e.getKey(), e.getValue());
        h.setConnectTimeout(5000);
        h.setReadTimeout(10000);
        h.setRequestMethod("POST");
        h.setDoOutput(true);
        h.setRequestProperty("Content-Type", "application/json");
        h.setRequestProperty("X-Playtrail", "1");
        if (auth != null) h.setRequestProperty(auth.startsWith("Token ") ? "Authorization" : "Cookie", auth);
        try (OutputStream os = h.getOutputStream()) {
            os.write(json.getBytes(StandardCharsets.UTF_8));
        }
        int code = h.getResponseCode();
        if (cookieOut != null) {
            // all cookies: in front of the server Cloudflare sets its own next to Playtrail's session cookie
            StringBuilder jar = new StringBuilder();
            for (java.util.Map.Entry<String, java.util.List<String>> e : h.getHeaderFields().entrySet()) {
                if (!"Set-Cookie".equalsIgnoreCase(e.getKey())) continue; // HTTP/2 sends it lower case
                for (String c : e.getValue()) jar.append(jar.length() == 0 ? "" : "; ").append(c.split(";", 2)[0]);
            }
            cookieOut[0] = jar.length() == 0 ? null : jar.toString();
        }
        if (cookieOut != null && cookieOut.length > 1) {
            try (BufferedReader r = new BufferedReader(new java.io.InputStreamReader(code < 400 ? h.getInputStream() : h.getErrorStream(), StandardCharsets.UTF_8))) {
                StringBuilder sb = new StringBuilder();
                for (String line; (line = r.readLine()) != null; ) sb.append(line);
                cookieOut[1] = sb.toString();
            }
        }
        h.disconnect();
        return code;
    }

    /** Logs in with the app's password and makes the API key this listener uses. Runs off the main thread. */
    static void ensureToken(Context ctx) throws Exception {
        SharedPreferences p = prefs(ctx);
        if (Secret.get(p, "token", null) != null) return;
        Secret.put(p.edit(), "token", makeToken(BASE, "", Secret.get(p, "password", ""), KEY_LABEL, null)).apply();
    }

    /** Logs in to a Playtrail server as its main user and makes an API key. Runs off the main thread. */
    static String makeToken(String base, String user, String password, String label, java.util.Map<String, String> extra) throws Exception {
        String[] login = new String[2];
        int code = post(base, "/api/v1/login", new JSONObject().put("Username", user).put("Password", password).toString(), null, login, extra);
        if (code / 100 == 3) throw new Exception(extra == null || extra.isEmpty()
                ? T.t("er staat een loginpagina voor je server (Cloudflare Access?): vul een service token in", "there is a login page in front of your server (Cloudflare Access?): fill in a service token")
                : T.t("het service token wordt niet geaccepteerd", "the service token is not accepted"));
        if (code == 401 && login[1] != null && login[1].contains("\"need\":\"code\"")) throw new Exception(T.t("dit account logt in met twee stappen: typ de code uit je authenticator-app direct achter je wachtwoord", "this account uses two-step login: type the code from your authenticator app right behind your password"));
        if (code == 401) throw new Exception(user.isEmpty() ? T.t("verkeerd wachtwoord (eigen account op de NAS? vul je gebruikersnaam in)", "wrong password (your own account on the NAS? fill in your username)") : T.t("verkeerde gebruikersnaam of wachtwoord", "wrong username or password"));
        if (code == 429) throw new Exception(T.t("te veel pogingen, probeer het over een minuut opnieuw", "too many tries, try again in a minute"));
        if (code != 200 || login[0] == null) throw new Exception(T.t("inloggen mislukt (", "login failed (") + code + ")");
        String[] out = new String[2];
        code = post(base, "/api/v1/tokens", new JSONObject().put("Label", label).toString(), login[0], out, extra);
        if (code != 200) throw new Exception(T.t("sleutel maken mislukt (", "making the key failed (") + code + ")");
        try { // the login was only for making the key: do not leave a logged-in device behind
            post(base, "/api/v1/logout", "{}", login[0], null, extra);
        } catch (Exception ignored) {
            // it ends by itself after a month
        }
        return new JSONObject(out[1]).getString("token");
    }
}
