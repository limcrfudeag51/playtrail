package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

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
