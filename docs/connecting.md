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

For Spotify, Tidal, Jellyfin, Plex and many more. Install it with its own [documentation](https://docs.multi-scrobbler.app), and give it these environment variables:

```
LZ_ID=playtrail
LZ_URL=http://192.168.1.100:4110/apis/listenbrainz
LZ_TOKEN=<key>
LZ_USER=admin
```

## Apple Music

Apple Music can't send your listens anywhere by itself, but multi-scrobbler can read them and pass them on. This covers everything you play in Apple Music: on your iPhone, your Mac and the web player.

1. Set up multi-scrobbler for Playtrail as above.
2. Log in at [music.apple.com](https://music.apple.com) in your browser and copy two codes from it: the `media-user-token` cookie and the token after `Bearer ` in the `authorization` header. multi-scrobbler's [Apple Music page](https://docs.multi-scrobbler.app/configuration/sources/applemusic/) shows step by step where to find them.
3. Add these environment variables to multi-scrobbler and restart it:
   ```
   APPLEMUSIC_ID=applemusic
   APPLEMUSIC_MEDIA_USER_TOKEN=<media-user-token>
   APPLEMUSIC_TOKEN=<token after Bearer>
   APPLEMUSIC_ORIGIN_HEADER=https://music.apple.com
   ```

Good to know:

- The token from the browser works for at most 35 days. When multi-scrobbler shows login errors in its logs, copy fresh codes. With a paid Apple Developer account you can use a key that does not run out; see multi-scrobbler's page.
- Apple does not say when you played something, so the times are worked out backwards from now. They can be a few minutes off.
- One song on repeat, with nothing in between, counts once.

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
