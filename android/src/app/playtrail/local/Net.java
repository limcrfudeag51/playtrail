package app.playtrail.local;

import java.util.Locale;

/** Plain http is only allowed to your own network; a server on the internet needs https. Android's
 * network_security_config can list names but not address ranges such as 192.168.0.0/16, so the app checks it here. */
final class Net {
    /** Whether a URL may be used: https anywhere, http only to this phone or your home network. */
    static boolean allowed(String url) {
        String u = url.trim().toLowerCase(Locale.ROOT);
        if (u.startsWith("https://")) return true;
        if (!u.startsWith("http://")) return false;
        String rest = u.substring(7);
        int end = rest.length();
        for (char sep : new char[]{'/', '?', '#'}) {
            int i = rest.indexOf(sep);
            if (i >= 0 && i < end) end = i;
        }
        String auth = rest.substring(0, end);
        int at = auth.lastIndexOf('@');
        if (at >= 0) auth = auth.substring(at + 1);
        String host;
        if (auth.startsWith("[")) {
            int close = auth.indexOf(']');
            host = close > 1 ? auth.substring(1, close) : "";
        } else {
            int colon = auth.lastIndexOf(':');
            host = colon >= 0 ? auth.substring(0, colon) : auth;
        }
        return home(host);
    }

    /** This phone, an address of a home network or VPN, or a name that only exists there (nas, nas.local, nas.lan). */
    static boolean home(String host) {
        String h = host.toLowerCase(Locale.ROOT);
        if (h.isEmpty()) return false;
        if (h.equals("localhost") || h.equals("::1") || h.startsWith("fe80:") || h.matches("f[cd][0-9a-f]{2}:.*")) return true;
        String[] o = h.split("\\.");
        if (h.matches("\\d{1,3}(\\.\\d{1,3}){3}")) {
            int a = Integer.parseInt(o[0]), b = Integer.parseInt(o[1]);
            return a == 10 || a == 127 || (a == 192 && b == 168) || (a == 172 && b >= 16 && b <= 31)
                    || (a == 169 && b == 254) || (a == 100 && b >= 64 && b <= 127); // the last: Tailscale and other VPNs
        }
        if (h.contains(":")) return false; // another IPv6 address
        return o.length == 1 || h.endsWith(".local") || h.endsWith(".lan") || h.endsWith(".home.arpa") || h.endsWith(".internal");
    }
}
