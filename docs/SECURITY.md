# Remote access and security

At home, Playtrail works right away. Read this page before you make it available outside your own network.

## Running it safely

### Access to the server

- Keep port `4110` off the public internet. For remote access, use a VPN or an HTTPS reverse proxy.
- With HTTPS, set `PLAYTRAIL_SECURE_COOKIES=true`. Limit `PLAYTRAIL_TRUSTED_PROXIES` to your own proxies. Playtrail uses the forwarded visitor address when limiting login attempts.
- Leave `PLAYTRAIL_LOGIN_GATE` enabled for a private history. Setting it to `false` lets anyone who can reach the server read the main account's listening history.

See [Network and access](configuration.md#network-and-access) for the defaults.

### Set up HTTPS

A reverse proxy gives Playtrail its own address with HTTPS. With [Caddy](https://caddyserver.com), these lines are enough. Caddy requests the certificate itself.

```text
music.example.com {
	reverse_proxy 192.168.1.100:4110
}
```

Then add these settings under `environment` in the Compose file of Playtrail and run `docker compose up -d`. The second is the address of your proxy, as Playtrail sees it.

```yaml
PLAYTRAIL_SECURE_COOKIES: "true"
PLAYTRAIL_TRUSTED_PROXIES: "192.168.1.50"
```

- With secure cookies on, open Playtrail through its `https://` address. Signing in through plain `http://` no longer works.
- Without the right proxy address, all visitors count as one. Someone who guesses passwords can then block signing in for everybody. Playtrail allows eight attempts a minute.
- Another proxy works too. It has to send `X-Forwarded-For` and `X-Forwarded-Proto`. Raise its limit for uploads if you want to import large files or restore a backup.

### Accounts and connections

Use long, unique passwords and switch on [two-step login](managing.md#two-step-login), especially if Playtrail can be reached from the internet. Check **Settings → Account → Logged-in devices** now and then. With [single sign-on](managing.md#single-sign-on), whoever controls the login service can log in to the linked accounts. The main account can reset other users’ passwords and switch off their two-step login, and the server operator can read the stored data. Make sure everyone using a shared server understands who has access.

Create one [API key per connection](connecting.md#create-an-api-key). If you stop using a player, you can revoke its key without interrupting the others.

### Files and backups

Keep the Compose file, server data directory and downloaded backups private. You can [lock a backup with a password](updating.md#backup). The Compose file may contain the main password. A [backup](updating.md#backup) includes the account's listening history even though API keys, active sessions, two-step login and single sign-on links are excluded. The same goes for an [export](updating.md#export-your-listens).

### Check where a release came from

From 0.6.0-beta.3, GitHub signs the Docker image and the Android app while building them. With the [GitHub CLI](https://cli.github.com) you can check that a file was built in this repository:

```bash
gh attestation verify oci://ghcr.io/limcrfudeag51/playtrail:VERSION -R limcrfudeag51/playtrail
```

```bash
gh attestation verify playtrail.apk -R limcrfudeag51/playtrail
```

This shows who built it and from which commit. It does not say that the code is free of mistakes.

## Reporting a problem

Use [GitHub’s private reporting form](https://github.com/limcrfudeag51/playtrail/security/advisories/new) or open **Security → Report a vulnerability** in the Playtrail repository. Keep security reports out of public issues and discussions.

Include the affected version, what you observed and how to reproduce it with fictional data. Remove passwords, API keys and private listening history from any attachments.

Security fixes are provided for the [latest release](https://github.com/limcrfudeag51/playtrail/releases/latest).
