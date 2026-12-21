# Playtrail

Keep your listening history on your own server. See which albums you return to, find the song you played last weekend and compare your most played artists across music apps.

![Playtrail Home with a listening calendar and top artists and tracks](https://raw.githubusercontent.com/limcrfudeag51/playtrail/main/docs/screenshots/home-dark.png)

## Connect your music

| Source | How it works |
| --- | --- |
| Navidrome or Pano Scrobbler | Send listens to Playtrail using the ListenBrainz protocol. |
| Spotify, Tidal, Apple Music, Jellyfin or Plex | Forward plays through multi-scrobbler. |
| Android music players | Use the [Playtrail Android app](https://github.com/limcrfudeag51/playtrail/tree/main/android). |
| ListenBrainz, Last.fm, Spotify, Maloja or Tidal files | Import past plays from Settings. |
| Koito | Migrate your database using the [migration guide](https://github.com/limcrfudeag51/playtrail/blob/main/docs/connecting.md#moving-from-koito). |

## After installing

1. Sign in with the password you chose in Runtipi.
2. Follow the [connection guide](https://github.com/limcrfudeag51/playtrail/blob/main/docs/connecting.md) for your player or open **Settings → Import**.
3. Open **History** to check your plays. Choose **Charts** for your top artists, albums and tracks, or **Year overview** to compare years.

Each person can have their own account, history and settings. The interface supports English, Dutch and French, with eight colour themes in light and dark.

![Playtrail Home in eight colour themes](https://raw.githubusercontent.com/limcrfudeag51/playtrail/main/docs/screenshots/themes.png)

## Privacy and backups

Your history is stored on your server. Online artwork and release year lookups can send artist and album names to external providers. See [configuration options](https://github.com/limcrfudeag51/playtrail/blob/main/docs/configuration.md) to turn individual sources off.

Before updating, have each user open **Settings → Backup → Download backup** and keep the ZIP somewhere safe.

[Source code and documentation](https://github.com/limcrfudeag51/playtrail)
