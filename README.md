<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png">
  <img src="docs/logo-light.png" alt="Playtrail" width="400">
</picture>

_Follow the trail of everything you play._

![Self-hosted](https://img.shields.io/badge/self--hosted-c91432?style=for-the-badge)
![Go](https://img.shields.io/badge/Go-1d1d1f?style=for-the-badge&logo=go&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-1d1d1f?style=for-the-badge&logo=docker&logoColor=white)
[![MIT license](https://img.shields.io/badge/license-MIT-1d1d1f?style=for-the-badge)](LICENSE)

</div>

Playtrail keeps your listening history and turns it into music statistics, on your own server. It is one small Go program with a built-in web app and an SQLite database, for you alone or for everyone at home.

> You need no API keys from anyone. Spotify keys are optional and only add a source of pictures.

## Features

- 🔁 Works with anything that scrobbles to ListenBrainz: Navidrome, multi-scrobbler, Pano Scrobbler and more
- 📊 Artists, albums, tracks, history, charts, a year overview and a shareable "your year"
- 🖼️ Finds covers and artist pictures by itself
- 📂 Imports from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, and moves a whole Koito database over
- 👥 Several users, each with their own history, settings and API keys
- 🧹 Finds duplicates and lets you merge them
- 🎨 Light and dark, colour themes, and installable as an app

## Screenshots

![Home page in dark mode](docs/screenshots/home-dark.png)
![History in dark mode](docs/screenshots/history-dark.png)
![Charts in light mode](docs/screenshots/charts-light.png)

<div align="center">
  <img src="docs/screenshots/home-phone.png" alt="Home page on a phone" width="300">
</div>

_The artists and numbers in these pictures are made up._

## Installation

### On a NAS or any server with Docker

The same steps for ZimaOS, CasaOS, Runtipi, Synology, QNAP, Unraid, TrueNAS and so on, on Intel/AMD and on 64-bit ARM.

1. Open the place where your NAS lets you add your own app from a Docker Compose file. It is often called **Custom install**, **Custom app**, **Project** or **Stack**.
2. Paste this, and change the password and the time zone:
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
3. Install or start it, and open port 4110 of your NAS, for example `http://192.168.1.100:4110`.

With a terminal instead: save it as `docker-compose.yml` and run `docker compose up -d`.

**Update:** [download a backup](docs/managing.md), let your NAS pull the newest image and start the app again (`docker compose pull`, then `docker compose up -d`). Your data stays.

**Does it not work?** Look at the logs of the app first.

- `PLAYTRAIL_PASSWORD is missing...`: choose your own password of at least 8 characters. Write `$$` for each `$` in it.
- The port is taken: change the first number in `"4110:4110"`, for example to 4111.
- You use https or a reverse proxy: add `PLAYTRAIL_SECURE_COOKIES: "true"`.
- You want the data in a folder of your own: use `/your/folder:/data` and give user 10001 the right to write there (`chown 10001 /your/folder`).

### Install without Docker

On Linux you can download a program from the Releases page. Or build it yourself with Go 1.27 or newer:

```bash
go build -o playtrail ./cmd/playtrail
```

Start it with a password of your own:

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='...' ./playtrail serve
```

## Connecting your music

See [Connect your music](docs/connecting.md) for Navidrome, multi-scrobbler and other apps, and for moving from Koito. To import a history file, go to **Settings** (the cog) in the app.

## Full list of configuration options

See [Configuration](docs/configuration.md).

## Users and backups

See [Users and backups](docs/managing.md) for adding people, and for making and restoring a backup.

## Contributing

Ideas and fixes are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md). Found a security problem? See [SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE). The font Bricolage Grotesque is under the SIL Open Font License 1.1 (`licenses/`). Playtrail is not affiliated with any of the services named here.
