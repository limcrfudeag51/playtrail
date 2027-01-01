# Updates and backups

Playtrail shows new versions under **Settings → Updates**. It never installs them by itself.

## Update

[Download a backup](#backup) first.

The example uses the tag `:latest`, which is always the newest stable release. Did you try a 0.6.0 beta? Change its version number in `docker-compose.yml` back to `latest` first.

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
image: ghcr.io/limcrfudeag51/playtrail:v0.6.0
```

## Go back to 0.5

You can return to 0.5 without losing your history.

1. Download a backup, without a password. 0.5 cannot open a locked backup.
2. Change the image to `ghcr.io/limcrfudeag51/playtrail:v0.5.6` and [update](#update).

0.5 does not know two-step login and single sign-on. After going back, **your password alone is enough to sign in**.

**Do not share a backup that you make in 0.5 after going back.** If other people on your server use two-step login, their login secrets can be in it. Backups from 0.6 leave these out.

**Do not merge, restore a backup or tidy your library in the older version if you plan to come back to 0.6.** 0.5 does not know about merges you can undo. New listens are fine. When you update again, Playtrail refuses to undo a merge that the older version changed, instead of guessing.

## Backup

**A backup covers one account.** If several people use your server, each of them needs their own.

Open **Settings → Import and backup → Download backup**. Save the file somewhere separate from the server and keep it private.

Switch on **Protect with a password** if you store it in the cloud or on a shared disk. Keep that password safe: without it nobody can restore the backup. The file uses the open [age](https://age-encryption.org) format, so you can also open it without Playtrail:

```bash
age -d -o playtrail-backup.zip playtrail-backup-2026-01-01.zip.age
```

| Included | Left out |
| --- | --- |
| Listening history, settings and pictures | API keys, active sessions, two-step login, the Navidrome and Jellyfin connections and how Playtrail looks in your browser, such as the theme |

## Restore

**Restoring replaces the current account's data.** Playtrail first saves a copy in `backups/` inside the data directory. It keeps the three newest copies and deletes them after 30 days. The pictures from before the restore are next to the copy, in a folder with the same name that ends in `.images`.

Playtrail makes the same kind of copy before it splits artists or merges duplicates. For a split, the pictures of those artists are next to it.

1. Check that you are signed in to the account you want to restore.
2. Open **Settings → Import and backup** and select **Choose backup**.
3. Select the file and enter its password if it has one. Then select **Restore** and confirm. If pictures are missing from the backup, Playtrail says how many and looks for them again.
4. Check a familiar date in **History**. On a new server, create fresh API keys and reconnect Navidrome and Jellyfin if you use them.

## Export your listens

Open **Settings → Import and backup → Export** and choose a format.

| Format | Good for |
| --- | --- |
| Table (CSV) | Spreadsheets and your own analysis |
| ListenBrainz (JSON) | Moving to another app, or importing into Playtrail again |

An export contains your listens only. Use a backup to move a whole account.

## Where your data is

The example [Compose file](install.md#docker-compose) uses a named volume called `playtrail-data`, mounted at `/data`. Docker manages the files, so they may not appear in your NAS file browser.

`docker compose down` keeps the volume. **Adding `-v` removes the volume and its data.** Follow the [update instructions](updating.md#update) for routine upgrades.
