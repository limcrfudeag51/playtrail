# Contributing to Playtrail

Bug reports, translations, documentation and code changes are welcome. Please use English for issues and pull requests. Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).

| What you want to do | Where to start |
| --- | --- |
| Report a bug | [Open a bug report](https://github.com/limcrfudeag51/playtrail/issues/new?template=bug.yml) with the version, device and steps to reproduce it. |
| Suggest a feature | [Describe the idea](https://github.com/limcrfudeag51/playtrail/issues/new?template=feature.yml). Please discuss larger changes before starting work. |
| Report a security issue | Follow the [private reporting instructions](SECURITY.md#reporting-a-problem). |
| Translate the interface | Start with the [Dutch translations](../app/web/static/nl.js) and see [Translations](../README.md#translations). |

## Run Playtrail locally

Fork the repository and create a branch in your fork. Install the Go version listed in [go.mod](../app/go.mod) or newer. From the repository root, enter the app directory.

```bash
cd app
```

Choose a local test password and use a separate data directory. In Bash, replace the example password before running this command.

```bash
PLAYTRAIL_DATA_DIR=./data PLAYTRAIL_PASSWORD='CHANGE-THIS-PASSWORD' go run ./cmd/playtrail serve
```

Open [localhost on port 4110](http://localhost:4110). Use fictional listening data throughout development. Keep real histories, passwords, keys and private addresses out of screenshots, logs and commits.

## Find the right files

| Area | Starting point |
| --- | --- |
| Web interface | [Static files](../app/web/static/). Restart the Go process after edits because it embeds these files. There is no separate frontend build. |
| Translations | Wrap visible strings in `tr('...')` and add a Dutch entry in [nl.js](../app/web/static/nl.js). |
| Imports | [Importers](../app/internal/importers/) implement `ID`, `Name`, `Hint` and `Parse`. Add a source with `register(...)`. |
| Artwork | Register providers in `Sources()` in [sources.go](../app/internal/artwork/sources.go). |
| Android | See [Build it yourself](../android/README.md#build-it-yourself). |

## Change the documentation

The pages are the Markdown files in this folder, and [nav.json](nav.json) sets their order in the menu. Pages for the stable release live on `main`, pages for the beta on `beta`. The website is built from both by the script in [site](../site/) on `main`.

To preview it, install Node.js 24 or newer and run this from the `site` directory. The preview opens at [localhost on port 4198](http://localhost:4198/playtrail/) and shows the stable pages. The build stops when a link or image does not exist.

```bash
npm ci --ignore-scripts
```

```bash
node build.mjs && node serve.mjs
```

## Check your change

Add a test for a new feature or bug fix. Installed clients pick up frontend changes by themselves. Add a new file to `FILES` in [sw.js](../app/web/static/sw.js); `go test ./web` tells you when one is missing.

Run the following checks from `app/`. The formatting check should print no filenames.

```bash
gofmt -l .
```

```bash
go build ./...
```

```bash
go vet ./...
```

```bash
go test ./...
```

For interface text, run this from the same directory with Node.js. Look for `0 without Dutch`.

```bash
node web/nl-check.mjs
```

## Open a pull request

Use a short commit message starting with `feat:`, `fix:`, `docs:`, `refactor:`, `test:` or `chore:`. Explain what changed, how to verify it and which checks you ran. Include the relevant issue if one exists.

Contributions are licensed under the project's [GNU AGPL-3.0 license](../LICENSE).
