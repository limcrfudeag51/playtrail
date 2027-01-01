package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// A browser extension can add a stylesheet that the page may not read: cssRules then throws. In glassIn (app.js) that
// stopped every way into and out of Settings: the address changed, the page did not.
func TestStylesheetsOfExtensionsAreSkipped(t *testing.T) {
	js, err := fs.ReadFile(FS(), "app.js")
	if err != nil {
		t.Fatal(err)
	}
	all := regexp.MustCompile(`document\.styleSheets`).FindAll(js, -1)
	safe := regexp.MustCompile(`of document\.styleSheets\) \{ try \{ [^}]*\.cssRules\); \} catch`).FindAll(js, -1)
	if len(all) == 0 || len(all) != len(safe) {
		t.Fatalf("%d of %d loops over the stylesheets skip one they may not read", len(safe), len(all))
	}
}
