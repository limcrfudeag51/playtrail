# Updates and backups

Playtrail shows new versions under **Settings → Updates**. It never installs them by itself.

## Update

[Download a backup](#backup) first.

The example uses the tag `:latest`, which is always the newest stable release.

Run these commands in the folder with your `docker-compose.yml`. On a NAS, pull the latest image and restart the stack.

```bash
docker compose pull
```

```bash
docker compose up -d
```

Your history is in a separate volume, so it stays when the container is replaced. For the Android app, install the new `playtrail.apk` over the old one.

### Stay on one version

Do you want to choose when you get a new version? Use its number instead of `latest`.

```yaml
image: ghcr.io/limcrfudeag51/playtrail:v0.5.5
```

## Try the beta

A beta has new features earlier, and more rough edges.

1. [Download a backup](#backup).
2. Change the image in `docker-compose.yml` to the version of the beta. You find the newest one on the [releases page](https://github.com/limcrfudeag51/playtrail/releases).

   ```yaml
   image: ghcr.io/limcrfudeag51/playtrail:v0.6.0-beta.5
   ```

3. Run the two commands under [Update](#update).

To go back, change the image to `:latest` again and repeat step 3. Your history stays, including what you played in the meantime.

## Backup

**A backup covers one account.** If several people use your server, each of them needs their own.

Open **Settings → Backup → Download backup**. Save the ZIP somewhere separate from the server and keep it private.

| Included | Left out |
| --- | --- |
| Listening history, settings and pictures | API keys, active sessions and the Navidrome connection |

## Restore

**Restoring replaces the current account's data.** Playtrail first saves a copy in `backups/` inside the data directory. The pictures from before the restore are next to the copy, in a folder with the same name that ends in `.images`. Only the three newest of those folders are kept.

1. Check that you are signed in to the account you want to restore.
2. Open **Settings → Backup** and select **Choose backup**.
3. Select the ZIP, then **Restore** and confirm.
4. Check a familiar date in **History**. On a new server, create fresh API keys and reconnect Navidrome if you use it.


## Where your data is

The example [Compose file](install.md#docker-compose) uses a named volume called `playtrail-data`, mounted at `/data`. Docker manages the files, so they may not appear in your NAS file browser.

`docker compose down` keeps the volume. **Adding `-v` removes the volume and its data.** Follow the [update instructions](updating.md#update) for routine upgrades.
