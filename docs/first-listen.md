# Your first listen

Playtrail is running and you can sign in. In a few minutes your first song appears in your history.

This page uses Navidrome as an example. For another app, follow [Connect your music](connecting.md) at step 2. On an Android phone, the [Android app](android.md) does it all without a key.

## 1. Create a key

Open **Settings → Connections** in Playtrail. Enter a name you will recognise, such as `Navidrome`, and select **Create key**. Copy the key now, because Playtrail only shows it once.

## 2. Give the key to your music app

Add this setting to your **Navidrome** server and restart it. Use the address of your own Playtrail server.

```dotenv
ND_LISTENBRAINZ_BASEURL=http://192.168.1.100:4110/apis/listenbrainz/1/
```

Then open your personal settings in Navidrome, switch on **Scrobble to ListenBrainz** and paste the key.

## 3. Play a song

Play it through to the end. Open **History** in Playtrail and look under today's date.

Nothing there? [Test the address and the key](connecting.md#if-nothing-arrives).

## What to do next

- [Import your history](importing.md) from Spotify, Last.fm and other services, so your charts start with years of music.
- [Make a backup](updating.md#backup) once your history is complete.
- [Add the people you live with](managing.md#more-users). Everyone gets their own history.
- Put Playtrail on the home screen of your phone. On an iPhone, open it in Safari and choose **Share → Add to Home Screen**.
