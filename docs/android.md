# Android app

Track music from your Android players without signing in to each service again. Send plays to your [Playtrail server](install.md) or keep your history on the phone itself.

![Start menu, Home and Charts with fictional listening history](screenshots/android.png)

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

## Record your first play

1. Tap **Continue** in the start menu or **Connect Spotify** on Home.
2. Allow notification access for Playtrail. The app uses the media notification to identify the track and player.
3. Start a song in a supported music app. Look for **Now** on Home.
4. Let the track play and check **History**. A listen counts halfway through a song, with a minimum of 30 seconds and a maximum of four minutes.

Supported players include Spotify, YouTube Music, Tidal, Deezer, Apple Music, SoundCloud, Amazon Music and TuneIn. Regular YouTube videos do not count.

When connected to a server, the app creates a key named `Playtrail Android` for your account and does not keep your password. Plays wait on your phone while the server is unreachable. You do not need to configure multi-scrobbler for these phone plays.

## Manage this phone

Open **Settings → Connect → This phone** inside the Android app. This section shows the last track sent and any delivery error. The app adds it to the settings page, so it only appears inside the app. Before your first visit, **Listening along** in the start menu also shows the status and player switches.

![This phone settings, player switches and the Change server option](screenshots/android-settings.png)

- **Follow your music** turns tracking on or off. Use the individual switches to exclude a player.
- **Battery optimisation** controls background operation. Android may ask once to let Playtrail run without battery restrictions.
- **Home network** appears in local mode. Turn it on to open the displayed address on another device on your Wi-Fi. Playtrail uses port `4110`. Access from other devices is off by default.
- **Change server** returns to the start menu.

## Troubleshooting

Start with the status under **This phone**. If Settings will not open, use the app icon’s **Start menu** shortcut.

| Symptom | What to check |
| --- | --- |
| The password works in your browser but the app cannot sign in | On a shared server, enter the username for your own account. |
| A login page appears in front of Playtrail | For Cloudflare Access, ask the server owner for a service token covered by a **Service Auth** policy. Enter its Client ID and Client Secret in the app. |
| Only one player is missing | Check its switch under **This phone** and confirm the player shows a media notification. |
| Plays stop arriving after a few days | Check notification access and battery optimisation. Some manufacturers apply [additional background limits](https://dontkillmyapp.com). |

## Build it yourself

The [Android folder on GitHub](../android/README.md#build-it-yourself) explains how to build the app, how it fits together and what was tested.
