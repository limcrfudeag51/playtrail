# One listening history for all your music apps

Playtrail keeps track of what you listen to, in every app, on your own server. Browse your history, see which artists you keep coming back to and relive your year with Playtrail Rewind.

[Install Playtrail](install.md) · [Try the live demo](https://playtrail-demo.netlify.app)

![Playtrail Home on a desktop, with an artist profile on a phone](screenshots/hero.webp)

## Start here

1. **[Install Playtrail](install.md)**

   One Docker container on your server or NAS. The database is built in.

2. **[Connect your music](connecting.md)**

   Create a key in Playtrail and paste it into Navidrome, multi-scrobbler or another app.

3. **[Play a song](first-listen.md)**

   Play it through to the end. It shows up in **History**, under today's date.

## Where do you want to run it?

| You have | Choose |
| --- | --- |
| A server or NAS with Docker | [Docker Compose](install.md#docker-compose), the recommended way |
| An Umbrel | [The community store](install.md#umbrel) |
| Only an Android phone | [The Android app](android.md), which can keep your history on the phone itself |
| None of these yet | [The live demo](https://playtrail-demo.netlify.app), with fictional listening history and no sign-in |

## What you get

| | |
| --- | --- |
| **History** | Jump to a date and see what you played, when and in which app. |
| **Charts** | Your top artists, albums and tracks by day, week, month, year or all time. |
| **Year overview** | This year next to the last, from your busiest day to the artists you discovered. |
| **Playtrail Rewind** | Your year as a story, with a card to save or share. |
| **Households** | Everyone their own history, settings and keys on one server. |

## Good to know

**You don't need a cloud account.** Your listening history lives on your server, and Playtrail itself only needs a local login.

**You can bring your past with you.** [Import](importing.md) your history from Spotify, Last.fm, ListenBrainz, Tidal or Maloja, or [move from Koito](importing.md#move-from-koito).

**It works on iPhone too.** Open your server in Safari and choose **Share → Add to Home Screen**.

**It does contact a few services by default.** Looking up artwork and release years can send artist and album names to other services, and Playtrail checks GitHub for updates. You can [switch these off](configuration.md#artwork-and-release-years).
