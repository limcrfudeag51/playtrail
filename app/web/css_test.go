package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// A missing } puts every rule after it inside the block above, e.g. only for devices with a mouse.
func TestStylesheetsCloseEveryBlock(t *testing.T) {
	comments := regexp.MustCompile(`(?s)/\*.*?\*/`)
	files, err := fs.Glob(FS(), "*.css")
	if err != nil || len(files) == 0 {
		t.Fatalf("no stylesheets found: %v", err)
	}
	for _, f := range files {
		b, err := fs.ReadFile(FS(), f)
		if err != nil {
			t.Fatal(err)
		}
		css := comments.ReplaceAllString(string(b), "")
		if open, shut := strings.Count(css, "{"), strings.Count(css, "}"); open != shut {
			t.Errorf("%s: %d { and %d }", f, open, shut)
		}
	}
}
