<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png">
  <img src="docs/logo-light.png" alt="Playtrail" width="400">
</picture>

_Follow the trail of everything you play._

[![Live Demo](https://img.shields.io/badge/live%20demo-c91432?style=for-the-badge)](https://playtrail-demo.netlify.app)
[![Release](https://img.shields.io/github/v/release/limcrfudeag51/playtrail?style=for-the-badge&color=1d1d1f)](https://github.com/limcrfudeag51/playtrail/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/limcrfudeag51/playtrail/ci.yml?branch=main&style=for-the-badge&label=CI)](https://github.com/limcrfudeag51/playtrail/actions/workflows/ci.yml)
[![AGPL-3.0 license](https://img.shields.io/badge/license-AGPL--3.0-1d1d1f?style=for-the-badge)](LICENSE)

<p>
  <a href="#install">Install</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="https://github.com/limcrfudeag51/playtrail/discussions">Discussions</a> ·
  <a href="https://github.com/limcrfudeag51/playtrail/issues/new?template=bug.yml">Report a bug</a>
</p>

</div>

Playtrail is a self-hosted music tracker that collects what you listen to across all your music apps. I built it because I wanted a listening history that looks as good as Apple Music and works just as well on a phone as on a computer.

[Try the live demo](https://playtrail-demo.netlify.app) (no account needed, made-up history with real albums).

![The home page cut into eight diagonal strips, each in another colour theme](docs/screenshots/themes.png)

_Eight colour themes, each in light and dark._

## At a glance

- **Lightweight single container:** ~10 MB Docker image with built-in SQLite, no separate database server needed.
- **Works with all your apps:** Navidrome, ListenBrainz scrobblers (like Pano Scrobbler), and Spotify, Tidal, Apple Music, Jellyfin and Plex via multi-scrobbler.
- **Easy to move over:** import history from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, or move a whole Koito database over.
- **Built for households:** separate accounts with their own history, settings and API keys.
- **Made to look and feel native:** eight colour themes (light and dark), "Playtrail Rewind" recaps, phone app support, and English + Dutch UI.

## What it does

### Playtrail Rewind

The year overview shows your numbers all year round. In December, Home also offers Playtrail Rewind: a short story with your minutes, your top five, your summer hit, your records, the time of day you listen most, and your listening age, which Playtrail works out from the years your music came out. The last slide is a picture you can share.

![Four slides of "Playtrail Rewind 2026": minutes listened, top 5 artists, your rhythm, and the summary to share](docs/screenshots/your-year.png)

### One history for all your apps

Playtrail collects listens from Navidrome, from ListenBrainz apps such as Pano Scrobbler, and through multi-scrobbler from Spotify, Tidal, Apple Music, Jellyfin and Plex. Each listen keeps the name of the app that played it.

```mermaid
flowchart LR
  N[Navidrome] --> P
  A[Pano Scrobbler and other<br>ListenBrainz apps] --> P
  S[Spotify, Tidal, Apple Music,<br>Jellyfin, Plex] --> M[multi-scrobbler] --> P
  F[Your old history<br>as a file] --> P
  P((Playtrail)) --> C[History and charts]
  P --> Y[Playtrail Rewind]
  P -. optional .-> L[Another ListenBrainz<br>server]
```

**Playtrail supported.** These apps and services are recognised and shown with their own logo: Amperfy, Apple Music, Arpeggi, Bandcamp, Deezer, Feishin, Finamp, foobar2000, Jellyfin, Kodi, Last.fm, ListenBrainz, Mopidy, multi-scrobbler, Music Assistant, Narjo, Navidrome, Pano Scrobbler, play:Sub, Plex, Plexamp, Sonora, SoundCloud, Spotify, Substreamer, Supersonic, Symfonium, Tempus, Tidal, Web Scrobbler, YouTube and YouTube Music. Other apps work too; they get a music note.

### History and charts

You see every listen, day by day, your top artists, albums and tracks for a day, a week, a month, a year or all time, how many days in a row you played music, and the hours you listen most.

![Home page: this month you listened 801 times, mostly to Daft Punk](docs/screenshots/home-dark.png)

### And also

You can import your history from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, or move a whole Koito database over. Everyone in the house can get their own account, with their own history, settings and API keys. Playtrail finds duplicate artists and tracks for you to merge, and looks up covers and artist pictures. On a phone you can install it as an app.

You don't have to sign up anywhere; Spotify keys are optional and only add pictures. Your history stays on your server. To find pictures and release years, Playtrail sends artist and album names to a few online sources, and you can [turn those off](docs/configuration.md).

## Install

Playtrail runs on Intel/AMD and 64-bit ARM servers or NAS systems (ZimaOS, CasaOS, Synology, QNAP, TrueNAS, Unraid, and others).

### Umbrel

Available in [dennysubke's community store](https://appstore.subke.cloud/) (packaged by [dennysubke](https://github.com/dennysubke)):

1. Open [the community store](https://appstore.subke.cloud/) and select **Add to Umbrel**.
2. Search for **Playtrail** on your Umbrel and install it.
3. Find your initial password under **Default credentials**.

### Docker (NAS or terminal)

1. On your NAS, open the screen for adding an app from a Docker Compose file (often called *Custom install*, *Custom app*, *Project*, or *Stack*).
2. Paste this, then change the password and time zone:
   ```yaml
   services:
     playtrail:
       image: ghcr.io/limcrfudeag51/playtrail:latest
       ports:
         - "4110:4110"
       environment:
         PLAYTRAIL_PASSWORD: "CHANGE-THIS-PASSWORD" # at least 8 characters
         PLAYTRAIL_TZ: "Europe/Amsterdam"
       volumes:
         - playtrail-data:/data
       cap_drop:
         - ALL
       security_opt:
         - no-new-privileges:true
       restart: unless-stopped

   volumes:
     playtrail-data:
   ```
3. Start it and open port `4110` of your NAS in a browser, for example `http://192.168.1.100:4110`.
   *(From a terminal: save the file as `docker-compose.yml` and run `docker compose up -d`.)*

Once Playtrail is running, [connect your music](docs/connecting.md).

<details>
<summary><b>Update</b></summary>

[Download a backup](docs/managing.md), let your NAS pull the newest image and start the app again (`docker compose pull`, then `docker compose up -d`). Your data stays.

</details>

<details>
<summary><b>Does it not work?</b></summary>

Look at the logs of the app first.

- `PLAYTRAIL_PASSWORD is missing...`: choose your own password of at least 8 characters. Write `$$` for each `$` in it.
- The port is taken: change the first number in `"4110:4110"`, for example to 4111.
- You use https or a reverse proxy: add `PLAYTRAIL_SECURE_COOKIES: "true"`.
- You want the data in a folder of your own: use `/your/folder:/data` and give user 10001 the right to write there (`chown 10001 /your/folder`).

</details>

<details>
<summary><b>Install without Docker</b></summary>

Build it yourself with Go 1.27.5 or newer. Download or clone this repository, open a terminal in its folder `app` and run:

```bash
go build -o playtrail ./cmd/playtrail
```

Start it with a password of your own:

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='...' ./playtrail serve
```

</details>

<details>
<summary><b>Android app</b></summary>

The Android app sends what you play on your phone (Spotify, YouTube Music, Tidal and more) to your Playtrail, or runs Playtrail on the phone itself. It follows your phone's language, English or Dutch. Download `playtrail.apk` from the [latest release](https://github.com/limcrfudeag51/playtrail/releases/latest) or see [android/README.md](android/README.md) for how it works.

![The Android app: the start menu, Home and the charts](docs/screenshots/android.png)

![Settings in the app: the menu with This phone under Connect, the part itself, and the app switches with Change server](docs/screenshots/android-settings.png)

</details>

## Plans

Next up are genres and a recap every month. After that come milestones, and maybe a way to compare your taste with someone else's. Missing something? [Send in your idea](https://github.com/limcrfudeag51/playtrail/issues/new?template=feature.yml) or start a thread in [Discussions](https://github.com/limcrfudeag51/playtrail/discussions).

## Documentation

- [Connect your music](docs/connecting.md): Navidrome, multi-scrobbler, Apple Music, other apps, and moving from Koito
- [Configuration](docs/configuration.md): every setting
- [Users and backups](docs/managing.md): adding people, making and restoring a backup
- [Contributing](docs/CONTRIBUTING.md)
- [Security](docs/SECURITY.md): running it safely and reporting a problem

The listening history in the screenshots is made up.

## Translations

Playtrail is available in English and Dutch. Adding another language takes a single JavaScript file (use [nl.js](app/web/static/nl.js) as a starting point and run `node app/web/nl-check.mjs` to check for missing texts). Pull requests with new languages are very welcome.

## Contributing & license

Playtrail is under the **GNU AGPL-3.0** license, see [LICENSE](LICENSE). Bug reports, pull requests, ideas and translations are all welcome (see [Contributing](docs/CONTRIBUTING.md)). If you fork Playtrail and publish or host a changed version, your changes must stay under AGPL-3.0 with credit to the project.

The fonts Bricolage Grotesque and Inter are under the SIL Open Font License 1.1, and the Go libraries have their own licenses ([app/licenses](app/licenses)). Playtrail is not affiliated with any of the services named here.
