# Configuration

All settings are environment variables; with Docker, add them under `environment` in your Compose file. Each one can also be read from a file by adding `_FILE` to the name (for example `PLAYTRAIL_SPOTIFY_CLIENT_SECRET_FILE=/run/secrets/spotify`).

| Variable | Default | What |
| --- | --- | --- |
| `PLAYTRAIL_PASSWORD` | – | **Required.** At least 8 characters. The password of the main user. |
| `PLAYTRAIL_USERNAME` | `admin` | Name of the main user. You only need it to log in once there are more users. |
| `PLAYTRAIL_PORT` | `4110` | Port of the web app. With Docker, change the first number in `"4110:4110"` instead. |
| `PLAYTRAIL_DATA_DIR` | `/data` | Folder for the database, pictures and safety copies. With Docker, keep `/data`. |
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
