<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../docs/logo-dark.png">
  <img src="../docs/logo-light.png" alt="Playtrail" width="400">
</picture>

**Playtrail for Android**

[![Download APK](https://img.shields.io/badge/download-APK-c91432?style=for-the-badge)](https://github.com/limcrfudeag51/playtrail/releases/latest)
[![Android 10+](https://img.shields.io/badge/android-10%2B-1d1d1f?style=for-the-badge)](../docs/android.md#install)
[![AGPL-3.0 license](https://img.shields.io/badge/license-AGPL--3.0-1d1d1f?style=for-the-badge)](../LICENSE)

<p>
  <a href="../docs/android.md">Guide</a> ·
  <a href="../docs/android.md#troubleshooting">Troubleshooting</a> ·
  <a href="#build-it-yourself">Build it yourself</a> ·
  <a href="#tested">Tested</a>
</p>

</div>

Track music from your Android players without signing in to each service again. Send plays to your [Playtrail server](../docs/install.md) or keep your history on the phone itself.

![Start menu, Home and Charts with fictional listening history](../docs/screenshots/android.png)

The [Android guide](../docs/android.md) covers <a id="install"></a>installing the app, recording your first play, the settings for your phone and <a id="troubleshooting"></a>troubleshooting. If <a id="if-play-protect-blocks-the-app"></a>Play Protect stops the installation, see [what you can safely do](../docs/android.md#if-play-protect-blocks-the-app).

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
| [Style sheets](assets) | `m3.css` holds the Material shapes, `m3-system.css` and `m3-playtrail.css` the two sets of colours. The fonts for the start menu are Mattone and Ronzino ([licenses](../app/licenses)). |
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
