# Security

## Reporting a problem

Use [GitHub’s private reporting form](https://github.com/limcrfudeag51/playtrail/security/advisories/new) or open **Security → Report a vulnerability** in the Playtrail repository. Keep security reports out of public issues and discussions.

Include the affected version, what you observed and how to reproduce it with fictional data. Remove passwords, API keys and private listening history from any attachments.

Security fixes are provided for the [latest release](https://github.com/limcrfudeag51/playtrail/releases/latest).

## Running it safely

### Access to the server

- Keep port `4110` off the public internet. For remote access, use a VPN or an HTTPS reverse proxy.
- With HTTPS, set `PLAYTRAIL_SECURE_COOKIES=true`. Limit `PLAYTRAIL_TRUSTED_PROXIES` to your own proxies. Playtrail uses the forwarded visitor address when limiting login attempts.
- Leave `PLAYTRAIL_LOGIN_GATE` enabled for a private history. Setting it to `false` lets anyone who can reach the server read the main account's listening history.

See [Network and access](configuration.md#network-and-access) for the defaults.

### Accounts and connections

Use long, unique passwords. The main account can reset other users’ passwords, and the server operator can read the stored data. Make sure everyone using a shared server understands who has access.

Create one [API key per connection](connecting.md#create-an-api-key). If you stop using a player, you can revoke its key without interrupting the others.

### Files and backups

Keep the Compose file, server data directory and downloaded backups private. The Compose file may contain the main password. A [backup](managing.md#backup-and-restore) includes the account's listening history even though API keys and active sessions are excluded.
