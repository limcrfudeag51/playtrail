# Connect your music

First make a key in the app: **Settings** (the cog) → **API keys** → **Create key**. You see it once, so copy it. In the examples below, `192.168.1.100` is your server.

## Navidrome

1. Give Navidrome this environment variable and restart it:
   ```
   ND_LISTENBRAINZ_BASEURL=http://192.168.1.100:4110/apis/listenbrainz/1/
   ```
2. In Navidrome, open your personal settings, turn on **Scrobble to ListenBrainz** and paste the key.

Optional: connect Navidrome under **Settings → Navidrome** too. Playtrail then sees which app is playing and can use Navidrome's covers. Your password is not stored.

## multi-scrobbler

For Spotify, Tidal, Jellyfin, Plex and many more. It is included in `docker-compose.yml`:

1. Put the key in `.env` as `PLAYTRAIL_API_KEY`.
2. Start it:
   ```bash
   docker compose --profile multi-scrobbler up -d
   ```
3. Open `http://localhost:9078` and add your sources; see the [multi-scrobbler documentation](https://docs.multi-scrobbler.app).

Already running multi-scrobbler? Add a ListenBrainz client: `LZ_ID=playtrail`, `LZ_URL=http://192.168.1.100:4110/apis/listenbrainz`, `LZ_TOKEN=<key>`, `LZ_USER=admin`.

## Other ListenBrainz apps

Choose "ListenBrainz" with a custom server, use your key as the token, and as the address:

- `http://192.168.1.100:4110/apis/listenbrainz/1`, or
- `http://192.168.1.100:4110` if the app adds `/1` itself.

## Moving from Koito

Your Koito data is only read. Without Docker:

```bash
PLAYTRAIL_DATA_DIR=./data ./playtrail migrate-from-koito /path/to/koito/data
```

With Docker:

```bash
docker compose run --rm -e TMPDIR=/data -v /path/to/koito/data:/koito:ro playtrail migrate-from-koito /koito
```

It prints old and new numbers side by side and ends with "Everything matches". Run it before you merge or edit anything in Playtrail.
