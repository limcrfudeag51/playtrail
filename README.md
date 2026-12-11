<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png">
  <img src="docs/logo-light.png" alt="Playtrail" width="400">
</picture>

_Follow the trail of everything you play._

![Self-hosted](https://img.shields.io/badge/self--hosted-c91432?style=for-the-badge)
![Go](https://img.shields.io/badge/Go-1d1d1f?style=for-the-badge&logo=go&logoColor=white)
[![Docker](https://img.shields.io/badge/Docker-1d1d1f?style=for-the-badge&logo=docker&logoColor=white)](https://github.com/limcrfudeag51/playtrail/pkgs/container/playtrail)
[![MIT license](https://img.shields.io/badge/license-MIT-1d1d1f?style=for-the-badge)](LICENSE)

</div>

I wanted an app that keeps track of all the music I listen to: one that looks as good as Apple Music, shows what I played and when, and works as well on a phone as on a computer. Playtrail is that app. It runs on your own server and collects what you play in all your music apps.

[Try the live demo](https://playtrail-demo.netlify.app). You don't need an account. The listening history is made up; the albums are real.

![The home page cut into eight diagonal strips, each in another colour theme](docs/screenshots/themes.png)

_Eight colour themes, each in light and dark._

## What it does

### Your year

The year overview shows your numbers all year round. In December, Home also offers Your year: a short story with your minutes, your top five, your summer hit, your records, the time of day you listen most, and your listening age, which Playtrail works out from the years your music came out. The last slide is a picture you can share.

![Four slides of "Your 2026": minutes listened, top 5 artists, your rhythm, and the summary to share](docs/screenshots/your-year.png)

### One history for all your apps

Playtrail collects listens from Navidrome, from ListenBrainz apps such as Pano Scrobbler, and through multi-scrobbler from Spotify, Tidal, Apple Music, Jellyfin and Plex. Each listen keeps the name of the app that played it.

```mermaid
flowchart LR
  N[Navidrome] --> P
  A[Pano Scrobbler and other<br>ListenBrainz apps] --> P
  S[Spotify, Tidal, Apple Music,<br>Jellyfin, Plex] --> M[multi-scrobbler] --> P
  F[Your old history<br>as a file] --> P
  P((Playtrail)) --> C[History and charts]
  P --> Y[Your year]
  P -. optional .-> L[Another ListenBrainz<br>server]
```

### History and charts

You see every listen, day by day, your top artists, albums and tracks for a day, a week, a month, a year or all time, how many days in a row you played music, and the hours you listen most.

![Home page: this month you listened 836 times, mostly to Daft Punk](docs/screenshots/home-dark.png)

### And also

You can import your history from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, or move a whole Koito database over. Everyone in the house can get their own account, with their own history, settings and API keys. Playtrail finds duplicate artists and tracks for you to merge, and looks up covers and artist pictures. On a phone you can install it as an app.

You don't have to sign up anywhere; Spotify keys are optional and only add pictures. Your history stays on your server. To find pictures and release years, Playtrail sends artist and album names to a few online sources, and you can [turn those off](docs/configuration.md).

## Install

Playtrail runs on any NAS or server with Docker, on Intel/AMD and 64-bit ARM: ZimaOS, CasaOS, Synology, QNAP, TrueNAS, Unraid with its Docker Compose plugin, and others.

1. On your NAS, open the screen for adding an app from a Docker Compose file. It is often called Custom install, Custom app, Project or Stack.
2. Paste this, then change the password and the time zone:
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
3. Start it and open port 4110 of your NAS in a browser, for example `http://192.168.1.100:4110`.

From a terminal, save the file as `docker-compose.yml` and run `docker compose up -d`.

Then [connect your music](docs/connecting.md).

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

Build it yourself with Go 1.27.4 or newer. Download or clone this repository, open a terminal in its folder `app` and run:

```bash
go build -o playtrail ./cmd/playtrail
```

Start it with a password of your own:

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='...' ./playtrail serve
```

</details>

## Plans

Next up are genres and a recap every month. After that come milestones, and maybe a way to compare your taste with someone else's. Missing something? [Send in your idea](https://github.com/limcrfudeag51/playtrail/issues/new?title=Idea%3A%20).

## Documentation

- [Connect your music](docs/connecting.md): Navidrome, multi-scrobbler, Apple Music, other apps, and moving from Koito
- [Configuration](docs/configuration.md): every setting
- [Users and backups](docs/managing.md): adding people, making and restoring a backup
- [Contributing](docs/CONTRIBUTING.md)
- [Security](docs/SECURITY.md): running it safely and reporting a problem

The listening history in the screenshots is made up.

MIT, see [LICENSE](LICENSE). The font Bricolage Grotesque is under the SIL Open Font License 1.1, and the Go libraries have their own licenses ([app/licenses](app/licenses)). Playtrail is not affiliated with any of the services named here.
