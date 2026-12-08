# Playtrail on a NAS

In this guide `192.168.1.100` is the address of your NAS. Button names can differ a little per version.

## ZimaOS (and CasaOS)

1. Download the program from the Releases page of this repository: `playtrail-linux-amd64` for Intel/AMD (nearly every Zima device), `playtrail-linux-arm64` for ARM such as a Raspberry Pi.
2. Open `http://192.168.1.100`, go to **Files**, open **AppData** and make a folder `playtrail`.
3. Upload the program into that folder **before** you install the app, and rename it to exactly `playtrail`.
4. Also make an empty folder `data` in it.
5. Go to the **App Store** → **Custom Install** → import a Docker Compose file, and paste all of [docker-compose.yml](docker-compose.yml).
6. Replace `CHANGE-THIS-PASSWORD` with your own password (at least 8 characters). Install.
7. Open `http://192.168.1.100:4110`. You see the login page.

**Update:** download a backup in the app first, replace the file `playtrail` with the new one, restart the app.

## Runtipi

A Runtipi server already has Docker, so run Playtrail next to your Runtipi apps:

1. Connect to your server with SSH.
2. Put this repository in a folder outside the Runtipi folder, and open that folder.
3. Follow "Install with Docker" in the [main README](../../README.md).
4. Open `http://192.168.1.100:4110`.

It does not show up in the Runtipi dashboard. Is the port taken? Set `PLAYTRAIL_PORT=4111` in `.env`.

**Update:** download a backup in the app, get the new version of the repository and run `docker compose up -d --build` again.

## Problems

Open the logs of the app first.

- **`PLAYTRAIL_PASSWORD is missing...`**: choose your own password of at least 8 characters.
- **`exec format error`**: wrong program; take the other one (amd64 or arm64).
- **`/app/playtrail: not found` or it is a directory**: the file is missing or has the wrong name. Remove the folder Docker made in its place, upload the program and restart.
- **Port in use**: change the first number in `"4110:4110"` and in `port_map`, for example to 4111.
- **Using https or a reverse proxy**: add `PLAYTRAIL_SECURE_COOKIES: "true"`.
