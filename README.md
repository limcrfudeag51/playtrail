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

### Install with Docker

1. Download or clone this repository and open a terminal in its folder.
2. Make your settings file:
   ```bash
   cp .env.example .env
   ```
3. Open `.env` and fill in `PLAYTRAIL_PASSWORD` (at least 8 characters). There is no default password; without one the app does not start.
4. Start it:
   ```bash
   docker compose up -d --build
   ```
5. Open `http://localhost:4110` and log in.

For ZimaOS, CasaOS and Runtipi, see [deploy/nas](deploy/nas/README.md).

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
