<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../docs/logo-dark.png">
  <img src="../docs/logo-light.png" alt="Playtrail" width="400">
</picture>

_Playtrail for Android: everything you play on your phone, on your trail._

[![Download APK](https://img.shields.io/badge/download-APK-c91432?style=for-the-badge)](https://github.com/limcrfudeag51/playtrail/releases/latest)
[![Android 10+](https://img.shields.io/badge/android-10%2B-1d1d1f?style=for-the-badge)](#install)
[![AGPL-3.0 license](https://img.shields.io/badge/license-AGPL--3.0-1d1d1f?style=for-the-badge)](../LICENSE)

<p>
  <a href="#install">Install</a> ·
  <a href="#build-it-yourself">Build it yourself</a> ·
  <a href="#tested">Tested</a>
</p>

</div>

Playtrail for Android follows what you play in Spotify and other music apps on your phone and sends it to Playtrail. I made it because Spotify on a phone had no simple way into Playtrail: no multi-scrobbler, no extra account, just one tap.

![Three screens of the app: the start menu, Home with this month's listens, and the charts](../docs/screenshots/android.png)

_The start menu, Home and the charts, in the demo with a made-up history._

## At a glance

- **One tap for Spotify:** the app reads the playing song from the media notification. No Spotify login, no API keys, no multi-scrobbler.
- **Works with your music apps:** Spotify, YouTube Music, Tidal, Deezer, Apple Music, SoundCloud, Amazon Music and TuneIn. Regular YouTube videos are never counted.
- **Your NAS or your phone:** send your listens to Playtrail on your own server, or run Playtrail on the phone itself.
- **Works behind Cloudflare Access**, and for every user on a shared server.
- **Made to feel native:** Material You colours, its own part in Settings, and English + Dutch, following your phone's language.

## What it does

### Your phone as a source

Choose **My own server** in the start menu and fill in its address and password. The app makes its own API key named `Playtrail Android` on the server, and does not keep your password. Then allow notification access, and every song you play arrives in Playtrail with the logo of the app that played it.

```mermaid
flowchart LR
  S[Spotify, YouTube Music,<br>Tidal, Deezer and more] --> N[Media notification]
  N --> A[Playtrail for Android]
  A --> P((Playtrail on your NAS))
  A -. no NAS .-> L((Playtrail on the phone))
```

A song counts after half of it (at least 30 seconds, at most 4 minutes), like Last.fm and ListenBrainz. The song that is playing shows as **Now** on Home. Without internet, listens wait on the phone and go out later.

If you are not the main user on the server, fill in your username too. If the server is behind Cloudflare Access, ask its owner for a **service token** with an Access policy set to **Service Auth**, and fill in its Client ID and Client Secret. The app sends them only to your own server.

### Playtrail on the phone itself

No NAS? Choose **On this phone**. The same Playtrail server runs on the phone, with your history stored on the phone. Turn on **Home network** in **Settings → This phone** to open it from a computer on your Wi-Fi at port 4110; it is off by default.

### Settings → This phone

![Settings in the app: the menu with This phone under Connect, the part itself, and the app switches with Change server](../docs/screenshots/android-settings.png)

Inside the app, Playtrail's own Settings get a part **This phone** under **Connect**. There you see the last song sent and when, or why it did not go through. Each app has its own switch, so you can leave out a podcast app or a radio app. You also turn on following your music, battery optimisation and **Home network** there, and **Change server** brings you back to the start menu. The app adds this part to the page itself (`assets/phone.js`), so it works with any Playtrail server, also one that is not updated. It is only there inside the app, not in a browser.

The app asks once to skip battery optimisation, so Android does not stop it in the background.

Until you have opened **Settings → This phone** once, **Listening along** in the start menu shows the same status and switches.

Press and hold the app icon and choose **Start menu** to come back to these choices. **View the demo** shows the app with a made-up history; nothing is saved.

## Install

1. On your phone, download `playtrail.apk` from the [latest release](https://github.com/limcrfudeag51/playtrail/releases/latest) and open it. Android asks once to allow installing from your browser.
2. Open Playtrail and choose how you want to use it.
3. Tap **Connect Spotify** on Home, or **Continue** in the start menu, and allow notification access for Playtrail.

It needs Android 10 or newer on a 64-bit ARM phone (almost every phone from 2019 on).

<details>
<summary><b>Does it not work?</b></summary>

Open **Settings → This phone**: it shows the last error. If Settings do not open at all, use the start menu (press and hold the app icon).

- `login page in front of the server`: the server is behind Cloudflare Access. Fill in a service token, or ask the owner to renew it.
- `wrong password (your own account on the NAS? ...)`: fill in your username.
- Nothing arrives after a few days: allow Playtrail to skip battery optimisation. Some phone brands stop background apps more strictly; see [dontkillmyapp.com](https://dontkillmyapp.com).

</details>

## Build it yourself

You need Go (see `app/go.mod`), JDK 17 and the Android SDK with build-tools 35 and platform 35. Gradle is not used. From Git Bash or any bash:

```bash
bash android/build.sh
```

The APK is `android/build/playtrail.apk`. The first build makes a signing key `android/playtrail.keystore`; it stays local and is never committed. Keep it: an update signed with another key cannot replace the installed app.

The build makes the Go server as `libplaytrail.so` for arm64 and puts it next to a small Java app with a WebView. The server code is the same as on the NAS; only these parts are Android-specific:

- `app/cmd/playtrail/dns_android.go`: Android has no `/etc/resolv.conf`, so the app passes the phone's DNS servers in `PLAYTRAIL_DNS`.
- `PLAYTRAIL_HOST` (in `serve.go`): `127.0.0.1` keeps the server on the phone private until **Home network** is on.
- The `Playtrail Android` key sends for several players, so its listens keep the player from the payload (`PhoneKeyLabel` in `lb.go`).
- Home shows **Connect Spotify** instead of the usual first step when the page runs inside the app (`window.PlaytrailAndroid`).

The app's own text is in `T.t("Dutch", "English")` calls and in `res/values*/values.xml`.

## Tested

Tested by hand on a Samsung Galaxy S25 Ultra (Android 16) with Spotify, against a Playtrail server behind Cloudflare Access as a second user:

| What | Result |
|---|---|
| Linking to a server with username, password and service token | Works; the key is made and listens arrive with the Spotify logo |
| Wrong password, missing username, service token not accepted, Cloudflare login page | Each shows its own clear message |
| Listens while the app is closed and removed from Recents | Arrive |
| Now playing | Shows as **Now** on Home |
| Status line in the start menu | Shows the last song sent and when |
| Switching Spotify off, then on | Nothing is sent while off, also not the song that is playing; sent again after |
| Battery optimisation | Asked once; after you allow it the button is gone |
| **This phone** in Settings | Shows the status; app switches, battery, notification access, home network and **Change server** call the app (in a browser with the app simulated) |
| **This phone** on a server without changes | Added by the app to the unchanged Settings page; menu, switches and refresh work |
| Phone in Dutch, app set to English | All text follows the language |
| Regular YouTube video | Not counted |

Not tested yet: the offline queue after a long time without internet, a phone restart, and other phone brands.

`go test ./...` covers the server part (`TestPhoneKeyKeepsPlayerName`). The Java app has no automated tests.
