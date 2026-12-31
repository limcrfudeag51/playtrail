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

// The strip that joins the toasts lies over the whole toast. In front of "Undo" it caught the click, and only closed the toast.
func TestToastButtonCanBeClicked(t *testing.T) {
	css, err := fs.ReadFile(FS(), "overlays.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`\.toast::after\{([^}]*)\}`).FindSubmatch(css)
	if rule == nil || !strings.Contains(string(rule[1]), "z-index:-1") {
		t.Fatalf(".toast::after must lie under the button, got %q", rule)
	}
}
