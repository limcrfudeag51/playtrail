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

I wanted my own app that keeps track of all the music I listen to. One that looks as nice as Apple Music, clearly shows what I played and when, and is just as easy to use on a phone as on a computer.

So I made Playtrail. It runs on your own server and collects what you play in all your music apps.

**[Try the live demo →](https://playtrail-demo.netlify.app)** No account needed. The listening is made up, the albums are real.

![The home page cut into eight diagonal strips, each in another colour theme](docs/screenshots/themes.png)

_One page, eight colour themes. Each comes in light and dark._

## Side A: what you get

| | Track | |
| ---: | --- | --- |
| **A1** | [Your year](#a1-your-year) | Your own year in music, as a story you can share |
| **A2** | [The trail of a song](#a2-the-trail-of-a-song) | One history for all your music apps |
| **A3** | [Your numbers](#a3-your-numbers) | History, charts and streaks |
| **A4** | [Bonus tracks](#a4-bonus-tracks) | Imports, more users and cleaning up |

### A1. Your year

Why wait until December? Open your year whenever you like: your minutes, your top five, your summer hit, your records. Are you a night owl or an early bird? And how old is your taste? Playtrail works out your _listening age_ from the years your music came out.

![Four slides of "Your 2026": minutes listened, top 5 artists, your rhythm, and the summary to share](docs/screenshots/your-year.png)

### A2. The trail of a song

You listen here, there and everywhere. Playtrail keeps it all in one place, and remembers which app played it.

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

### A3. Your numbers

Every listen, day by day. See your favourites for a day, a week, a month, a year or all time, how many days in a row you played music, and when you listen most.

![Home page: this month you listened 254 times, mostly to Juno & the Tides](docs/screenshots/home-dark.png)

### A4. Bonus tracks

- **Bring your past along.** Import from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, or move a whole Koito database over.
- **Share the house.** Everyone gets their own history, settings and API keys.
- **Tidy up.** Find duplicates and merge them, and let Playtrail look for covers and artist pictures.
- **In your pocket.** Install it as an app on your phone.
- **No keys needed.** You do not have to sign up anywhere. Spotify keys are optional, for extra pictures.
- **Yours.** Your history stays on your server. To find pictures and release years, Playtrail looks up artist and album names online; you can [turn those sources off](docs/configuration.md).

## Side B: press play

One way to install it, on any NAS or server with Docker: ZimaOS, CasaOS, Synology, QNAP, TrueNAS, Unraid (with its Docker Compose plugin) and so on, on Intel/AMD and on 64-bit ARM.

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

## The trail ahead

![Roadmap. Released: v0.1 with your history and charts, Your year and eight themes. You are here: v0.2, with easier first steps and changing your own password. Next: genres and a recap every month. After that: milestones, and maybe comparing your taste. Later is still blurred.](docs/screenshots/roadmap.png)

_What comes next is still a surprise. Missing something? [Send in your idea](https://github.com/limcrfudeag51/playtrail/issues/new?title=Idea%3A%20)._

## Liner notes

| | |
| --- | --- |
| [Connect your music](docs/connecting.md) | Navidrome, multi-scrobbler, Apple Music, other apps, moving from Koito |
| [Configuration](docs/configuration.md) | Every setting |
| [Users and backups](docs/managing.md) | Add people, make and restore a backup |
| [Contributing](docs/CONTRIBUTING.md) | Ideas and fixes are welcome |
| [Security](docs/SECURITY.md) | Run it safely, report a problem |

The artists and numbers in the pictures are made up.

MIT, see [LICENSE](LICENSE). The font Bricolage Grotesque is under the SIL Open Font License 1.1 and the Go libraries have their own licenses ([app/licenses](app/licenses)). Playtrail is not affiliated with any of the services named here.
