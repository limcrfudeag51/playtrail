# Security

## Reporting a problem

Please do not open a public issue for a security problem. Use **Security → Report a vulnerability** on this GitHub page; only the maintainers can read that. Say what you found, how to repeat it and which version you use.

Only the latest release gets security fixes.

## Running it safely

- Playtrail has one user and one password. Choose a long password that you use nowhere else.
- Do not open port 4110 to the internet directly. Use a VPN, or a reverse proxy with https and `PLAYTRAIL_SECURE_COOKIES=true`.
- Set `PLAYTRAIL_TRUSTED_PROXIES` to your own proxy only: those addresses can tell the app who the visitor is, and login attempts are limited per visitor.
- With `PLAYTRAIL_LOGIN_GATE=false` everyone who can reach the app can read your listening history.
- Make one API key per scrobbler, so you can remove one without breaking the others.
- Keep your `.env` file and your data folder private. A downloaded back-up has no keys or sessions in it, but it does hold your whole listening history.
