# Install Playtrail

The recommended way is Docker Compose, on a server or NAS with an Intel, AMD or 64-bit ARM processor. You can also use [Umbrel](#umbrel), an [Android phone](#android) or [build it yourself](#build-from-source).

> [!WARNING]
> This installs a beta. Do you already use Playtrail? [Download a backup](updating.md#backup) before you switch. The image tag `:latest` stays on the stable release.

## Docker Compose

1. On a server, create a file named `docker-compose.yml` in a new folder. On a NAS, open the Compose editor. It may be called **Custom install**, **Custom app**, **Project** or **Stack**.

2. Paste this. Replace the password and set your own [time zone](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones), so that plays end up on the right day.

   ```yaml
   services:
     playtrail:
       image: ghcr.io/limcrfudeag51/playtrail:v0.6.0-beta.5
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

3. Start the stack on your NAS, or run this in the folder with the file.

   ```bash
   docker compose up -d
   ```

4. Open `http://YOUR-SERVER:4110` in a browser and sign in with your password. For a server at `192.168.1.100` that is `http://192.168.1.100:4110`.

You are in. Next: [your first listen](first-listen.md).

> [!IMPORTANT]
> Keep port `4110` off the public internet. For access away from home, use a VPN or an HTTPS reverse proxy. Read [Running it safely](SECURITY.md#running-it-safely) first.

### If it does not start

Look at the logs first.

```bash
docker compose logs playtrail
```

| What you see | What to do |
| --- | --- |
| `PLAYTRAIL_PASSWORD is missing, shorter than 8 characters or a common default password` | Choose your own password of at least 8 characters. Write `$$` for each `$` in it. |
| `PLAYTRAIL_TZ is not a valid time zone` | Use a name from the time zone list, such as `Europe/Amsterdam`. |
| Docker says the port is already in use | Change the first number in `"4110:4110"`, for example to `4111`. Open that port in your browser too. |

### Keep the data in your own folder

The example keeps your data in a Docker volume, which may not show up in the file browser of your NAS. To use a folder instead, replace `playtrail-data:/data` with `/your/folder:/data`. Playtrail runs as user `10001`, so give that user the folder.

```bash
sudo chown 10001 /your/folder
```

## Umbrel

Playtrail is in [dennysubke's community store](https://appstore.subke.cloud/), packaged by [dennysubke](https://github.com/dennysubke).

1. Open [the community store](https://appstore.subke.cloud/) and select **Add to Umbrel**.
2. Search for **Playtrail** on your Umbrel and install it.
3. Find your first password under **Default credentials**.

## Android

The Android app sends what you play on your phone to your Playtrail server. Without a server, it can keep your history on the phone itself. You need Android 10 or newer on a 64-bit ARM phone.

Download `playtrail.apk` from the [beta release](https://github.com/limcrfudeag51/playtrail/releases/tag/v0.6.0-beta.5) and follow the [Android guide](android.md).

## Build from source

<details>
<summary>For developers, with Go 1.27.5 or newer</summary>

Download or clone the [repository](https://github.com/limcrfudeag51/playtrail), open a terminal in its folder `app` and build Playtrail.

```bash
go build -o playtrail ./cmd/playtrail
```

Start it with a password of your own.

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='CHANGE-THIS-PASSWORD' ./playtrail serve
```

</details>
