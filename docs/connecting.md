# Connect your music

Playtrail collects plays from your music apps. Choose one route for each player so the same track does not get reported twice.

| I want to… | Start here |
| --- | --- |
| Track plays on my Android phone | [Playtrail for Android](../android/README.md#install) |
| Track a Navidrome library | [Navidrome](#navidrome) |
| Connect Spotify, Tidal, Plex or Jellyfin | [multi-scrobbler](#multi-scrobbler) |
| Track Apple Music across devices | [Apple Music](#apple-music) |
| Use Pano Scrobbler or another compatible client | [Other ListenBrainz apps](#other-listenbrainz-apps) |
| Bring in past plays | [Import files](#import-files) or [move from Koito](#moving-from-koito) |

## Create an API key

Skip this step for file imports, Koito migration and the Playtrail Android app.

1. Sign in to the Playtrail account that should receive the plays.
2. Open **Settings → Connections**.
3. Enter a name you will recognise, such as `Living room`, and select **Create key**.
4. Copy the key now. Playtrail only displays it once.

Use a separate key for each connection. In the examples below, replace `http://192.168.1.100:4110` with the address your player uses to reach Playtrail.

## Navidrome

1. Set this environment variable on the **Navidrome** server.

   ```dotenv
   ND_LISTENBRAINZ_BASEURL=http://192.168.1.100:4110/apis/listenbrainz/1/
   ```

2. Restart Navidrome.
3. In your personal Navidrome settings, enable **Scrobble to ListenBrainz** and paste your Playtrail key.

To show player names, album covers and artist pictures from your library, you can also connect Playtrail to Navidrome. Existing connections keep working.

1. In Navidrome, open your user menu and create a dedicated key under **Players & API keys**.
2. In Playtrail, open **Settings → Connections** and enter the server address.
3. Choose **API key**, paste the key from Navidrome and select **Connect** or **Reconnect**.

If your server doesn't support API keys, choose **Username and password**. Playtrail stores the Navidrome key or a login token in its local database. The password isn't saved. Playtrail's exported backups exclude both connection methods.

The switch next to a connection pauses it and remembers your settings. Open the connection and select **Fetch now** to check right away, or **Edit** to change or disconnect it.

Local HTTP still works on a trusted network. Use HTTPS whenever possible, especially when entering a key. To revoke a key, delete it in Navidrome. Disconnecting in Playtrail only removes the local connection.

## multi-scrobbler

[multi-scrobbler](https://docs.multi-scrobbler.app) reads activity from services such as Spotify, Tidal, Plex and Jellyfin and forwards it to Playtrail.

1. Install multi-scrobbler and configure your music source.
2. Add the following destination to **multi-scrobbler**. Replace the example address, key and username with your own.

   ```dotenv
   LZ_ID=playtrail
   LZ_URL=http://192.168.1.100:4110/apis/listenbrainz
   LZ_TOKEN=<your-playtrail-key>
   LZ_USER=admin
   ```

3. Restart multi-scrobbler and [check your first play](#check-your-first-play).

## Apple Music

Use the [multi-scrobbler destination](#multi-scrobbler) above, then follow the [Apple Music source guide](https://docs.multi-scrobbler.app/configuration/sources/applemusic/) to authorise your account. It can pick up plays from your iPhone, Mac and the web player.

Apple Music does not supply exact play times. The recorded times are estimates, and consecutive repeats of one song can appear as a single play. If updates stop, check multi-scrobbler for sign-in errors and renew the connection using the source guide.

## Other ListenBrainz apps

Choose **ListenBrainz** in your player and select a custom server. Enter your Playtrail API key as the token.

| What the app asks for | Example |
| --- | --- |
| Full ListenBrainz API address | `http://192.168.1.100:4110/apis/listenbrainz/1` |
| Server address when the app adds `/1` itself | `http://192.168.1.100:4110` |

## Check your first play

Play a track through to the end. Open **History** in Playtrail and look under today's date. If the track is missing, check that the player can reach the server and that you created the key in the right account. A player logo identifies the app that reported the listen.

## Import files

Open **Settings → Import and backup**, select ListenBrainz, Last.fm, Spotify, Apple Music, Maloja or Tidal and read the file instructions for that source. Select **Choose files**, then **Import**. Playtrail skips listens it already has. Check an older date in **History** to confirm the import.

### Apple Music history

1. Sign in at [privacy.apple.com](https://privacy.apple.com), request a copy of your data and select **Apple Media Services information**. Apple prepares the download, which can take several days.
2. Unpack the download, and the ZIP inside it. Find **Apple Music - Play History Daily Tracks.csv**.
3. In Playtrail, choose **Apple Music** under **Settings → Import and backup** and import that file.

Apple only lists the hour in which you played something, so the times in your history are approximate. The file has no album names either: a song without a known album is stored under its own title. Plays under 30 seconds and music videos are left out. Playtrail compares the number of plays per song and day, so importing a newer download later only adds what is missing.

The file **Apple Music Play Activity.csv** does not work, because it has no dependable artist names.

## Moving from Koito

The quickest way: in Koito, open **Settings → Export** and select **Export Data**. Upload the `koito_export.json` file in Playtrail under **Settings → Import and backup** and choose **Koito**. This brings in your listens with the app they were played in.

To also bring over Koito's API keys and pictures, migrate the database instead. Migrate before editing or merging entries in Playtrail. The migration reads your Koito data and writes to the Playtrail data directory. It moves one person's history: if several Koito users have listens or API keys, delete the others in Koito first. Replace the example path with the folder containing your Koito data. Choose one method.

**Docker Compose** — run from the folder containing your Compose file.

```bash
docker compose run --rm -e TMPDIR=/data -v /path/to/koito/data:/koito:ro playtrail migrate-from-koito /koito
```

**Standalone** — use the data directory you use when starting Playtrail.

```bash
PLAYTRAIL_DATA_DIR=./data ./playtrail migrate-from-koito /path/to/koito/data
```

Compare the two sets of counts in the output. A successful migration ends with **Everything matches**. Keep the original data until you have checked your history.
