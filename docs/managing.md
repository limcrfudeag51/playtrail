# Users and backups

Each account has its own listening history, pictures, settings and connections. A downloaded backup covers **one account**. If several people use your server, each person needs their own backup.

## More users

1. Sign in as the main user, whose password is set by `PLAYTRAIL_PASSWORD`.
2. Open **Settings → Users** and add a user.
3. Have them sign in with their own username and password. They can now [connect their music](connecting.md).

Once there is more than one account, the sign-in screen also asks for a username. The main account uses `admin` unless you set `PLAYTRAIL_USERNAME`.

| Task | Where to do it |
| --- | --- |
| Change the main password | Update `PLAYTRAIL_PASSWORD` in the server configuration and restart with the new setting. |
| Change your own password as an added user | Open **Settings → Account**. |
| Reset another user's password or remove their account | Sign in as the main user and open **Settings → Users**. |

Added users' data lives in `users/<name>` under the data directory. Removing an account keeps its data in a folder whose name starts with `removed.`.

## Backup and restore

### Download a backup

Open **Settings → Backup → Download backup**. Save the ZIP somewhere separate from the server and keep it private.

| Included | Left out |
| --- | --- |
| Listening history, settings and pictures | API keys, active sessions and the Navidrome connection |

### Restore an account

**Restoring replaces the current account's data.** Playtrail first saves a copy in `backups/` inside the data directory.

1. Check that you are signed in to the account you want to restore.
2. Open **Settings → Backup** and select **Choose backup**.
3. Select the ZIP, then **Restore** and confirm.
4. Check a familiar date in **History**. On a new server, create fresh API keys and reconnect Navidrome if you use it.

## Docker storage

The example [Compose file](../docker-compose.yml) uses a named volume called `playtrail-data`, mounted at `/data`. Docker manages the files, so they may not appear in your NAS file browser.

`docker compose down` keeps the volume. **Adding `-v` removes the volume and its data.** Follow the [update instructions](../README.md#updates-and-backups) for routine upgrades.
