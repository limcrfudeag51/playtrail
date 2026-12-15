package app.playtrail.local;

/** Run by build.sh: which addresses may use plain http. */
public final class NetTest {
    public static void main(String[] args) {
        String[] yes = {"https://playtrail.example.com/", "http://127.0.0.1:4110/", "http://localhost:4110", "http://192.168.1.100:4110/",
                "http://10.0.0.5/", "http://172.20.1.2:8080/", "http://100.101.102.103:4110/", "http://nas:4110/", "http://nas.local/",
                "http://diskstation.lan:5000/", "http://[fd12:3456::1]:4110/", "http://[::1]/", "HTTP://192.168.1.100"};
        String[] no = {"http://playtrail.example.com/", "http://8.8.8.8/", "http://172.32.0.1/", "http://192.169.1.1/",
                "http://[2001:db8::1]/", "http://192.168.1.100.example.com/", "ftp://192.168.1.100/", "http://", "http://user@example.com/"};
        int bad = 0;
        for (String u : yes) if (!Net.allowed(u)) { System.err.println("should be allowed: " + u); bad++; }
        for (String u : no) if (Net.allowed(u)) { System.err.println("should be refused: " + u); bad++; }
        if (bad > 0) System.exit(1);
        System.out.println("NetTest: " + (yes.length + no.length) + " addresses ok");
    }
}
