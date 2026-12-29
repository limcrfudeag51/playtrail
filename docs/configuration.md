# Settings

You only need a password and a time zone, and the [Docker Compose example](install.md#docker-compose) has both. Everything else on this page is optional.

These are settings of the server. How Playtrail looks and works for you is under **Settings** in Playtrail itself.

For Docker Compose, put these variables under the Playtrail service's `environment` section. Apply changes from the directory containing your Compose file.

```bash
docker compose up -d
```

To read a value from a mounted file, append `_FILE` to the variable name. For example, set `PLAYTRAIL_PASSWORD_FILE` to `/run/secrets/playtrail_password` and make sure Playtrail can read that file.

## Login and storage

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_PASSWORD` | Required | Main user's password. Use at least eight characters and replace the example password. |
| `PLAYTRAIL_USERNAME` | `admin` | Main username when [multiple accounts](managing.md#more-users) are enabled. |
| `PLAYTRAIL_RESET_2FA` | `false` | Set to `true` and restart to switch off the main user's [two-step login](managing.md#if-you-cannot-get-in) when you cannot get in. Remove it afterwards. |
| `PLAYTRAIL_TZ` | `UTC` | Local time zone, for example `Europe/Amsterdam`. |
| `PLAYTRAIL_DATA_DIR` | `/data` | Database, images and recovery copies. Keep this path in Docker and change the mount if needed. |
| `PLAYTRAIL_PORT` | `4110` | Port inside the server. In Docker, change the host side of the port mapping instead. |

## Network and access

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_LOGIN_GATE` | `true` | Require sign-in to view the main history. With `false`, anyone who can reach the server can read it. Editing still requires a password. |
| `PLAYTRAIL_SECURE_COOKIES` | `false` | Set to `true` when serving Playtrail over HTTPS. |
| `PLAYTRAIL_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | Comma-separated addresses or networks of proxies allowed to forward visitor details. Limit this to your own proxies. |

Read [Running it safely](SECURITY.md#running-it-safely) before setting up remote access.

## Single sign-on

Beta. Let people log in through your own login service: Pocket ID, Authentik, Authelia, Keycloak or another one that supports OpenID Connect (OIDC).

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_OIDC_ISSUER` | Unset | Address of the login service, exactly as it shows its issuer URL. A `/` at the end counts. |
| `PLAYTRAIL_OIDC_CLIENT_ID` | Unset | Client ID the login service gave Playtrail. Set it together with the issuer. |
| `PLAYTRAIL_OIDC_CLIENT_SECRET` | Unset | Client secret. Leave it unset for a public client. |
| `PLAYTRAIL_OIDC_NAME` | `SSO` | Name on the button, for example `Pocket ID`. |

1. Add Playtrail as a client in your login service. Use the address you open Playtrail at, followed by `/api/v1/oidc/callback`, as the callback URL. For example `https://music.example.com/api/v1/oidc/callback`. Do you use more than one address? Add each of them.
2. If it asks for PKCE, switch it on. Playtrail always uses it, with `S256`.
3. Set the variables above and restart Playtrail. The server has to be able to reach the issuer address too.
4. Everyone [links their own account](managing.md#single-sign-on) once.

Use `https://` for both addresses. Your login service decides who may use Playtrail's client, but it never creates an account here.

## Navidrome

To send plays, first follow [Connect Navidrome](connecting.md#navidrome). For artwork and player names, use **Settings → Connections** or configure the main account below.

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_SUBSONIC_URL` | Unset | Navidrome base URL. Set together with `PLAYTRAIL_SUBSONIC_PARAMS`. |
| `PLAYTRAIL_SUBSONIC_PARAMS` | Unset | Use `u=USER&apiKey=KEY` with the Navidrome key owner’s username, or keep `u=USER&t=TOKEN&s=SALT` for password connections. In key mode the username is only used locally to filter plays. URL-encode each value and keep the parameters private. |

## Jellyfin

To get album covers from Jellyfin, use **Settings → Connections** or configure the main account below. See [Connect Jellyfin](connecting.md#jellyfin).

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_JELLYFIN_URL` | Unset | Jellyfin base URL. Set together with `PLAYTRAIL_JELLYFIN_API_KEY`. |
| `PLAYTRAIL_JELLYFIN_API_KEY` | Unset | An API key from the Jellyfin dashboard. It gives access to your whole Jellyfin server, so keep it private. |

## Addresses of your own servers

These apply to both Navidrome and Jellyfin.

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_ALLOW_PRIVATE_ADDRESSES` | `true` | Allow addresses on your private network. |
| `PLAYTRAIL_ALLOW_LOCAL_ADDRESSES` | `false` | Allow addresses on localhost. |

The earlier names `PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME` and `PLAYTRAIL_ALLOW_LOCAL_NAVIDROME` still work. The new names win when both are set.

## Artwork and release years

Online lookups can send artist and album names to a provider. You can switch each one off under **Settings → Privacy**, or set its variable to `true` here so that it cannot be switched on in the app.

| Variable | Default | Source |
| --- | --- | --- |
| `PLAYTRAIL_DISABLE_DEEZER` | `false` | Deezer artwork |
| `PLAYTRAIL_DISABLE_ITUNES` | `false` | iTunes artwork and release years |
| `PLAYTRAIL_DISABLE_COVER_ART_ARCHIVE` | `false` | Cover Art Archive artwork |
| `PLAYTRAIL_DISABLE_MUSICBRAINZ` | `false` | MusicBrainz metadata and release years |

Spotify artwork is optional. Set both `PLAYTRAIL_SPOTIFY_CLIENT_ID` and `PLAYTRAIL_SPOTIFY_CLIENT_SECRET` to enable it. Both are unset by default. To track Spotify plays, see [Music sources](connecting.md).

## Privacy

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_OFFLINE` | `false` | Set to `true` to contact no outside service at all: no artwork, release years or update checks, and no ListenBrainz, Last.fm or forwarding. Your own Navidrome, Jellyfin and [login service](#single-sign-on) keep working. Listens played in the meantime are not forwarded later. |
| `PLAYTRAIL_LOG_TITLES` | `false` | The server log leaves out track, album and artist names. Set to `true` for a while if you need them to find out why a listen is missing. |

## Updates and forwarding

| Variable | Default | Purpose |
| --- | --- | --- |
| `PLAYTRAIL_DISABLE_UPDATES` | `false` | Set to `true` to stop update checks against GitHub. |
| `PLAYTRAIL_LBZ_RELAY_URL` | Unset | Forward the main user's listens to another ListenBrainz server, for example `https://api.listenbrainz.org/1`. |
| `PLAYTRAIL_LBZ_RELAY_TOKEN` | Unset | Token for that destination. Set both relay variables together or leave both unset. |
| `PLAYTRAIL_LASTFM_API_KEY` | Unset | A Last.fm API key for everyone on this server, so they only enter a user name under Settings → Connections. Reading scrobbles needs Last.fm Pro on the account that made the key. |
