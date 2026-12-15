package app.playtrail.local;

import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;

import java.nio.charset.StandardCharsets;
import java.security.KeyStore;

import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** Passwords and API keys in the settings, encrypted (AES-GCM) with a key in the Android Keystore that cannot be read out of the phone. */
final class Secret {
    /** The settings that hold a secret. */
    static final String[] KEYS = {"password", "token", "nas_token", "cf_secret"};
    private static final String ALIAS = "playtrail-settings", MARK = "enc1:";

    static String get(SharedPreferences p, String key, String def) {
        String v = p.getString(key, null);
        if (v == null) return def;
        if (!v.startsWith(MARK)) return v; // saved before this version; migrate() encrypts it
        try {
            byte[] all = Base64.decode(v.substring(MARK.length()), Base64.NO_WRAP);
            Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
            c.init(Cipher.DECRYPT_MODE, key(), new GCMParameterSpec(128, all, 0, 12));
            return new String(c.doFinal(all, 12, all.length - 12), StandardCharsets.UTF_8);
        } catch (Exception e) {
            return def; // the key is gone (for example after a reset of the Keystore): the start menu asks again
        }
    }

    static SharedPreferences.Editor put(SharedPreferences.Editor e, String key, String value) {
        return e.putString(key, value == null ? null : encrypt(value));
    }

    /** Encrypts secrets that an earlier version saved as plain text. */
    static void migrate(SharedPreferences p) {
        SharedPreferences.Editor e = null;
        for (String k : KEYS) {
            String v = p.getString(k, null);
            if (v == null || v.startsWith(MARK)) continue;
            if (e == null) e = p.edit();
            put(e, k, v);
        }
        if (e != null) e.commit();
    }

    private static String encrypt(String value) {
        try {
            Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
            c.init(Cipher.ENCRYPT_MODE, key());
            byte[] iv = c.getIV(), ct = c.doFinal(value.getBytes(StandardCharsets.UTF_8)), all = new byte[iv.length + ct.length];
            System.arraycopy(iv, 0, all, 0, iv.length);
            System.arraycopy(ct, 0, all, iv.length, ct.length);
            return MARK + Base64.encodeToString(all, Base64.NO_WRAP);
        } catch (Exception e) {
            // shortcut: a phone whose Keystore fails keeps the secret as plain text, as before; get() reads both
            return value;
        }
    }

    private static synchronized SecretKey key() throws Exception {
        KeyStore ks = KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        if (ks.containsAlias(ALIAS)) return (SecretKey) ks.getKey(ALIAS, null);
        KeyGenerator g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        g.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build());
        return g.generateKey();
    }
}
