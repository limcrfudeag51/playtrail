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
| Choose the name Playtrail shows for you | Open **Settings → Account → Profile name**. The name you log in with stays the same. |
| Change your own password as an added user | Open **Settings → Account**. |
| Reset another user's password or remove their account | Sign in as the main user and open **Settings → Users**. |
| Log out a device you no longer use | Open **Settings → Account → Logged-in devices**. |

Added users' data lives in `users/<name>` under the data directory. When you remove an account you choose what happens to its data. Playtrail keeps it on the server in a folder of its own, or deletes it for good if you tick that box. Data you kept is listed under **Settings → Users**, where you can still delete it.

## Two-step login

With two-step login you enter a code from an app on your phone after your password. Each account switches it on for itself.

1. Open **Settings → Account → Two-step login**, enter your password and select **Set up**.
2. Scan the QR code with an authenticator app, such as Aegis, 2FAS or Apple Passwords.
3. Enter the 6 digits the app shows and select **Switch on**.
4. Save the ten recovery codes somewhere other than your phone. Each works once.
5. Select **I saved them, switch on**. Until then your login stays as it was.

API keys keep working without a code, so your music players stay connected. In the Playtrail app for Android, type the code directly behind your password when you connect it to your server.

### If you cannot get in

| Problem | What to do |
| --- | --- |
| Lost your phone | Choose **Use a recovery code** on the sign-in screen. |
| Correct codes are refused | Check the clock of your server and phone. Codes depend on the time. A recovery code works whatever the clock says. |
| Too many wrong codes | Wait an hour, or use a recovery code. That always works. |
| No phone and no recovery codes | Ask the main user to switch it off under **Settings → Users**. |
| The main user has neither | Switch it off on the server, as shown below. Your history and password stay the same. |

```bash
docker compose exec playtrail playtrail reset-2fa
```

For another account, add its name to the end of the command.

No command line on your NAS? Add `PLAYTRAIL_RESET_2FA=true` to the settings of the container and restart it. Log in, then remove the setting and restart again. You cannot set up two-step login while it is there.

Playtrail running on its own on an Android phone has no two-step login, because neither of these ways exists there.

## Single sign-on

Beta. If the server has a [login service set up](configuration.md#single-sign-on), such as Pocket ID, you can use it instead of your password.

1. Log in with your password and open **Settings → Account**.
2. Open the part with the name of your login service, enter your password and select **Link**.
3. Log in there. From now on, use the button below the password on the sign-in screen.

- An account is only ever linked by its owner. The same name or email address in the login service gives no access.
- Playtrail does not ask for the code of [two-step login](#two-step-login) when you log in this way. The login service decides how you prove who you are. Your password still asks for it.
- Your password keeps working, also when the login service is down.
- A new password removes the link, so an old login cannot get back in. Link again afterwards.
- Removing someone from the login service does not end the logins they already have. Remove their account or give it a new password under **Settings → Users**.
- The Playtrail app for Android cannot log in this way yet. Use your password there.

## Export your listens

Open **Settings → Import and backup → Export** and choose a format.

| Format | Good for |
| --- | --- |
| Table (CSV) | Spreadsheets and your own analysis |
| ListenBrainz (JSON) | Moving to another app, or importing into Playtrail again |

An export contains your listens only. Use a backup to move a whole account.

## Backup and restore

### Download a backup

Open **Settings → Import and backup → Download backup**. Save the file somewhere separate from the server and keep it private.

Switch on **Protect with a password** if you store it in the cloud or on a shared disk. Keep that password safe: without it nobody can restore the backup. The file uses the open [age](https://age-encryption.org) format, so you can also open it without Playtrail:

```bash
age -d -o playtrail-backup.zip playtrail-backup-2026-01-01.zip.age
```

| Included | Left out |
| --- | --- |
| Listening history, settings and pictures | API keys, active sessions, two-step login and the Navidrome connection |

### Restore an account

**Restoring replaces the current account's data.** Playtrail first saves a copy in `backups/` inside the data directory. It keeps the three newest copies and deletes them after 30 days.

1. Check that you are signed in to the account you want to restore.
2. Open **Settings → Import and backup** and select **Choose backup**.
3. Select the file and enter its password if it has one. Then select **Restore** and confirm.
4. Check a familiar date in **History**. On a new server, create fresh API keys and reconnect Navidrome if you use it.

## Docker storage

The example [Compose file](../docker-compose.yml) uses a named volume called `playtrail-data`, mounted at `/data`. Docker manages the files, so they may not appear in your NAS file browser.

`docker compose down` keeps the volume. **Adding `-v` removes the volume and its data.** Follow the [update instructions](../README.md#updates-and-backups) for routine upgrades.
