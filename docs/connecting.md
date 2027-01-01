# Connect your music

Playtrail collects plays from your music apps. Choose one route for each player so the same track does not get reported twice.

| I want to… | Start here |
| --- | --- |
| Track plays on my Android phone | [Playtrail for Android](android.md) |
| Track a Navidrome library | [Navidrome](#navidrome) |
| Connect Spotify, Tidal, Plex or Jellyfin | [multi-scrobbler](#multi-scrobbler) |
| Track Apple Music across devices | [Apple Music](#apple-music) |
| Use Pano Scrobbler or another compatible client | [Other ListenBrainz apps](#other-listenbrainz-apps) |
| Bring in past plays | [Import your history](importing.md) |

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

To show player names, album covers and artist pictures from your library, you can also connect Playtrail to Navidrome. Albums that have no cover yet, such as those from an import, then get the one from your library. Existing connections keep working.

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

## New music

The page **For you** can also show artists and albums that you do not know yet. This needs a connected Last.fm account and an API key.

Open **Settings → Connections → Last.fm** and switch on **Suggest new music**. Once a week Playtrail then asks Last.fm which artists are similar to the 30 you play most now, and which of their albums are known best. It leaves out what is in your history already. Last.fm gets the names of those 30 artists. The list stays on your server, so the page itself loads nothing from outside.

## Similar artists

With a connected Last.fm account and an API key, artist pages can end with similar artists. Open **Settings → Connections → Last.fm** and switch on **Look up similar artists**.

Playtrail asks Last.fm and Deezer about one artist a second, your most played artists first, and keeps the answers on your server. Looking up 5 000 artists takes about 2 hours. New artists follow within minutes. An artist that both services name comes first. Switch off Deezer in **Settings → Privacy** to ask Last.fm only.

## AI suggestions

The page **For you** works without the internet: it only uses your own history. To see albums there that you do not have yet, connect an AI service with your own key.

1. Open **Settings → Connections → AI suggestions**.
2. Choose **OpenRouter** or **Google Gemini** and paste your key. The link under the fields opens the page where you make one. The model is filled in already: the newest GPT Luna at OpenRouter, which costs about 0.2 cents a question, and the newest Flash model at Gemini. You can enter another.
3. For another service, choose **Other service** and enter its address and model too. Any service with the chat completions API of OpenAI works.
4. Open **For you** and select **Suggest new music**.

| Service | Address |
| --- | --- |
| OpenAI | `https://api.openai.com/v1` |
| Claude | `https://api.anthropic.com/v1` |
| Ollama on your network | `http://192.168.1.100:11434/v1`, without a key |

Playtrail asks only when you press the button, and sends the names of your most played artists. When you know most of the answer already, it asks up to 2 more times and says which albums those were. The service may charge you for each question. The key stays on your server: it is never sent back to the browser, it is left out of backups from Playtrail, and it only goes to the address you saved it with, over HTTPS unless that is on your own network. It is not encrypted in the database, so keep the data folder to yourself. An address on your own network follows the same rules as [Navidrome](configuration.md#navidrome): `PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME` and `PLAYTRAIL_ALLOW_LOCAL_NAVIDROME`.

## Check your first play

Play a track through to the end. Open **History** in Playtrail and look under today's date. The logo next to it shows which app reported the listen.

### If nothing arrives

Test the address and the key on the machine your player runs on. Replace both with your own.

```bash
curl -H "Authorization: Token YOUR-KEY" http://192.168.1.100:4110/apis/listenbrainz/1/validate-token
```

| Answer | What it means |
| --- | --- |
| `"valid":true` | Address and key are right. Check the settings of the player, and that you made the key in the account you are looking at. |
| `"valid":false` | The key is wrong or was deleted. [Create a new one](#create-an-api-key). |
| No answer | The player cannot reach Playtrail. In a container, `localhost` means the container itself, so use the address of your server. |

## <a id="moving-from-koito"></a><a id="import-files"></a><a id="apple-music-history"></a>Bring in past plays

Connecting an app only collects plays from now on. To add what you played before, [import your history](importing.md).
