<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../docs/logo-dark.png">
  <img src="../docs/logo-light.png" alt="Playtrail" width="400">
</picture>

**Playtrail for Android**

[![Download APK](https://img.shields.io/badge/download-APK-c91432?style=for-the-badge)](https://github.com/limcrfudeag51/playtrail/releases/latest)
[![Android 10+](https://img.shields.io/badge/android-10%2B-1d1d1f?style=for-the-badge)](#install)
[![AGPL-3.0 license](https://img.shields.io/badge/license-AGPL--3.0-1d1d1f?style=for-the-badge)](../LICENSE)

<p>
  <a href="#install">Install</a> ·
  <a href="#troubleshooting">Troubleshooting</a> ·
  <a href="#build-it-yourself">Build it yourself</a> ·
  <a href="#tested">Tested</a>
</p>

</div>

Track music from your Android players without signing in to each service again. Send plays to your [Playtrail server](../README.md#install) or keep your history on the phone itself.

![Start menu, Home and Charts with fictional listening history](../docs/screenshots/android.png)

## Install

You need **Android 10 or newer** on a **64-bit ARM phone**. The app follows your phone’s language and supports English, Dutch and French.

1. Open the [latest release](https://github.com/limcrfudeag51/playtrail/releases/latest) on your phone and download `playtrail.apk` under **Assets**.
2. Open the APK. If prompted, allow your browser to install it.
3. Launch Playtrail and choose a mode from the start menu.

| Choose | What happens |
| --- | --- |
| **My own server** | Enter your server address and password. On a shared server, enter your username too. Plays go to your existing account. |
| **On this phone** | Playtrail runs locally and stores your history on the phone. No NAS required. |
| **View the demo** | Explore fictional listening history without saving plays. |

To switch later, press and hold the app icon and select **Start menu**.

### If Play Protect blocks the app

Google Play Protect can stop the installation with **App blocked to protect your device** and a warning that the app can request access to sensitive data.

**Why this may happen.** In some countries, Play Protect automatically blocks apps that you open from a browser, a messaging app or a file manager when they declare certain sensitive permissions. [Google's list](https://developers.google.com/android/play-protect/warning-dev-guidance) includes notification access. Playtrail declares it to see which track is playing in your music apps, so this is the likely reason. It has not been confirmed yet. Playtrail does not ask for the other permissions on that list: SMS and accessibility.

**What you can safely do**

1. Check that you downloaded `playtrail.apk` from the [releases page](https://github.com/limcrfudeag51/playtrail/releases) of this project. Delete copies from anywhere else.
2. Leave Play Protect on. [Google recommends this](https://support.google.com/googleplay/answer/2812853), and it checks your other apps too.
3. Have your own server? Open its address in your phone's browser to see your history. To collect plays without the app, [connect a music source to your server](../docs/connecting.md).
4. Report the block in [#14](https://github.com/limcrfudeag51/playtrail/issues/14) with your phone, Android version, country, Playtrail version and how you opened the APK. This helps to confirm the cause.

Google does not describe a way to install an app anyway after this message. The **On this phone** mode needs the app, so it is not available while the installation is blocked.

<details>
<summary>Check on a computer that the APK was built by this project</summary>

This works for the APKs of v0.6.0-beta.4 and later betas. With the [GitHub CLI](https://cli.github.com) installed and signed in, run this in the folder with the download:

```bash
gh attestation verify playtrail.apk -R limcrfudeag51/playtrail
```

This confirms where the file comes from. It does not change what Play Protect decides.

</details>

## Record your first play

1. Tap **Continue** in the start menu or **Connect Spotify** on Home.
2. Allow notification access for Playtrail. The app uses the media notification to identify the track and player.
3. Start a song in a supported music app. Look for **Now** on Home.
4. Let the track play and check **History**. A listen counts halfway through a song, with a minimum of 30 seconds and a maximum of four minutes.

Supported players include Spotify, YouTube Music, Tidal, Deezer, Apple Music, SoundCloud, Amazon Music and TuneIn. Regular YouTube videos do not count.

When connected to your own server, the app creates a key named `ListenBrainz` for your account and does not keep your password. Plays wait on your phone while the server is unreachable. You do not need to configure multi-scrobbler for these phone plays.

## Manage this phone

Open **Settings → This phone** inside the Android app. This section shows the last track sent and any delivery error. The app adds it to the settings page, so it only appears inside the app. Before your first visit, **Listening along** in the start menu also shows the status and player switches.

![This phone settings, player switches and the Change server option](../docs/screenshots/android-settings.png)

- **Follow your music** turns tracking on or off. Use the individual switches to exclude a player.
- **Battery optimisation** controls background operation. Android may ask once to let Playtrail run without battery restrictions.
- **Home network** appears in local mode. Turn it on to open the displayed address on another device on your Wi-Fi. Playtrail uses port `4110`. Access from other devices is off by default.
- **Change server** returns to the start menu.

The app uses your phone’s own colours. Turn off **System colours** under **Settings → Display** to use Playtrail’s colours and themes instead.

## Troubleshooting

Start with the status under **This phone**. If Settings will not open, use the app icon’s **Start menu** shortcut.

| Symptom | What to check |
| --- | --- |
| The password works in your browser but the app cannot sign in | On a shared server, enter the username for your own account. |
| A login page appears in front of Playtrail | For Cloudflare Access, ask the server owner for a service token covered by a **Service Auth** policy. Enter its Client ID and Client Secret in the app. |
| Play Protect blocks the installation | See [If Play Protect blocks the app](#if-play-protect-blocks-the-app). |
| Only one player is missing | Check its switch under **This phone** and confirm the player shows a media notification. |
| Plays stop arriving after a few days | Check notification access and battery optimisation. Some manufacturers apply [additional background limits](https://dontkillmyapp.com). |

## Build it yourself

Install the Go version specified in [go.mod](../app/go.mod), JDK 17 and the Android SDK with platform 35 and build-tools 35. Set `ANDROID_HOME` to your SDK directory. Run this from the repository root in Bash or Git Bash.

```bash
bash android/build.sh
```

The output is `android/build/playtrail.apk`. Keep the signing key generated at `android/playtrail.keystore` private and backed up. Future builds need the same signing key to update an installed copy.

<details>
<summary>How the Android build fits together</summary>

The [build script](build.sh) packages the arm64 Go server as `libplaytrail.so` alongside a Java WebView app. It runs without Gradle.

| Component | Role |
| --- | --- |
| [Android DNS](../app/cmd/playtrail/dns_android.go) | Reads the phone’s DNS servers from `PLAYTRAIL_DNS`. |
| [Server startup](../app/cmd/playtrail/serve.go) | Uses `PLAYTRAIL_HOST` to keep the local server on `127.0.0.1` until home network access is enabled. |
| [ListenBrainz receiver](../app/internal/server/lb.go) | Preserves the original player name for plays sent by the Android key. |
| [Style sheets](assets) | `m3.css` holds the Material shapes, `m3-system.css` and `m3-playtrail.css` the two sets of colours. The fonts for the start menu are Inter and Bricolage Grotesque ([licenses](../app/licenses)). |
| [Phone settings](assets/phone.js) | Adds the Android controls to Settings. Home uses `window.PlaytrailAndroid` to show **Connect Spotify**. |

Native strings use `T.t("Dutch", "English")`, with the French for each English text in [T.java](src/app/playtrail/local/T.java), and the XML resources in `res/values*`.

</details>

## Tested

The following results are from an earlier manual test with Spotify on a Samsung Galaxy S25 Ultra running Android 16. The test used a second account on a server behind Cloudflare Access.

| Check | Observed result |
| --- | --- |
| Sign-in and delivery | A key was created and Spotify plays appeared with the correct logo. |
| Incorrect credentials or Cloudflare login page | The app displayed a message for each case, including a missing username and a rejected service token. |
| Closed app, including removal from Recents | Plays still arrived. Home showed **Now** during playback. |
| Start menu and battery settings | The status showed the last track and time. The battery prompt disappeared after approval. |
| Spotify switch | Turning it off excluded the current song. Tracking resumed after turning it back on. |
| Language and video playback | The English app setting worked on a Dutch phone. Regular YouTube videos were ignored. |

The **This phone** controls were also checked in a browser simulating the app, including the menu, status refresh, permissions, player switches and server changes on an existing installation.

Long offline periods, phone restarts and other manufacturers still need device testing. The build runs [NetTest](test/app/playtrail/local/NetTest.java) for server addresses. The Go test `TestPhoneKeyKeepsPlayerName` covers player attribution.
