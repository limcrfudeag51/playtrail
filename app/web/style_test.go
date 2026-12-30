package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A :has() that looks at the style attribute makes the browser go over the whole page again whenever the style of anything
// changes: 5 ms for each step of each animation on the year overview, in every look. Give the element a class instead.
func TestNoHasLooksInsideStyle(t *testing.T) {
	files, err := filepath.Glob("static/*.css")
	if err != nil || len(files) == 0 {
		t.Fatal("no stylesheets", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range strings.Split(string(b), ":has(")[1:] {
			depth, end := 1, 0
			for end < len(part) && depth > 0 {
				switch part[end] {
				case '(':
					depth++
				case ')':
					depth--
				}
				end++
			}
			if strings.Contains(part[:end], "[style") {
				t.Errorf("%s: :has(%s", f, part[:end])
			}
		}
	}
}
