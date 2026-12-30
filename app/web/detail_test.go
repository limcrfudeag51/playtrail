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

// The artist on an album page flies to the title and back, like an artist in a list. A plain link has nowhere to fly back to.
func TestArtistOnAlbumFlies(t *testing.T) {
	b, err := fs.ReadFile(FS(), "detail.js")
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`<a href="/artist/[^>]*>`).FindAllString(string(b), -1)
	if len(links) == 0 {
		t.Fatal("no link to an artist in detail.js")
	}
	for _, l := range links {
		if !regexp.MustCompile(`class="by[ "]`).MatchString(l) || !regexp.MustCompile(`data-artist=`).MatchString(l) {
			t.Errorf("%s: want class by and data-artist, see nameIn in app.js", l)
		}
	}
}
