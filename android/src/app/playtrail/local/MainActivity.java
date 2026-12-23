package app.playtrail.local;

import android.Manifest;
import android.app.Activity;
import android.content.ContentValues;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.res.Configuration;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.MediaStore;
import android.util.Base64;
import android.view.View;
import android.view.WindowInsetsController;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;

public class MainActivity extends Activity {
    static final String MENU = "app.playtrail.local.MENU"; // launcher shortcut "Startmenu"
    private static final String LOCAL_URL = "http://127.0.0.1:" + ServerService.PORT + "/";
    private static final String DEMO_URL = "https://playtrail-demo.netlify.app/";
    private static final int PICK_FILE = 1;
    private WebView web;
    private ValueCallback<Uri[]> fileCallback;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private SharedPreferences prefs;
    private M3 m3;
    private String home, mode, materialJs, back;
    private int failures;

    @Override
    protected void onResume() {
        super.onResume();
        if (web != null) web.evaluateJavascript("document.dispatchEvent(new Event('playtrail:phone'))", null); // Settings → This phone shows what changed in Android
        // once, when listening is set up (also after coming back from the notification access screen)
        android.content.SharedPreferences p = MediaListener.prefs(this);
        android.content.ComponentName cn = new android.content.ComponentName(this, MediaListener.class);
        if (!StartMenu.DEMO.equals(MediaListener.mode(this)) && !p.getBoolean("battery_asked", false) && !StartMenu.batteryOk(this)
                && getSystemService(android.app.NotificationManager.class).isNotificationListenerAccessGranted(cn)) {
            p.edit().putBoolean("battery_asked", true).apply();
            toast(T.t("Zodat het meeluisteren blijft werken als je de app een tijd niet opent", "So following your music keeps working when you do not open the app for a while"));
            StartMenu.askBattery(this);
        }
    }

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        prefs = MediaListener.prefs(this);
        Secret.migrate(prefs);
        m3 = new M3(this);
        paintSystemBars();
        if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != 0) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, 2);
        }
        if (prefs.getString("mode", null) == null || MENU.equals(getIntent().getAction())) showMenu();
        else open();
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        if (MENU.equals(intent.getAction())) showMenu();
    }

    /** Light or dark changed (by hand or at sunset): new colours on the same page, instead of Android starting the app again on Home. */
    @Override
    public void onConfigurationChanged(Configuration c) {
        super.onConfigurationChanged(c);
        boolean night = (c.uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
        if (night != m3.dark) recolour();
    }

    private void recolour() {
        m3 = new M3(this);
        materialJs = null;
        paintSystemBars();
        if (web == null) {
            setContentView(new StartMenu(this, m3, this::open).build());
            return;
        }
        web.setBackgroundColor(m3.c("surface"));
        material(web);
        web.evaluateJavascript("document.dispatchEvent(new Event('playtrail:phone'))", null); // phone.js: the bars follow the page
    }

    private void showMenu() {
        back = web != null && mode != null && !StartMenu.DEMO.equals(mode) ? web.getUrl() : null; // Back in the menu returns here
        closeWeb();
        paintSystemBars(); // they had the colours of the page
        setContentView(new StartMenu(this, m3, this::open).build());
    }

    /** Opens Playtrail in the chosen place: the server on this phone, your own server, or the demo. */
    private void open() {
        back = null;
        closeWeb();
        mode = prefs.getString("mode", StartMenu.LOCAL);
        home = StartMenu.DEMO.equals(mode) ? DEMO_URL : StartMenu.REMOTE.equals(mode) ? prefs.getString("url", "") : LOCAL_URL;
        failures = 0;

        web = new WebView(this);
        web.setBackgroundColor(m3.c("surface"));
        setContentView(web);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        if (!StartMenu.DEMO.equals(mode)) web.addJavascriptInterface(new Bridge(), "PlaytrailAndroid"); // not for someone else's site

        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                if (sameSite(r.getUrl())) return false;
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, r.getUrl())); // external links: normal browser
                } catch (Exception ignored) {
                }
                return true;
            }

            @Override
            public void onPageCommitVisible(WebView v, String url) {
                material(v);
            }

            @Override
            public void onPageFinished(WebView v, String url) {
                material(v);
                if (!StartMenu.DEMO.equals(mode)) v.evaluateJavascript(asset("phone.js"), null); // Settings → This phone
                // the web app starts in English; on a Dutch or French phone pick that language once, until changed in Settings
                if (T.nl() || T.fr()) v.evaluateJavascript("if(!localStorage.getItem('playtrail-lang')){localStorage.setItem('playtrail-lang','" + (T.nl() ? "nl" : "fr") + "');location.reload()}", null);
            }

            @Override
            public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
                if (!r.isForMainFrame()) return;
                // the phone's own server may still be starting; another server gets a few tries, then the menu
                if (!StartMenu.LOCAL.equals(mode) && ++failures > 8) {
                    toast(T.t("Niet bereikbaar: ", "Not reachable: ") + home);
                    showMenu();
                    return;
                }
                handler.postDelayed(() -> { if (v == web) load(v); }, 700);
            }
        });

        web.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (fileCallback != null) fileCallback.onReceiveValue(null);
                fileCallback = cb;
                try {
                    startActivityForResult(p.createIntent(), PICK_FILE);
                } catch (Exception e) {
                    fileCallback = null;
                    return false;
                }
                return true;
            }
        });

        // Blob downloads (backup, "Playtrail Rewind" picture): phone.js kept the blob, because the server's
        // Content-Security-Policy does not let the page fetch a blob: address. Save it via the bridge.
        web.setDownloadListener((url, ua, cd, mime, len) -> {
            if (!url.startsWith("blob:") || StartMenu.DEMO.equals(mode)) {
                startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
                return;
            }
            String js = "(async()=>{const u=" + JSONObject.quote(url) + ";"
                    + "const a=document.querySelector('a[href=\"'+u+'\"]');"
                    + "const b=window.__ptBlobs.get(u);"
                    + "const r=new FileReader();"
                    + "r.onload=()=>PlaytrailAndroid.save(r.result.split(',')[1],(a&&a.download)||'playtrail-download',b.type||" + JSONObject.quote(mime) + ");"
                    + "r.onerror=()=>PlaytrailAndroid.saveFailed();"
                    + "r.readAsDataURL(b);})().catch(()=>PlaytrailAndroid.saveFailed())";
            web.evaluateJavascript(js, null);
        });

        if (StartMenu.LOCAL.equals(mode)) startForegroundService(new Intent(this, ServerService.class));
        load(web);
    }

    /** The service token goes with the first page only; Cloudflare then sets its own cookie for the rest. */
    private void load(WebView v) {
        v.loadUrl(home, StartMenu.REMOTE.equals(mode) ? MediaListener.cfHeaders(this) : new java.util.HashMap<>());
    }

    private boolean sameSite(Uri u) {
        Uri h = Uri.parse(home);
        return u.getHost() != null && u.getHost().equals(h.getHost()) && u.getPort() == h.getPort();
    }

    private void closeWeb() {
        if (web != null) {
            web.destroy();
            web = null;
        }
    }

    /** Lays the Material 3 sheets (assets/m3*.css) over every page, in the phone's colours or in Playtrail's. */
    private void material(WebView v) {
        if (materialJs == null) {
            String css = m3.system ? m3.cssVars() + asset("m3-system.css") + asset("m3.css") : asset("m3.css") + asset("m3-playtrail.css");
            materialJs = "(function(c){var s=document.getElementById('pt-m3');if(!s){s=document.createElement('style');s.id='pt-m3';"
                    + "(document.head||document.documentElement).appendChild(s)}if(s.textContent!==c)s.textContent=c})(" + JSONObject.quote(css) + ")";
        }
        v.evaluateJavascript(materialJs, null);
    }

    private String asset(String name) {
        try (InputStream in = getAssets().open(name)) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] buf = new byte[8192];
            for (int n; (n = in.read(buf)) > 0; ) out.write(buf, 0, n);
            return out.toString(StandardCharsets.UTF_8.name());
        } catch (Exception e) {
            return "";
        }
    }

    private void paintSystemBars() {
        paintSystemBars(m3.c("surface"), m3.c("surface_container"), m3.dark);
    }

    private void paintSystemBars(int top, int bottom, boolean dark) {
        getWindow().setStatusBarColor(top);
        getWindow().setNavigationBarColor(bottom);
        if (Build.VERSION.SDK_INT >= 30) {
            int light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            // through the decor view: getWindow().getInsetsController() crashes before the first setContentView
            getWindow().getDecorView().getWindowInsetsController().setSystemBarsAppearance(dark ? 0 : light, light);
        } else {
            getWindow().getDecorView().setSystemUiVisibility(dark ? 0 : View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
        }
    }

    private class Bridge {
        /** "Connect Spotify" on Home: make the API key, then open the one switch Android needs (notification access). */
        @JavascriptInterface
        public void connectMusic() {
            boolean local = StartMenu.LOCAL.equals(mode); // with your own server the key was made when linking
            new Thread(() -> {
                try {
                    if (local) MediaListener.ensureToken(MainActivity.this);
                } catch (Exception e) {
                    toast(T.t("Koppelen mislukt: ", "Linking failed: ") + e.getMessage());
                    return;
                }
                android.content.ComponentName cn = new android.content.ComponentName(MainActivity.this, MediaListener.class);
                if (getSystemService(android.app.NotificationManager.class).isNotificationListenerAccessGranted(cn)) {
                    toast(T.t("Spotify is gekoppeld. Wat je afspeelt verschijnt hier vanzelf.", "Spotify is connected. What you play shows up here by itself."));
                    return;
                }
                toast(T.t("Zet Playtrail aan om mee te luisteren", "Turn on Playtrail to follow your music"));
                startActivity(new Intent(android.provider.Settings.ACTION_NOTIFICATION_LISTENER_DETAIL_SETTINGS)
                        .putExtra(android.provider.Settings.EXTRA_NOTIFICATION_LISTENER_COMPONENT_NAME, cn.flattenToString()));
            }).start();
        }

        /** Settings → This phone: the state of the native parts, as JSON. */
        @JavascriptInterface
        public String phone() {
            try {
                android.content.SharedPreferences p = MediaListener.prefs(MainActivity.this);
                if (!p.getBoolean("web_phone", false)) p.edit().putBoolean("web_phone", true).apply(); // the start menu no longer needs its own copy
                org.json.JSONArray apps = new org.json.JSONArray();
                for (String app : new java.util.TreeSet<>(MediaListener.APPS.values()))
                    apps.put(new org.json.JSONObject().put("name", app).put("on", MediaListener.appOn(MainActivity.this, app)));
                boolean local = StartMenu.LOCAL.equals(mode);
                return new org.json.JSONObject()
                        .put("mode", mode)
                        .put("system", m3.system)
                        .put("status", MediaListener.status(MainActivity.this))
                        .put("error", p.contains("st_err"))
                        .put("listening", getSystemService(android.app.NotificationManager.class)
                                .isNotificationListenerAccessGranted(new android.content.ComponentName(MainActivity.this, MediaListener.class)))
                        .put("battery", StartMenu.batteryOk(MainActivity.this))
                        .put("local", local)
                        .put("lan", local && p.getBoolean("lan", false))
                        .put("address", local && ServerService.lanAddress(MainActivity.this) != null ? ServerService.lanAddress(MainActivity.this) + ":" + ServerService.PORT : JSONObject.NULL)
                        .put("apps", apps).toString();
            } catch (org.json.JSONException e) {
                return "{}";
            }
        }

        @JavascriptInterface
        public void setApp(String app, boolean on) {
            android.content.SharedPreferences p = MediaListener.prefs(MainActivity.this);
            java.util.Set<String> off = new java.util.HashSet<>(p.getStringSet("apps_off", java.util.Collections.emptySet()));
            if (on) off.remove(app);
            else off.add(app);
            p.edit().putStringSet("apps_off", off).apply();
        }

        /** Settings -> Display: the phone's colours, or Playtrail's own. */
        @JavascriptInterface
        public void setSystemColors(boolean on) {
            MediaListener.prefs(MainActivity.this).edit().putBoolean(M3.SYSTEM, on).apply();
            runOnUiThread(MainActivity.this::recolour);
        }

        /** The status and navigation bar take the colours of the page: a theme, or light on a dark phone. */
        @JavascriptInterface
        public void bars(int top, int bottom, boolean dark) {
            runOnUiThread(() -> { if (web != null) paintSystemBars(0xFF000000 | top, 0xFF000000 | bottom, dark); });
        }

        /** Home network: lets other devices on the Wi-Fi open the server on this phone. The server restarts. */
        @JavascriptInterface
        public void setLan(boolean on) {
            if (!StartMenu.LOCAL.equals(mode)) return;
            MediaListener.prefs(MainActivity.this).edit().putBoolean("lan", on).commit(); // commit: the restarted server reads it right away
            startForegroundService(new Intent(MainActivity.this, ServerService.class).setAction(ServerService.RESTART));
        }

        @JavascriptInterface
        public void askBattery() {
            runOnUiThread(() -> StartMenu.askBattery(MainActivity.this));
        }

        @JavascriptInterface
        public void openMenu() {
            runOnUiThread(() -> startActivity(new Intent(MainActivity.this, MainActivity.class).setAction(MENU)));
        }

        @JavascriptInterface
        public void saveFailed() {
            toast(T.t("Opslaan mislukt", "Saving failed"));
        }

        @JavascriptInterface
        public void save(String base64, String name, String mime) {
            try {
                ContentValues cv = new ContentValues();
                cv.put(MediaStore.Downloads.DISPLAY_NAME, name);
                cv.put(MediaStore.Downloads.MIME_TYPE, mime == null || mime.isEmpty() ? "application/octet-stream" : mime);
                Uri uri = getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, cv);
                try (OutputStream os = getContentResolver().openOutputStream(uri)) {
                    os.write(Base64.decode(base64, Base64.DEFAULT));
                }
                toast(T.t("Opgeslagen in Downloads: ", "Saved in Downloads: ") + name);
            } catch (Exception e) {
                toast(T.t("Opslaan mislukt: ", "Saving failed: ") + e.getMessage());
            }
        }
    }

    private void toast(String msg) {
        runOnUiThread(() -> Toast.makeText(this, msg, Toast.LENGTH_LONG).show());
    }

    @Override
    protected void onActivityResult(int req, int res, Intent data) {
        if (req == PICK_FILE && fileCallback != null) {
            fileCallback.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(res, data));
            fileCallback = null;
        }
    }

    @Override
    public void onBackPressed() {
        if (web == null && back != null) { // the menu opened from Settings: back without changing anything
            String url = back;
            open();
            web.loadUrl(url);
        } else if (web != null && web.canGoBack()) web.goBack();
        else moveTaskToBack(true); // keep the server running
    }
}
