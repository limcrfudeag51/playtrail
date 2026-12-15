package app.playtrail.local;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.os.Build;
import android.os.IBinder;
import android.util.Log;

import java.io.File;
import java.net.InetAddress;
import java.util.Map;
import java.util.TimeZone;

/** Keeps the Playtrail Go server running as a child process, in the foreground so Android doesn't kill it. */
public class ServerService extends Service {
    static final int PORT = 4110;
    static final String RESTART = "app.playtrail.local.RESTART"; // settings changed (e.g. home network): start the server again
    private static final String TAG = "Playtrail";
    private static Process proc;
    // every start and stop runs here, one after another: a stop can take seconds, and a start must not overtake it
    private static final java.util.concurrent.ExecutorService LIFE = java.util.concurrent.Executors.newSingleThreadExecutor();
    private volatile boolean stopping;

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        NotificationManager nm = getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel("server", "Server", NotificationManager.IMPORTANCE_MIN));
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        Notification n = new Notification.Builder(this, "server")
                .setSmallIcon(android.R.drawable.ic_media_play)
                .setContentTitle(T.t("Playtrail draait", "Playtrail is running"))
                .setContentText(lan() && lanAddress(this) != null ? T.t("Ook in je netwerk: http://", "Also on your network: http://") + lanAddress(this) + ":" + PORT : T.t("Alleen op deze telefoon", "Only on this phone"))
                .setContentIntent(open)
                .setOngoing(true)
                .build();
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        } else {
            startForeground(1, n);
        }
        stopping = false;
        boolean restart = intent != null && RESTART.equals(intent.getAction());
        LIFE.execute(() -> {
            if (restart) stopServer();
            startServer();
        });
        return START_STICKY;
    }

    private void startServer() {
        if (proc != null && proc.isAlive()) return;
        String password = Secret.get(MediaListener.prefs(this), "password", null);
        if (password == null) return; // MainActivity asks for it first
        try {
            File data = new File(getFilesDir(), "data");
            data.mkdirs();
            ProcessBuilder pb = new ProcessBuilder(getApplicationInfo().nativeLibraryDir + "/libplaytrail.so", "serve");
            Map<String, String> env = pb.environment();
            env.put("PLAYTRAIL_PASSWORD", password);
            env.put("PLAYTRAIL_DATA_DIR", data.getAbsolutePath());
            env.put("PLAYTRAIL_PORT", String.valueOf(PORT));
            // only apps on this phone, unless the user opened it to the home network in the start menu
            env.put("PLAYTRAIL_HOST", lan() ? "" : "127.0.0.1");
            env.put("PLAYTRAIL_TZ", TimeZone.getDefault().getID());
            env.put("PLAYTRAIL_DNS", dnsServers());
            env.put("HOME", getFilesDir().getAbsolutePath());
            env.put("TMPDIR", getCacheDir().getAbsolutePath());
            pb.redirectErrorStream(true);
            pb.redirectOutput(new File(getFilesDir(), "server.log"));
            final Process p = pb.start();
            proc = p;
            new Thread(() -> {
                try {
                    int code = p.waitFor();
                    Log.w(TAG, "server exited with " + code);
                    if (!stopping) {
                        Thread.sleep(3000);
                        LIFE.execute(this::startServer); // crashed: start again
                    }
                } catch (InterruptedException ignored) {
                }
            }).start();
        } catch (Exception e) {
            Log.e(TAG, "cannot start server", e);
        }
    }

    private boolean lan() {
        return MediaListener.prefs(this).getBoolean("lan", false);
    }

    /** The phone's IPv4 address on the current network, for the notification. */
    static String lanAddress(android.content.Context c) {
        try {
            ConnectivityManager cm = c.getSystemService(ConnectivityManager.class);
            LinkProperties lp = cm.getLinkProperties(cm.getActiveNetwork());
            if (lp != null) for (android.net.LinkAddress la : lp.getLinkAddresses()) {
                if (la.getAddress() instanceof java.net.Inet4Address) return la.getAddress().getHostAddress();
            }
        } catch (Exception ignored) {
        }
        return null;
    }

    private String dnsServers() {
        StringBuilder sb = new StringBuilder();
        try {
            ConnectivityManager cm = getSystemService(ConnectivityManager.class);
            LinkProperties lp = cm.getLinkProperties(cm.getActiveNetwork());
            if (lp != null) {
                for (InetAddress a : lp.getDnsServers()) {
                    if (sb.length() > 0) sb.append(',');
                    sb.append(a.getHostAddress());
                }
            }
        } catch (Exception ignored) {
        }
        return sb.toString();
    }

    @Override
    public void onDestroy() {
        stopping = true;
        LIFE.execute(ServerService::stopServer);
        super.onDestroy();
    }

    /** SIGTERM and wait: the server finishes open requests and background jobs (up to 10 s) and frees the port. */
    private static void stopServer() {
        if (proc == null) return;
        proc.destroy();
        try {
            if (!proc.waitFor(12, java.util.concurrent.TimeUnit.SECONDS)) {
                proc.destroyForcibly();
                proc.waitFor(2, java.util.concurrent.TimeUnit.SECONDS);
            }
        } catch (InterruptedException ignored) {
        }
        proc = null;
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
