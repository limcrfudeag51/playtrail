package app.playtrail.local;

import android.app.Activity;
import android.app.NotificationManager;
import android.content.ComponentName;
import android.content.Intent;
import android.net.Uri;
import android.content.SharedPreferences;
import android.content.res.ColorStateList;
import android.graphics.drawable.StateListDrawable;
import android.text.InputType;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import java.util.Arrays;
import java.util.Locale;

/** First-run menu in Material 3: run the server on this phone, use your own server (NAS), or look at the demo. */
final class StartMenu {
    static final String LOCAL = "local", REMOTE = "remote", DEMO = "demo";

    private final Activity a;
    private final M3 m;
    private final SharedPreferences prefs;
    private final Runnable done;
    private final LinearLayout[] cards = new LinearLayout[3];
    private final View[] extras = new View[3];
    private int sel;
    private EditText pw, url, nasUser, nasPw, cfId, cfSecret;

    StartMenu(Activity a, M3 m, Runnable done) {
        this.a = a;
        this.m = m;
        this.done = done;
        prefs = MediaListener.prefs(a);
    }

    View build() {
        String mode = prefs.getString("mode", LOCAL);
        sel = REMOTE.equals(mode) ? 1 : DEMO.equals(mode) ? 2 : 0;

        LinearLayout col = new LinearLayout(a);
        col.setOrientation(LinearLayout.VERTICAL);
        col.setPadding(m.px(24), m.px(40), m.px(24), m.px(24));

        ImageView logo = new ImageView(a);
        logo.setImageResource(a.getApplicationInfo().icon); // no generated R class in this Gradle-free build
        logo.setBackground(m.shape(0, 14, 0, 0)); // the icon has square white corners: clip them round
        logo.setClipToOutline(true);
        col.addView(logo, new LinearLayout.LayoutParams(m.px(56), m.px(56)));
        col.addView(text(T.t("Welkom bij Playtrail", "Welcome to Playtrail"), 32, m.c("on_surface"), false), margins(0, 24, 0, 8));
        col.addView(text(T.t("Kies hoe je Playtrail wilt gebruiken. Je kunt dit later wijzigen: houd het app-icoon ingedrukt en kies Startmenu.",
                "Choose how you want to use Playtrail. You can change this later: press and hold the app icon and choose Start menu."),
                16, m.c("on_surface_variant"), false), margins(0, 0, 0, 24));

        // 1: server on this phone
        LinearLayout localExtra = column();
        pw = field(prefs.getString("password", null) == null ? T.t("Wachtwoord (minimaal 8 tekens)", "Password (at least 8 characters)") : T.t("Nieuw wachtwoord (leeg = houden)", "New password (empty = keep)"),
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        localExtra.addView(pw, margins(0, 16, 0, 0));
        col.addView(card(0, T.t("Op deze telefoon", "On this phone"), T.t("De server draait op je telefoon, geen NAS nodig. Spotify en andere muziek-apps luisteren vanzelf mee.",
                "The server runs on your phone, no NAS needed. Spotify and other music apps are followed by themselves."), localExtra));

        // 2: own server
        LinearLayout remoteExtra = column();
        url = field(T.t("Adres, bijv. http://192.168.1.100:4110", "Address, e.g. http://192.168.1.100:4110"), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        url.setText(prefs.getString("url", ""));
        remoteExtra.addView(url, margins(0, 16, 0, 0));
        boolean linked = MediaListener.target(a) != null && REMOTE.equals(MediaListener.mode(a));
        nasUser = field(T.t("Gebruikersnaam op je NAS (leeg = hoofdgebruiker)", "Username on your NAS (empty = main user)"), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        nasUser.setText(prefs.getString("nas_user", ""));
        remoteExtra.addView(nasUser, margins(0, 12, 0, 0));
        nasPw = field(linked ? T.t("Telefoon is gekoppeld (wachtwoord = opnieuw koppelen)", "Phone is linked (password = link again)") : T.t("Wachtwoord van je NAS (optioneel)", "Password of your NAS (optional)"),
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        remoteExtra.addView(nasPw, margins(0, 12, 0, 0));
        // only for a server behind Cloudflare Access: a login page there would stop the app
        cfId = field(T.t("Cloudflare Access Client ID (optioneel)", "Cloudflare Access Client ID (optional)"), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        cfId.setText(prefs.getString("cf_id", ""));
        remoteExtra.addView(cfId, margins(0, 12, 0, 0));
        cfSecret = field(Secret.get(prefs, "cf_secret", "").isEmpty() ? T.t("Client Secret (optioneel)", "Client Secret (optional)") : T.t("Client Secret is ingesteld (leeg = houden)", "Client Secret is set (empty = keep)"),
                InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        remoteExtra.addView(cfSecret, margins(0, 12, 0, 0));
        remoteExtra.addView(text(T.t("Met het wachtwoord wordt je telefoon een bron: wat je in Spotify en andere muziek-apps afspeelt, komt op je NAS. "
                + "De app maakt daar een API-sleutel \"" + MediaListener.NAS_KEY_LABEL + "\" aan; het wachtwoord zelf wordt niet bewaard.",
                "With the password your phone becomes a source: what you play in Spotify and other music apps shows up on your NAS. "
                + "The app makes an API key \"" + MediaListener.NAS_KEY_LABEL + "\" there; the password itself is not stored."),
                13, m.c("on_surface_variant"), false), margins(0, 4, 0, 0));
        col.addView(card(1, T.t("Mijn eigen server", "My own server"), T.t("Je draait Playtrail al op een NAS of server. De app opent die.", "You already run Playtrail on a NAS or server. The app opens it."), remoteExtra), margins(0, 12, 0, 0));

        // 3: demo
        col.addView(card(2, T.t("Demo bekijken", "View the demo"), T.t("Rondkijken met een verzonnen luistergeschiedenis. Er wordt niets opgeslagen.", "Look around with a made-up listening history. Nothing is saved."), null), margins(0, 12, 0, 0));

        Button go = new Button(a);
        go.setText(T.t("Doorgaan", "Continue"));
        go.setAllCaps(false);
        go.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        go.setTypeface(m.medium);
        go.setTextColor(m.c("on_primary"));
        go.setBackground(m.shape(m.c("primary"), 20, 0, 0));
        go.setStateListAnimator(null);
        go.setOnClickListener(v -> save());
        LinearLayout.LayoutParams gp = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, m.px(48));
        gp.topMargin = m.px(28);
        col.addView(go, gp);

        if (!DEMO.equals(mode) && !prefs.getBoolean("web_phone", false)) col.addView(listening(), margins(0, 32, 0, 0));

        select(sel);
        ScrollView sv = new ScrollView(a);
        sv.setBackgroundColor(m.c("surface"));
        sv.setFillViewport(true);
        sv.addView(col);
        return sv;
    }

    private View card(int i, String title, String body, View extra) {
        LinearLayout c = column();
        c.setPadding(m.px(16), m.px(16), m.px(16), m.px(16));
        c.addView(text(title, 18, m.c("on_surface"), true));
        c.addView(text(body, 14, m.c("on_surface_variant"), false), margins(0, 4, 0, 0));
        if (extra != null) c.addView(extra);
        c.setClickable(true);
        c.setFocusable(true);
        c.setOnClickListener(v -> select(i));
        cards[i] = c;
        extras[i] = extra;
        return c;
    }

    private void select(int i) {
        sel = i;
        for (int k = 0; k < cards.length; k++) {
            boolean on = k == i;
            // selected: tonal fill and a primary outline, like an M3 selected card
            cards[k].setBackground(on ? m.shape(m.c("secondary_container"), 12, m.c("primary"), 2)
                    : m.shape(m.c("surface_container_low"), 12, m.c("outline_variant"), 1));
            if (extras[k] != null) extras[k].setVisibility(on ? View.VISIBLE : View.GONE);
        }
    }

    private void save() {
        SharedPreferences.Editor e = prefs.edit();
        if (sel == 0) {
            String p = pw.getText().toString();
            boolean have = prefs.getString("password", null) != null;
            if (!(p.isEmpty() && have)) {
                String err = passwordProblem(p);
                if (err != null) {
                    pw.setError(err);
                    return;
                }
                Secret.put(e, "password", p);
            }
            e.putString("mode", LOCAL);
        } else if (sel == 1) {
            String u = url.getText().toString().trim();
            String low = u.toLowerCase(Locale.ROOT);
            if (!low.startsWith("http://") && !low.startsWith("https://")) u = "http://" + u;
            String hostPart = u.substring(u.indexOf("://") + 3);
            int slash = hostPart.indexOf('/');
            if (slash >= 0) hostPart = hostPart.substring(0, slash);
            if (hostPart.isEmpty() || u.indexOf(' ') >= 0 || u.indexOf('\t') >= 0 || u.indexOf('\n') >= 0) {
                url.setError(T.t("Vul een adres in", "Fill in an address"));
                return;
            }
            if (!u.endsWith("/")) u += "/";
            if (!Net.allowed(u)) {
                url.setError(T.t("Gebruik https:// voor een server buiten je thuisnetwerk, anders gaan je wachtwoord en sleutel onversleuteld over internet",
                        "Use https:// for a server outside your home network, or your password and key go over the internet unencrypted"));
                return;
            }
            String id = cfId.getText().toString().trim(), secret = cfSecret.getText().toString().trim();
            if (secret.isEmpty()) secret = Secret.get(prefs, "cf_secret", "");
            if (id.isEmpty()) secret = ""; // no ID: no service token at all
            if (!id.isEmpty() && secret.isEmpty()) {
                cfSecret.setError(T.t("Vul ook het Client Secret in", "Fill in the Client Secret too"));
                return;
            }
            Secret.put(prefs.edit().putString("cf_id", id), "cf_secret", secret).apply();
            String nas = nasPw.getText().toString();
            if (!nas.isEmpty()) {
                String user = nasUser.getText().toString().trim();
                prefs.edit().putString("nas_user", user).apply();
                linkNas(u, user, nas, MediaListener.cfHeaders(id, secret)); // saves and continues once the key is made
                return;
            }
            e.putString("mode", REMOTE).putString("url", u);
        } else {
            e.putString("mode", DEMO);
        }
        e.apply();
        finish();
    }

    private void finish() {
        a.stopService(new Intent(a, ServerService.class)); // restarted with the new settings, or not at all
        done.run();
    }

    /** Makes the API key on your own server, so this phone becomes a source there; then asks for notification access. */
    private void linkNas(String u, String user, String password, java.util.Map<String, String> cf) {
        Toast.makeText(a, T.t("Koppelen met je server…", "Linking with your server…"), Toast.LENGTH_SHORT).show();
        new Thread(() -> {
            try {
                String tok = MediaListener.makeToken(u.replaceAll("/+$", ""), user, password, MediaListener.NAS_KEY_LABEL, cf);
                Secret.put(prefs.edit().putString("mode", REMOTE).putString("url", u), "nas_token", tok).putString("nas_token_url", u).commit();
                a.runOnUiThread(() -> {
                    ComponentName cn = new ComponentName(a, MediaListener.class);
                    if (!a.getSystemService(NotificationManager.class).isNotificationListenerAccessGranted(cn)) {
                        Toast.makeText(a, T.t("Zet Playtrail aan om mee te luisteren", "Turn on Playtrail to follow your music"), Toast.LENGTH_LONG).show();
                        a.startActivity(new Intent(android.provider.Settings.ACTION_NOTIFICATION_LISTENER_DETAIL_SETTINGS)
                                .putExtra(android.provider.Settings.EXTRA_NOTIFICATION_LISTENER_COMPONENT_NAME, cn.flattenToString()));
                    } else {
                        Toast.makeText(a, T.t("Gekoppeld: je telefoon is nu een bron voor je NAS", "Linked: your phone is now a source for your NAS"), Toast.LENGTH_LONG).show();
                    }
                    finish();
                });
            } catch (Exception ex) {
                a.runOnUiThread(() -> nasPw.setError(T.t("Koppelen mislukt: ", "Linking failed: ") + ex.getMessage()));
            }
        }).start();
    }

    /** Status, battery and which apps count, until Settings → This phone has been opened once. */
    private View listening() {
        LinearLayout c = column();
        c.setPadding(m.px(16), m.px(16), m.px(16), m.px(8));
        c.setBackground(m.shape(m.c("surface_container"), 16, m.c("outline_variant"), 1));
        c.addView(text(T.t("Meeluisteren", "Listening along"), 22, m.c("on_surface"), false));
        c.addView(text(MediaListener.status(a), 14, m.c(a.getSharedPreferences("cfg", 0).contains("st_err") ? "error" : "on_surface_variant"), false), margins(0, 8, 0, 0));
        if (!batteryOk(a)) {
            c.addView(text(T.t("Android kan het meeluisteren stilleggen als je de app een paar dagen niet opent.", "Android may stop following your music if you do not open the app for a few days."), 14, m.c("on_surface_variant"), false), margins(0, 12, 0, 0));
            c.addView(textButton(T.t("Batterijbeheer uitzetten voor Playtrail", "Turn off battery optimisation for Playtrail"), v -> askBattery(a)));
        }
        c.addView(text(T.t("Deze apps tellen mee:", "These apps count:"), 14, m.c("on_surface_variant"), false), margins(0, 12, 0, 0));
        for (String app : new java.util.TreeSet<>(MediaListener.APPS.values())) {
            Switch s = new Switch(a);
            s.setText(app);
            s.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
            s.setTypeface(m.text);
            s.setTextColor(m.c("on_surface"));
            s.setThumbTintList(stateColors(m.c("on_primary"), m.c("outline")));
            s.setTrackTintList(stateColors(m.c("primary"), m.c("outline_variant")));
            s.setMinHeight(m.px(48));
            s.setChecked(MediaListener.appOn(a, app));
            s.setOnCheckedChangeListener((b, on) -> {
                java.util.Set<String> off = new java.util.HashSet<>(prefs.getStringSet("apps_off", java.util.Collections.emptySet()));
                if (on) off.remove(app);
                else off.add(app);
                prefs.edit().putStringSet("apps_off", off).apply();
            });
            c.addView(s);
        }
        return c;
    }

    static boolean batteryOk(android.content.Context c) {
        return c.getSystemService(android.os.PowerManager.class).isIgnoringBatteryOptimizations(c.getPackageName());
    }

    /** Android's own yes/no dialog; the user decides. */
    static void askBattery(android.app.Activity a) {
        try {
            a.startActivity(new Intent(android.provider.Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + a.getPackageName())));
        } catch (Exception e) {
            a.startActivity(new Intent(android.provider.Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
        }
    }

    private View textButton(String label, View.OnClickListener click) {
        TextView b = text(label, 14, m.link(), true);
        b.setPadding(0, m.px(12), 0, m.px(12));
        b.setOnClickListener(click);
        return b;
    }

    /** Same rules as isWeakPassword in internal/server/config.go: the server refuses to start otherwise. */
    static String passwordProblem(String p) {
        if (p.length() < 8) return T.t("Minimaal 8 tekens", "At least 8 characters");
        if (Arrays.asList("change-this-password", "changeme", "password", "wachtwoord", "12345678", "123456789",
                "admin123", "qwerty123").contains(p.trim().toLowerCase(Locale.ROOT))) return T.t("Te makkelijk wachtwoord, kies een ander", "Password too easy, choose another");
        return null;
    }

    private EditText field(String hint, int type) {
        EditText f = new EditText(a);
        f.setHint(hint);
        f.setSingleLine(true); // before setInputType: it would reset a password field to visible text
        f.setInputType(type);
        f.setTypeface(m.text); // after setInputType: a password field gets typewriter letters otherwise
        f.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
        f.setTextColor(m.c("on_surface"));
        f.setHintTextColor(m.c("on_surface_variant"));
        f.setPadding(m.px(16), 0, m.px(16), 0);
        f.setMinHeight(m.px(56));
        // M3 outlined text field: 1dp outline, 2dp primary while focused
        StateListDrawable bg = new StateListDrawable();
        bg.addState(new int[]{android.R.attr.state_focused}, m.shape(0, 4, m.c("primary"), 2));
        bg.addState(new int[]{}, m.shape(0, 4, m.c("outline"), 1));
        f.setBackground(bg);
        return f;
    }

    private TextView text(String s, float sp, int color, boolean medium) {
        TextView t = new TextView(a);
        t.setText(s);
        boolean title = sp >= 22; // Mattone is wide and has tall lines: a little smaller and closer
        t.setTextSize(TypedValue.COMPLEX_UNIT_SP, title ? sp * .86f : sp);
        t.setTextColor(color);
        t.setLineSpacing(0, title ? .85f : 1.15f);
        t.setTypeface(title ? m.display : medium ? m.medium : m.text);
        if (title) t.setLetterSpacing(-.035f);
        t.setGravity(Gravity.START);
        return t;
    }

    private LinearLayout column() {
        LinearLayout l = new LinearLayout(a);
        l.setOrientation(LinearLayout.VERTICAL);
        return l;
    }

    private LinearLayout.LayoutParams margins(int l, int t, int r, int b) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        p.setMargins(m.px(l), m.px(t), m.px(r), m.px(b));
        return p;
    }

    private static ColorStateList stateColors(int on, int off) {
        return new ColorStateList(new int[][]{{android.R.attr.state_checked}, {}}, new int[]{on, off});
    }
}
