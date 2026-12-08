# Playtrail

Self-hosted music statistics and listening history. One small Go program with a built-in web app and an SQLite database. For you alone, or for everyone at home.

![Home page in dark mode](docs/screenshots/home-dark.png)

| History | Charts (light) | Phone |
| --- | --- | --- |
| ![History](docs/screenshots/history-dark.png) | ![Charts](docs/screenshots/charts-light.png) | <img src="docs/screenshots/home-phone.png" alt="Home page on a phone" width="220"> |

The artists and numbers in these pictures are made up.

## What it does

- Receives listens over the ListenBrainz API, so Navidrome, multi-scrobbler, Pano Scrobbler and other scrobblers work with it.
- Shows artists, albums, tracks, history, charts, a year overview and a shareable "your year".
- Finds covers and artist pictures (Navidrome, Deezer, Cover Art Archive, iTunes, optionally Spotify).
- Imports from ListenBrainz, Last.fm, Spotify, Maloja and Tidal, and moves a whole Koito database over.
- Finds duplicates and lets you merge them.
- Several users, each with their own history, settings and API keys.
- Light and dark, colour themes, installable as an app (PWA).

**You need no API keys from anyone.** Spotify keys are optional and only add a source of pictures. Last.fm keys are not used at all: you import your Last.fm history from a file. (If you scrobble *from* Last.fm or Spotify with multi-scrobbler, you set those keys up in multi-scrobbler.)

## Install with Docker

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

## Install without Docker

On Linux you can download a program from the Releases page. Or build it yourself with Go 1.27 or newer:

```bash
go build -o playtrail ./cmd/playtrail
```

Start it with a password of your own:

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='...' ./playtrail serve
```

## Connect your music

First make a key in the app: **Settings** (the cog) → **API keys** → **Create key**. You see it once, so copy it. In the examples below, `192.168.1.100` is your server.

### Navidrome

1. Give Navidrome this environment variable and restart it:
   ```
   ND_LISTENBRAINZ_BASEURL=http://192.168.1.100:4110/apis/listenbrainz/1/
   ```
2. In Navidrome, open your personal settings, turn on **Scrobble to ListenBrainz** and paste the key.

Optional: connect Navidrome under **Settings → Navidrome** too. Playtrail then sees which app is playing and can use Navidrome's covers. Your password is not stored.

### multi-scrobbler

For Spotify, Tidal, Jellyfin, Plex and many more. It is included in `docker-compose.yml`:

1. Put the key in `.env` as `PLAYTRAIL_API_KEY`.
2. Start it:
   ```bash
   docker compose --profile multi-scrobbler up -d
   ```
3. Open `http://localhost:9078` and add your sources; see the [multi-scrobbler documentation](https://docs.multi-scrobbler.app).

Already running multi-scrobbler? Add a ListenBrainz client: `LZ_ID=playtrail`, `LZ_URL=http://192.168.1.100:4110/apis/listenbrainz`, `LZ_TOKEN=<key>`, `LZ_USER=admin`.

### Other ListenBrainz apps

Choose "ListenBrainz" with a custom server, use your key as the token, and as the address:

- `http://192.168.1.100:4110/apis/listenbrainz/1`, or
- `http://192.168.1.100:4110` if the app adds `/1` itself.

### Moving from Koito

Your Koito data is only read. Without Docker:

```bash
PLAYTRAIL_DATA_DIR=./data ./playtrail migrate-from-koito /path/to/koito/data
```

With Docker:

```bash
docker compose run --rm -e TMPDIR=/data -v /path/to/koito/data:/koito:ro playtrail migrate-from-koito /koito
```

It prints old and new numbers side by side and ends with "Everything matches". Run it before you merge or edit anything in Playtrail.

## More users

The main user is the one with `PLAYTRAIL_PASSWORD`. Log in as that user and go to **Settings → Users** to add people, give them a new password or remove them. After that, the login page also asks for a username; the main user's is `admin`, unless you set `PLAYTRAIL_USERNAME`.

Everyone makes their own API keys and connects their own Navidrome account. Each user's data is in `users/<name>` in the data folder. Removing a user keeps that data, in a folder that starts with `removed.`. A backup only holds the data of the user who downloads it, so everyone makes their own.

## Settings

All settings are environment variables; with Docker, put them in `.env`. Each one can also be read from a file by adding `_FILE` to the name (for example `PLAYTRAIL_SPOTIFY_CLIENT_SECRET_FILE=/run/secrets/spotify`).

| Variable | Default | What |
| --- | --- | --- |
| `PLAYTRAIL_PASSWORD` | – | **Required.** At least 8 characters. The password of the main user. |
| `PLAYTRAIL_USERNAME` | `admin` | Name of the main user. You only need it to log in once there are more users. |
| `PLAYTRAIL_PORT` | `4110` | Port of the web app. |
| `PLAYTRAIL_DATA_DIR` | `/data` | Folder for the database, pictures and safety copies. Fixed with Docker Compose. |
| `PLAYTRAIL_TZ` | `UTC` | Time zone, for example `Europe/Amsterdam`. |
| `PLAYTRAIL_LOGIN_GATE` | `true` | `false`: anyone may look at the main user's history; editing still needs the password. |
| `PLAYTRAIL_SECURE_COOKIES` | `false` | `true` if you use https. |
| `PLAYTRAIL_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | Reverse proxies that may pass on the visitor's address. |
| `PLAYTRAIL_SUBSONIC_URL`, `PLAYTRAIL_SUBSONIC_PARAMS` | – | Connect the main user's Navidrome here instead of in the app. Set both; params look like `u=USER&t=TOKEN&s=SALT`. |
| `PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME` | `true` | Allow a Navidrome address in your home network. |
| `PLAYTRAIL_ALLOW_LOCAL_NAVIDROME` | `false` | Allow Navidrome on `localhost`. |
| `PLAYTRAIL_SPOTIFY_CLIENT_ID`, `PLAYTRAIL_SPOTIFY_CLIENT_SECRET` | – | Optional: Spotify as an extra source of pictures. |
| `PLAYTRAIL_DISABLE_DEEZER`, `PLAYTRAIL_DISABLE_ITUNES`, `PLAYTRAIL_DISABLE_COVER_ART_ARCHIVE`, `PLAYTRAIL_DISABLE_MUSICBRAINZ` | `false` | Turn off a source. MusicBrainz and iTunes also provide release years. |
| `PLAYTRAIL_LBZ_RELAY_URL`, `PLAYTRAIL_LBZ_RELAY_TOKEN` | – | Pass every listen of the main user on to another ListenBrainz server, e.g. `https://api.listenbrainz.org/1`. Set both. |
| `PLAYTRAIL_API_KEY` | – | Only for multi-scrobbler in `docker-compose.yml`. |

## Backup and restore

- **Backup:** **Settings → Download backup** gives one zip with your history, settings and pictures. API keys, sessions and the Navidrome connection are left out.
- **Restore:** choose that zip in the same place. This replaces your current data; the app first puts a copy in `backups/` in the data folder. On a new server you then make new API keys.

With Docker the data is in the volume `playtrail-data`. `docker compose down` keeps it; `docker compose down -v` **deletes** it.

## Security and contributing

See [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE). The font Bricolage Grotesque is under the SIL Open Font License 1.1 (`licenses/`). Playtrail is not affiliated with any of the services named here.
