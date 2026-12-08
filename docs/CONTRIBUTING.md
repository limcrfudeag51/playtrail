# Contributing

Bug reports and pull requests are welcome, in English. Please open an issue before you start on something big.

1. Install Go 1.27.4 or newer.
2. Go to the folder `app` and start the app: `PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='your own password' go run ./cmd/playtrail serve`
3. Make your change. Add a test for a new feature or a fixed bug.
4. Before you send it: `gofmt -l .` shows nothing, and `go vet ./...` and `go test ./...` pass.
5. Commit messages: `feat:`, `fix:`, `docs:`, `refactor:`, `test:` or `chore:`, then a short sentence.

Where things are:

- `app/web/static/`: the web app. There is no build step, but the files are built into the program, so restart after a change. [DESIGN.md](DESIGN.md) has the design rules.
- `app/internal/importers/`: one type per import source (`ID`, `Name`, `Hint`, `Parse`), added with `register(...)`.
- `app/internal/artwork/sources.go`: picture sources; add new ones in `Sources()`.

Never add real listening data, passwords, keys or private addresses. Use made-up names, `example.com` and `192.168.1.100`.
