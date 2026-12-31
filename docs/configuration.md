# Settings

You only need a password and a time zone, and the [Docker Compose example](install.md#docker-compose) has both. Everything else on this page is optional.

These are settings of the server. How Playtrail looks and works for you is under **Settings** in Playtrail itself.

For Docker Compose, put these variables under the Playtrail service's `environment` section. Apply changes from the directory containing your Compose file.

```bash
docker compose up -d
```

To read a value from a mounted file, append `_FILE` to the variable name. For example, set `PLAYTRAIL_PASSWORD_FILE` to `/run/secrets/playtrail_password` and make sure Playtrail can read that file.

## Login and storage

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_PASSWORD` | Required | Main user's password. Use at least eight characters and replace the example password. |
| `PLAYTRAIL_USERNAME` | `admin` | Main username when [multiple accounts](managing.md#more-users) are enabled. |
| `PLAYTRAIL_TZ` | `UTC` | Local time zone, for example `Europe/Amsterdam`. |
| `PLAYTRAIL_DATA_DIR` | `/data` | Database, images and recovery copies. Keep this path in Docker and change the mount if needed. |
| `PLAYTRAIL_PORT` | `4110` | Port inside the server. In Docker, change the host side of the port mapping instead. |

## Network and access

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_LOGIN_GATE` | `true` | Require sign-in to view the main account's history. With `false`, anyone who can reach the server can read it. Editing still requires a password. Only the main account can be public: added accounts always require sign-in. |
| `PLAYTRAIL_SECURE_COOKIES` | `false` | Set to `true` when serving Playtrail over HTTPS. |
| `PLAYTRAIL_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | Comma-separated addresses or networks of proxies allowed to forward visitor details. Limit this to your own proxies. |

Read [Running it safely](SECURITY.md#running-it-safely) before setting up remote access.

## Navidrome

To send plays, first follow [Connect Navidrome](connecting.md#navidrome). For artwork and player names, use **Settings → Navidrome** or configure the main account below.

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_SUBSONIC_URL` | Unset | Navidrome base URL. Set together with `PLAYTRAIL_SUBSONIC_PARAMS`. |
| `PLAYTRAIL_SUBSONIC_PARAMS` | Unset | Use `u=USER&apiKey=KEY` with the Navidrome key owner’s username, or keep `u=USER&t=TOKEN&s=SALT` for password connections. In key mode the username is only used locally to filter plays. URL-encode each value and keep the parameters private. |
| `PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME` | `true` | Allow a Navidrome address on your private network. |
| `PLAYTRAIL_ALLOW_LOCAL_NAVIDROME` | `false` | Allow a Navidrome address on localhost. |

## Artwork and release years

Online lookups can send artist and album names to a provider. Set a provider's switch to `true` to disable it.

| Variable | Default | Source |
| --- | --- | --- |
| `PLAYTRAIL_DISABLE_DEEZER` | `false` | Deezer artwork |
| `PLAYTRAIL_DISABLE_ITUNES` | `false` | iTunes artwork and release years |
| `PLAYTRAIL_DISABLE_COVER_ART_ARCHIVE` | `false` | Cover Art Archive artwork |
| `PLAYTRAIL_DISABLE_MUSICBRAINZ` | `false` | MusicBrainz metadata and release years |

Spotify artwork is optional. Set both `PLAYTRAIL_SPOTIFY_CLIENT_ID` and `PLAYTRAIL_SPOTIFY_CLIENT_SECRET` to enable it. Both are unset by default. To track Spotify plays, see [Music sources](connecting.md).

## Updates and forwarding

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_DISABLE_UPDATES` | `false` | Set to `true` to stop update checks against GitHub. |
| `PLAYTRAIL_LBZ_RELAY_URL` | Unset | Forward the main user's listens to another ListenBrainz server, for example `https://api.listenbrainz.org/1`. |
| `PLAYTRAIL_LBZ_RELAY_TOKEN` | Unset | Token for that destination. Set both relay variables together or leave both unset. |
