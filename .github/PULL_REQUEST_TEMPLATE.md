## What changed

<!-- What problem does this solve? Link the issue if there is one. -->

## How to verify

<!-- Give the steps and the expected result. For UI changes, show the result with fictional data. -->

## Checks

<!-- Tick the relevant checks. Mention anything you could not test. -->

- [ ] Added or updated tests for new behaviour or a bug fix.
- [ ] Ran `gofmt -l .`, `go build ./...`, `go vet ./...` and `go test ./...` in `app/`.
- [ ] Added Dutch translations for new web interface text and checked `node app/web/nl-check.mjs` from the repository root.
- [ ] Added new frontend files to `FILES` in `app/web/static/sw.js`.
- [ ] Checked the diff, logs and screenshots for real listening data, passwords, keys and private addresses.
