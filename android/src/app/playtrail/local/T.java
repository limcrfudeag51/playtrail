package app.playtrail.local;

import java.util.HashMap;
import java.util.Locale;
import java.util.Map;

/** The app's own text: Dutch on a Dutch phone, French on a French phone, English everywhere else. */
final class T {
    static boolean nl() {
        return "nl".equals(Locale.getDefault().getLanguage());
    }

    static boolean fr() {
        return "fr".equals(Locale.getDefault().getLanguage());
    }

    static String t(String nl, String en) {
        if (nl()) return nl;
        String fr = fr() ? FR.get(en) : null;
        return fr != null ? fr : en; // no French yet: English
    }

    /** French for the English text, like fr.js in the web app. */
    private static final Map<String, String> FR = new HashMap<>();

    static {
        // MainActivity
        FR.put("So following your music keeps working when you do not open the app for a while", "Pour que Playtrail continue de suivre ta musique même si tu n’ouvres pas l’app pendant un moment");
        FR.put("Not reachable: ", "Injoignable : ");
        FR.put("Linking failed: ", "Échec de l’association : ");
        FR.put("Spotify is connected. What you play shows up here by itself.", "Spotify est connecté. Ce que tu écoutes apparaît ici automatiquement.");
        FR.put("Turn on Playtrail to follow your music", "Active Playtrail pour suivre ta musique");
        FR.put("Saved in Downloads: ", "Enregistré dans Téléchargements : ");
        FR.put("Saving failed", "Échec de l’enregistrement");
        FR.put("Saving failed: ", "Échec de l’enregistrement : ");
        // MediaListener
        FR.put("login page in front of the server (Cloudflare token expired?)", "page de connexion devant le serveur (jeton Cloudflare expiré ?)");
        FR.put("API key refused", "clé API refusée");
        FR.put("server returned ", "le serveur a renvoyé ");
        FR.put("not reachable", "injoignable");
        FR.put("Nothing sent yet", "Rien envoyé pour l’instant");
        FR.put("Last sent: ", "Dernier envoi : ");
        FR.put(" waiting", " en attente");
        FR.put(" · last try: ", " · dernière tentative : ");
        FR.put("there is a login page in front of your server (Cloudflare Access?): fill in a service token", "il y a une page de connexion devant ton serveur (Cloudflare Access ?) : saisis un service token");
        FR.put("the service token is not accepted", "le service token n’est pas accepté");
        FR.put("wrong password (your own account on the NAS? fill in your username)", "mot de passe incorrect (ton propre compte sur le NAS ? saisis ton nom d’utilisateur)");
        FR.put("wrong username or password", "nom d’utilisateur ou mot de passe incorrect");
        FR.put("this account uses two-step login: type the code from your authenticator app right behind your password", "ce compte utilise la connexion en deux étapes : saisis le code de ton app d’authentification juste après ton mot de passe");
        FR.put("too many tries, try again in a minute", "trop de tentatives, réessaie dans une minute");
        FR.put("login failed (", "échec de la connexion (");
        FR.put("making the key failed (", "échec de la création de la clé (");
        // ServerService
        FR.put("Playtrail is running", "Playtrail est en marche");
        FR.put("Also on your network: http://", "Aussi sur ton réseau : http://");
        FR.put("Only on this phone", "Uniquement sur ce téléphone");
        // StartMenu
        FR.put("Welcome to Playtrail", "Bienvenue dans Playtrail");
        FR.put("Choose how you want to use Playtrail. You can change this later: press and hold the app icon and choose Start menu.", "Choisis comment tu veux utiliser Playtrail. Tu pourras changer plus tard : appuie longuement sur l’icône de l’app et choisis Menu de démarrage.");
        FR.put("Password (at least 8 characters)", "Mot de passe (8 caractères minimum)");
        FR.put("New password (empty = keep)", "Nouveau mot de passe (vide = conserver)");
        FR.put("On this phone", "Sur ce téléphone");
        FR.put("The server runs on your phone, no NAS needed. Spotify and other music apps are followed by themselves.", "Le serveur fonctionne sur ton téléphone, sans NAS. Spotify et les autres apps de musique sont suivis automatiquement.");
        FR.put("Address, e.g. http://192.168.1.100:4110", "Adresse, p. ex. http://192.168.1.100:4110");
        FR.put("Username on your NAS (empty = main user)", "Nom d’utilisateur sur ton NAS (vide = utilisateur principal)");
        FR.put("Phone is linked (password = link again)", "Téléphone associé (mot de passe = associer à nouveau)");
        FR.put("Password of your NAS (optional)", "Mot de passe de ton NAS (facultatif)");
        FR.put("Cloudflare Access Client ID (optional)", "Client ID Cloudflare Access (facultatif)");
        FR.put("Client Secret (optional)", "Client Secret (facultatif)");
        FR.put("Client Secret is set (empty = keep)", "Client Secret défini (vide = conserver)");
        FR.put("With the password your phone becomes a source: what you play in Spotify and other music apps shows up on your NAS. "
                + "The app makes an API key \"" + MediaListener.NAS_KEY_LABEL + "\" there; the password itself is not stored.",
                "Avec le mot de passe, ton téléphone devient une source : ce que tu écoutes dans Spotify et les autres apps de musique apparaît sur ton NAS. "
                + "L’app y crée une clé API « " + MediaListener.NAS_KEY_LABEL + " » ; le mot de passe lui-même n’est pas conservé.");
        FR.put("My own server", "Mon propre serveur");
        FR.put("You already run Playtrail on a NAS or server. The app opens it.", "Tu utilises déjà Playtrail sur un NAS ou un serveur. L’app l’ouvre.");
        FR.put("View the demo", "Voir la démo");
        FR.put("Look around with a made-up listening history. Nothing is saved.", "Explore l’app avec un historique d’écoute fictif. Rien n’est enregistré.");
        FR.put("Continue", "Continuer");
        FR.put("Fill in an address", "Saisis une adresse");
        FR.put("Use https:// for a server outside your home network, or your password and key go over the internet unencrypted", "Utilise https:// pour un serveur hors de ton réseau domestique, sinon ton mot de passe et ta clé circulent sur Internet sans chiffrement");
        FR.put("Fill in the Client Secret too", "Saisis aussi le Client Secret");
        FR.put("Linking with your server…", "Association avec ton serveur…");
        FR.put("Linked: your phone is now a source for your NAS", "Associé : ton téléphone est maintenant une source pour ton NAS");
        FR.put("Listening along", "Suivi de ta musique");
        FR.put("Android may stop following your music if you do not open the app for a few days.", "Android peut arrêter de suivre ta musique si tu n’ouvres pas l’app pendant quelques jours.");
        FR.put("Turn off battery optimisation for Playtrail", "Désactiver l’optimisation de la batterie pour Playtrail");
        FR.put("These apps count:", "Apps prises en compte :");
        FR.put("At least 8 characters", "8 caractères minimum");
        FR.put("Password too easy, choose another", "Mot de passe trop simple, choisis-en un autre");
    }
}
