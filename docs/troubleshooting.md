# Troubleshooting

Find what you see below. Most answers start with the log of the server.

```bash
docker compose logs --tail 50 playtrail
```

## Playtrail does not open

See [If it does not start](install.md#if-it-does-not-start). Is it running, but does the page not open? Check that you use the first number of the `ports` line, and `http://` if you have not set up HTTPS.

This address answers `ok` when Playtrail and its database work.

```text
http://YOUR-SERVER:4110/healthz
```

## You cannot sign in

| What happens | What to do |
| --- | --- |
| Your password is refused | On a server with several accounts, enter your username too. The main account is `admin`, unless [`PLAYTRAIL_USERNAME`](configuration.md#login-and-storage) says otherwise. |
| You changed the password, but the old one still works | Run `docker compose up -d`. A restart alone does not read the changed file. |
| You see the sign-in screen again after signing in | `PLAYTRAIL_SECURE_COOKIES` is `true` while you use an `http://` address. Open the `https://` address, or set it to `false`. |
| There were too many attempts | Wait a minute and try again. |
| You forgot the main password | Choose a new `PLAYTRAIL_PASSWORD` in your Compose file and run `docker compose up -d`. Your history stays. |
| You forgot the password of another account | The main user can set a new one under **Settings → Users**. |

## Plays are missing or wrong

| What happens | What to do |
| --- | --- |
| Nothing arrives | [Test the address and the key](connecting.md#if-nothing-arrives). |
| Nothing arrives from your Android phone | See [Troubleshooting for Android](android.md#troubleshooting). |
| Every song appears twice | The same player probably reaches Playtrail in two ways, for example directly and through multi-scrobbler. Switch one off. |
| Plays are on the wrong day | Set [`PLAYTRAIL_TZ`](configuration.md#login-and-storage) to your own time zone. |
| An artist or song is listed under two names | Merge them under **Settings → Duplicates**. |
| Two artists are stored as one, such as "A, B" | Find them under **Settings → Split artists** and choose which ones to split. |
| An import fails | See [If an import fails](importing.md#if-an-import-fails). |

## Pictures are missing

Check that the [sources for artwork](configuration.md#artwork-and-release-years) are not switched off on your server. Your server also needs to reach the internet. **Settings → Pictures** shows how many albums and artists are still without a picture.

After a large import, finding every cover can take a day, because the sources only allow a few questions per minute. When no source has the right cover, Playtrail draws one itself and looks again a week later. You can also choose a picture on the page of the album.

## Still stuck?

[Report the problem](https://github.com/limcrfudeag51/playtrail/issues/new/choose) or [ask in the discussions](https://github.com/limcrfudeag51/playtrail/discussions). Mention your version, which you find under **Settings → Updates**, and the lines from the log around the problem.

Leave out passwords, API keys and addresses. The log contains the names of songs you play. Remove what you do not want to share.
