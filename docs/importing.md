# Import your history

Bring in what you played before you had Playtrail. You can import files from ListenBrainz, Last.fm, Spotify, Apple Music, Maloja, Tidal and Koito.

1. Get the file from the other service, as described [below](#get-your-file). Unpack it if it is a ZIP.
2. In Playtrail, open **Settings → Import and backup** and select the source.
3. Select **Choose files**. You can pick several files at once.
4. Select **Preview**. Playtrail shows how many listens are new, which period they cover, what is left out and why, and the first few tracks. Nothing is saved yet.
5. Does it look right? Select **Import** and keep the page open. A long history can take a while.
6. Open **History** and go to an older date to check the result.

Playtrail skips listens it already has, so you can safely import the same file again, or a newer one later.

> [!TIP]
> Do you already have a history in Playtrail? [Download a backup](updating.md#backup) first. That way you can go back if you picked the wrong file.

## Get your file

### Spotify

Spotify's own download has every song you played, going back to the start of your account.

1. Open [Account privacy](https://www.spotify.com/account/privacy/) at Spotify and request your **Extended streaming history**. The normal account data does not have the right files.
2. Wait for Spotify's email. This can take weeks.
3. Unpack the download and import all files whose name starts with `Streaming_History_Audio_`.

Podcasts and plays under 30 seconds are left out.

### Last.fm

Last.fm has no download of its own. Websites such as [lastfm.ghan.nl](https://lastfm.ghan.nl) and [Last.fm to CSV](https://benjaminbenben.com/lastfm-to-csv/) can make one from your user name. They are run by others, not by Last.fm or Playtrail. Import the CSV or JSON file.

### ListenBrainz

Open [Export data](https://listenbrainz.org/settings/export/) in your ListenBrainz settings. Import the JSON or JSONL files with your listens.

### Apple Music

1. Sign in at [privacy.apple.com](https://privacy.apple.com), request a copy of your data and select **Apple Media Services information**. Apple prepares the download, which can take several days.
2. Unpack the download, and the ZIP inside it. Open the folder **Apple_Media_Services**, then **Apple Music Activity**, and find **Apple Music - Play History Daily Tracks.csv**. If Apple split the download into parts, look in the part that has this folder.
3. In Playtrail, choose **Apple Music** under **Settings → Import and backup** and import that file.

Apple only lists the hour in which you played something, so the times in your history are approximate. The file has no album names either: a song without a known album is stored under its own title. Plays under 30 seconds and music videos are left out. Playtrail compares the number of plays per song and day, so importing a newer download later only adds what is missing.

The file **Apple Music Play Activity.csv** does not work, because it has no dependable artist names. The other lists in that folder do not work either.

### Tidal

Import `streaming.csv` from the data download you requested from Tidal. Only songs are imported, not videos.

### Maloja

In Maloja, open **Admin → Export scrobbles** and import the JSON file.

## Move from Koito

The quickest way: in Koito, open **Settings → Export** and select **Export Data**. Upload the `koito_export.json` file in Playtrail under **Settings → Import and backup** and choose **Koito**. This brings in your listens with the app they were played in.

To also bring over Koito's API keys and pictures, migrate the database instead.

> [!WARNING]
> Choose one of the two ways, and migrate first, before you import files or connect a player. The migration does not recognise listens that are already in Playtrail, so the same listens would be added a second time, also after importing `koito_export.json`. The check at the end reports the differences, but by then the listens have been saved. Do you already have a history in Playtrail? [Make a backup](updating.md#backup) first, so you can go back.

Also migrate before editing or merging entries in Playtrail. The migration reads your Koito data and writes to the Playtrail data directory. It moves one person's history: if several Koito users have listens or API keys, delete the others in Koito first. Replace the example path with the folder containing your Koito data. Choose one method.

**Docker Compose** — run from the folder containing your Compose file.

```bash
docker compose run --rm -e TMPDIR=/data -v /path/to/koito/data:/koito:ro playtrail migrate-from-koito /koito
```

**Standalone** — use the data directory you use when starting Playtrail.

```bash
PLAYTRAIL_DATA_DIR=./data ./playtrail migrate-from-koito /path/to/koito/data
```

Compare the two sets of counts in the output. A successful migration ends with **Everything matches**. Keep the original data until you have checked your history.

## If an import fails

| What you see | What to do |
| --- | --- |
| `This is not an export this source can read` | Check that you selected the right source, unpacked the ZIP and chose the file named above. |
| Some listens were added before it stopped | Solve the problem and import again. What is already there is skipped. |
| Everything was skipped | Playtrail already had these listens. |
| The upload stops with a large file | A reverse proxy may limit the size of uploads. Import through the local address of your server, or [raise the limit](SECURITY.md#set-up-https). |
