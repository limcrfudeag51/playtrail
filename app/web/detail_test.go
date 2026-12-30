package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// The banner and the cover of an artist or album ask for the same size: another one is a second download of the same picture.
func TestDetailPageAsksOneSize(t *testing.T) {
	b, err := fs.ReadFile(FS(), "detail.js")
	if err != nil {
		t.Fatal(err)
	}
	sizes := regexp.MustCompile(`(?:imgTag\([\w.]+|(?:avatar|sleeve)\(a\.id, a\.\w+, a\.image|: sleeve\)\(0, name, image), (\d+)\)`).FindAllStringSubmatch(string(b), -1)
	if len(sizes) != 6 { // banner and cover, on both pages and on the early page
		t.Fatalf("found %d picture sizes in detail.js, want 6", len(sizes))
	}
	for _, m := range sizes {
		if m[1] != "640" {
			t.Errorf("%s: want 640, like the rest of the page", m[0])
		}
	}
}
