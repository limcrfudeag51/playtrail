<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.png">
  <img src="docs/logo-light.png" alt="Playtrail" width="400">
</picture>

**One listening history across your music apps, hosted on your own server.**

Find the song you played on repeat last summer, see which artists you keep coming back to and relive your year with Playtrail Rewind. Works with Navidrome, Spotify, Tidal and more.

[![Live Demo](https://img.shields.io/badge/live%20demo-c91432?style=for-the-badge)](https://playtrail-demo.netlify.app)
[![Release](https://img.shields.io/github/v/release/limcrfudeag51/playtrail?style=for-the-badge&color=1d1d1f)](https://github.com/limcrfudeag51/playtrail/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/limcrfudeag51/playtrail/ci.yml?branch=main&style=for-the-badge&label=CI)](https://github.com/limcrfudeag51/playtrail/actions/workflows/ci.yml)
[![AGPL-3.0 license](https://img.shields.io/badge/license-AGPL--3.0-1d1d1f?style=for-the-badge)](LICENSE)

<p>
  <a href="#install"><b>Install Playtrail</b></a> ·
  <a href="#playtrail-rewind">Rewind</a> ·
  <a href="#music-sources">Connect your music</a> ·
  <a href="#faq">FAQ</a> ·
  <a href="https://limcrfudeag51.github.io/playtrail/beta/"><b>Documentation</b></a>
</p>

</div>

[![Playtrail Home on a desktop, with an artist profile on a phone](docs/screenshots/hero.webp)](https://playtrail-demo.netlify.app)

[Explore the live demo](https://playtrail-demo.netlify.app) with real albums and fictional listening history. No sign-in required.

> You are on the `beta` branch. The stable release is on [`main`](https://github.com/limcrfudeag51/playtrail).
>
> **Playtrail 0.6.0 beta** brings a new Year overview, privacy controls, two-step login, single sign-on and following ListenBrainz or Last.fm. Try it with the image tag `v0.6.0-beta.7` or the APK from the [beta release](https://github.com/limcrfudeag51/playtrail/releases/tag/v0.6.0-beta.7). `:latest` stays on the stable release. Found a bug or something that feels off? [Open an issue](https://github.com/limcrfudeag51/playtrail/issues/new/choose).

## Why I built Playtrail

I wanted a listening history that looks as good as Apple Music and works just as well on my phone as on my computer. I also wanted to keep it on my own server. There are certainly alternatives, but I couldn't find one that looks like this.

I'm Dutch, and the app was first called *Luistergedrag*, which means "listening habits". I liked how it turned out so much that I decided to bring it to GitHub. To make it international, I gave it a new name: Playtrail.

## Playtrail Rewind

Your year in music, made from your own listening history. Rewind shows your top artists, tracks and albums, your longest streak and the song you couldn't stop playing. At the end you get a card to save or share.

![Five Playtrail Rewind screens in front of a large 2026: release years, your signal, a Daft Punk Rewind card, top tracks and the most played song](docs/screenshots/rewind.webp)

Open **Year overview**, pick a year and select **Playtrail Rewind**. From 15 December to 15 January there is a shortcut on **Home**.

## What you can do

| Feature | What you get |
| --- | --- |
| **History** | Jump to a date and see what you played, when and in which app. |
| **Charts** | Compare your top artists, albums and tracks by day, week, month, year or all time. |
| **For you** | Forgotten albums and artists that go with what you play now, worked out on your own server, and artists you do not know yet through Last.fm. |
| **Listening habits** | See when you listen most and how long your longest streak lasted. |
| **Year overview** | Compare this year with the last, from your busiest day to the artists you discovered. |
| **Playtrail Rewind** | Watch your year back as a story and save your Rewind card. |
| **Your collection** | Import past listens and merge duplicate artists and tracks. |
| **Households** | Give each person their own history, settings and API keys. |
| **On your server** | Run a single Docker container with SQLite built in. |

## Install

| Where you want to run Playtrail | Get started |
| --- | --- |
| Server or NAS, Intel/AMD or 64-bit ARM | [Docker Compose](#docker-compose) · recommended |
| Umbrel | [Install from the community store](docs/install.md#umbrel) |
| Android phone, standalone or connected to your server | [Android guide](docs/android.md) and the APK from the [beta release](https://github.com/limcrfudeag51/playtrail/releases/tag/v0.6.0-beta.7) |
| From source | [Build it with Go](docs/install.md#build-from-source) |

### Docker Compose

On a NAS, open the Compose editor. It may be called **Custom install**, **Custom app**, **Project** or **Stack**. On a server, create a file named `docker-compose.yml`.

Paste the following, replace the password and set your time zone.

```yaml
services:
  playtrail:
    image: ghcr.io/limcrfudeag51/playtrail:latest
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

Start the stack on your NAS, or run this in the folder containing the file.

```bash
docker compose up -d
```

Open `http://YOUR-SERVER:4110` in a browser and sign in with the password you chose. For example, a server at `192.168.1.100` would use `http://192.168.1.100:4110`.

Then follow [your first listen](docs/first-listen.md). If Playtrail does not start, see [what the logs tell you](docs/install.md#if-it-does-not-start). Read [Running it safely](docs/SECURITY.md#running-it-safely) before you open it to the internet.

[Updates and backups](docs/updating.md) explains how to update, make a backup and restore one.

## Music sources

Choose how new plays reach Playtrail. You can also import older listens separately.

| Source | How to connect |
| --- | --- |
| <img src="app/web/static/logos/navidrome.png" width="18" alt=""> Navidrome | [Point its ListenBrainz integration at Playtrail](docs/connecting.md#navidrome). |
| <img src="app/web/static/logos/pano-scrobbler.png" width="18" alt=""> Pano Scrobbler and other ListenBrainz clients | [Set a custom server address](docs/connecting.md#other-listenbrainz-apps). |
| <img src="app/web/static/logos/spotify.svg" width="18" alt=""> Spotify, Tidal, Jellyfin and Plex | [Use multi-scrobbler](docs/connecting.md#multi-scrobbler) to forward plays. |
| <img src="app/web/static/logos/apple-music.svg" width="18" alt=""> Apple Music | [Connect through multi-scrobbler](docs/connecting.md#apple-music). |
| <img src="app/web/static/logos/youtube-music.svg" width="18" alt=""> Android music apps | [Use the Android app](docs/android.md) to track plays on your phone. |
| ListenBrainz, Last.fm, Spotify, Apple Music, Maloja and Tidal | [Import history files](docs/importing.md) in **Settings → Import and backup**. |
| Koito | Import `koito_export.json` in **Settings → Import and backup**, or [migrate the whole database](docs/importing.md#move-from-koito). |

<details>
<summary>Which app logos does Playtrail recognise?</summary>

A logo identifies the player reported with a listen. It does not imply a direct connection. Unrecognised players get a music note.

Amperfy, Apple Music, Arpeggi, Bandcamp, Deezer, Feishin, Finamp, foobar2000, Jellyfin, Kodi, Last.fm, ListenBrainz, Mopidy, multi-scrobbler, Music Assistant, Narjo, Navidrome, Pano Scrobbler, play:Sub, Plex, Plexamp, Sonora, SoundCloud, Spotify, Substreamer, Supersonic, Symfonium, Tempus, Tidal, Web Scrobbler, YouTube and YouTube Music.

</details>

## On your phone

Browse your history, compare charts and open an artist to see how your listening changed month by month. Playtrail is available in English, Dutch, French and Traditional Chinese (Taiwan).

![A wall of phones showing History, Charts, an artist profile, Home and Rewind, in light and dark](docs/screenshots/screens.webp)

<details>
<summary>See all eight colour themes, each available in light and dark</summary>

![The same Home screen in eight colour themes](docs/screenshots/themes.png)

</details>

## Privacy

Your listening history lives on your server. Playtrail needs no cloud account or subscription.

**Settings → Privacy** lists every outside service Playtrail contacts, what it sends and when that last happened. Each one has its own switch, and **Send nothing out** turns them all off at once.

- Artwork and release year lookups can send artist and album names to external services. Spotify credentials are optional and only add artwork.
- Playtrail checks GitHub for updates. That request contains nothing about you or your music.
- Following a ListenBrainz or Last.fm account and forwarding plays are optional. Last.fm and Deezer get the names of your artists only if you switch on **Look up similar artists**.
- **For you** is worked out on your server. Last.fm gets the names of the artists you play most only if you switch on [**Suggest new music**](docs/connecting.md#new-music). An [AI service](docs/connecting.md#ai-suggestions) for new music is optional, and gets the names of your most played artists when you ask it.
- Your own Navidrome, and a [login service](docs/configuration.md#single-sign-on) you set up yourself, stay connected even then. Navidrome has its own switch.
- Song titles and artist names stay out of the server log.
- Take your listens with you as CSV or ListenBrainz JSON whenever you like.

To lock everything down from the server itself, set [`PLAYTRAIL_OFFLINE=true`](docs/configuration.md#privacy).

## FAQ

<details>
<summary>Is Playtrail an alternative to Last.fm?</summary>

Yes, if you want to track what you play and explore personal charts on your own server. You can bring your Last.fm history with you.

</details>

<details>
<summary>Do I need an external account?</summary>

Playtrail itself only needs a local login. Some music services require you to authorise access when connecting them.

</details>

<details>
<summary>Can several people share a server?</summary>

Yes. The main user can add people in **Settings → Users**. Each person connects their own music apps and makes their own backups.

</details>

<details>
<summary>Does it work on iPhone?</summary>

Yes. Open your server in Safari and use **Share → Add to Home Screen**. To collect plays, [connect a supported music source](#music-sources).

</details>

## Documentation

Read and search everything on the [documentation website](https://limcrfudeag51.github.io/playtrail/beta/), or open a page here:

- [Install](docs/install.md) and [your first listen](docs/first-listen.md)
- [Connect your music](docs/connecting.md): Navidrome, multi-scrobbler, Apple Music and other apps
- [Import your history](docs/importing.md): what to download from each service, and moving from Koito
- [Android app](docs/android.md): phone setup, supported players and troubleshooting
- [Settings](docs/configuration.md): every setting of the server
- [Users and login](docs/managing.md): adding people, two-step login and single sign-on
- [Updates and backups](docs/updating.md)
- [Remote access and security](docs/SECURITY.md): HTTPS, running it safely and reporting a problem
- [Troubleshooting](docs/troubleshooting.md)
- [Contributing](docs/CONTRIBUTING.md)
- [Code of conduct](docs/CODE_OF_CONDUCT.md)

## Translations

Playtrail is available in English, Dutch, French and Traditional Chinese (Taiwan). Adding another language takes a single JavaScript file (use [nl.js](app/web/static/nl.js) as a starting point and run `node app/web/nl-check.mjs` to check for missing texts). Pull requests with new languages are very welcome.

## AI use

I built Playtrail with the help of AI, which wrote much of the code. I decide what gets built and how it should look, and I try things out myself before they're released. Automated tests run before every release as well.

Playtrail itself has no AI features and doesn't send your listening history to any AI service.

You're welcome to use AI when contributing, too. Please test your changes and make sure you can explain what they do.

## Contributing & license

[Suggest a feature](https://github.com/limcrfudeag51/playtrail/issues/new?template=feature.yml) · [Join the discussion](https://github.com/limcrfudeag51/playtrail/discussions) · [Report a bug](https://github.com/limcrfudeag51/playtrail/issues/new?template=bug.yml)

Playtrail is under the **GNU AGPL-3.0** license, see [LICENSE](LICENSE). Bug reports, pull requests, ideas and translations are all welcome (see [Contributing](docs/CONTRIBUTING.md)). If you fork Playtrail and publish or host a changed version, your changes must stay under AGPL-3.0 with credit to the project.

The fonts Mattone, Ronzino, Bricolage Grotesque and Inter are under the SIL Open Font License 1.1, and the Go libraries have their own licenses ([app/licenses](app/licenses)). Playtrail is not affiliated with any of the services named here.
