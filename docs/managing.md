# Users

Each account has its own listening history, pictures, settings and connections. Everyone also makes <a id="backup-and-restore"></a>[their own backup](updating.md#backup).

## More users

1. Sign in as the main user, whose password is set by `PLAYTRAIL_PASSWORD`.
2. Open **Settings → Users** and add a user.
3. Have them sign in with their own username and password. They can now [connect their music](connecting.md).

Once there is more than one account, the sign-in screen also asks for a username. The main account uses `admin` unless you set `PLAYTRAIL_USERNAME`.

| Task | Where to do it |
| --- | --- |
| Change the main password | Update `PLAYTRAIL_PASSWORD` in the server configuration and restart with the new setting. |
| Change your own password as an added user | Open **Settings → Account**. |
| Reset another user's password or remove their account | Sign in as the main user and open **Settings → Users**. |

Added users' data lives in `users/<name>` under the data directory. Removing an account keeps its data in a folder whose name starts with `removed.`.
