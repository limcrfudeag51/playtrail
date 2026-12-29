package artwork

import (
	"regexp"
	"strings"

	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// This file decides whether something a source returned is what was looked for. Every source goes through Match.

var (
	// Only harmless additions; "(Remix)", "(Live)" or "(Taylor's Version)" is a different album and stays.
	noise = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*(deluxe|edition|remaster|expanded|bonus|anniversary|explicit|soundtrack|music from|cast recording|\b(feat|ft)\b|(album|single|original|digital) version)[^)\]]*[)\]]` +
		`|\s+-\s+(single|ep|[^-]*(remaster|soundtrack)[^-]*)$`)
	punct  = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	prefix = regexp.MustCompile(`^(the|dj)\s+`)
	inWord = regexp.MustCompile(`(\p{L})!(\p{L})`) // P!nk
	joiner = regexp.MustCompile(`\s(?:&|\+|and)\s`)
	credit = regexp.MustCompile(`(?i)\s*[,;·•]\s*|\s+(?:&|\+|/|x|×|and|with|vs\.?|feat\.?|ft\.?|featuring)\s+`)
	short  = strings.NewReplacer("volume", "vol", "part ", "pt ", "$", "s")
)

// plain is a name without case, accents, punctuation, a leading "The"/"DJ" and the difference between "&" and "and".
// A name of only signs ("÷") stays as it is.
func plain(name string) string {
	x := inWord.ReplaceAllString(short.Replace(textnorm.FoldAccents(store.Key(name))), "${1}i${2}")
	if p := punct.ReplaceAllString(prefix.ReplaceAllString(joiner.ReplaceAllString(x, " "), ""), ""); p != "" {
		return p
	}
	return x
}

// bare drops "(Deluxe Edition)", " - Single" and the like, so a search finds the album itself.
func bare(title string) string {
	if b := strings.TrimSpace(noise.ReplaceAllString(title, "")); b != "" {
		return b
	}
	return title
}

// Bare is bare, for a library that only finds literal text.
func Bare(title string) string { return bare(title) }

// same compares names the way plain and bare read them.
func same(a, b string) bool {
	p := plain(bare(a))
	return p != "" && p == plain(bare(b))
}

// sameAlbum also accepts the artist's name in one of the titles: "DJ-Kicks: Four Tet" is Four Tet's "DJ-Kicks".
func sameAlbum(a, b, artist string) bool {
	x, y, by := plain(bare(a)), plain(bare(b)), plain(artist)
	return same(a, b) || by != "" && (x+by == y || by+x == y || y+by == x || by+y == x)
}

// artistOK: whole names only, so "Air" is not "Airbourne". Of a credit like "A & B" one shared name is enough.
// Unknown wanted/found artist = no objection.
func artistOK(want, got string) bool {
	names := map[string]bool{plain(want): true}
	for _, n := range credit.Split(want, -1) {
		names[plain(n)] = true
	}
	if plain(want) == "" || plain(got) == "" || names[plain(got)] {
		return true
	}
	for _, n := range credit.Split(got, -1) {
		if p := plain(n); p != "" && names[p] {
			return true
		}
	}
	return false
}

// Match returns which of n results have the title and artist of album m. Results with exactly that title
// go before ones that differ in "(Deluxe Edition)" and such, and among those the ones with exactly that artist
// before "A, B" for A. Without an artist nothing matches: a title alone says too little.
func Match(m store.Missing, n int, result func(i int) (title, artist string)) []int {
	if m.Artist == "" {
		return nil
	}
	var found [4][]int // best first
	for i := range n {
		title, artist := result(i)
		if !sameAlbum(m.Name, title, m.Artist) || !artistOK(m.Artist, artist) {
			continue
		}
		at := 0
		if plain(m.Name) != plain(title) {
			at += 2
		}
		if plain(m.Artist) != plain(artist) {
			at++
		}
		found[at] = append(found[at], i)
	}
	for _, f := range found {
		if len(f) > 0 {
			return f
		}
	}
	return nil
}
