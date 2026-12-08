# Users and backups

## More users

The main user is the one with `PLAYTRAIL_PASSWORD`. Log in as that user and go to **Settings → Users** to add people, give them a new password or remove them. After that, the login page also asks for a username; the main user's is `admin`, unless you set `PLAYTRAIL_USERNAME`.

The people you added can change their own password under **Settings → Account**. The main user's password is the one in your Compose file.

Everyone makes their own API keys and connects their own Navidrome account. Each user's data is in `users/<name>` in the data folder. Removing a user keeps that data, in a folder that starts with `removed.`. A backup only holds the data of the user who downloads it, so everyone makes their own.

## Backup and restore

- **Backup:** **Settings → Download backup** gives one zip with your history, settings and pictures. API keys, sessions and the Navidrome connection are left out.
- **Restore:** choose that zip in the same place. This replaces your current data; the app first puts a copy in `backups/` in the data folder. On a new server you then make new API keys.

With Docker the data is in the volume `playtrail-data`, which Docker manages; it may not show up between the files on your NAS. `docker compose down` keeps it; `docker compose down -v` **deletes** it.
