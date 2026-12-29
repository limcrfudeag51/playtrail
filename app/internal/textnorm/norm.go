// Package textnorm centralises text folding and artist credit splitting across packages.
package textnorm

import (
	"regexp"
	"strings"
	"unicode"
)

var accentReplacer = func() *strings.Replacer {
	m := map[string]string{
		"a": "àáâãäåāăą",
		"c": "çćč",
		"e": "èéêëēĕėęě",
		"i": "ìíîïĩīĭį",
		"n": "ñńň",
		"o": "òóôõöøōŏő",
		"s": "śšşß",
		"u": "ùúûüũūŭůűų",
		"y": "ýÿ",
		"z": "źżž",
		"l": "ł",
		"d": "đ",
	}
	var pairs []string
	for plain, accented := range m {
		upPlain := strings.ToUpper(plain)
		for _, r := range accented {
			pairs = append(pairs, string(r), plain)
			if r != 'ß' {
				if ur := unicode.ToUpper(r); ur != r {
					pairs = append(pairs, string(ur), upPlain)
				}
			}
		}
	}
	return strings.NewReplacer(pairs...)
}()

// FoldAccents strips diacritics from common Latin characters while keeping ASCII case intact.
func FoldAccents(s string) string { return accentReplacer.Replace(s) }

// Fold lowercases s and strips accents so e.g. "Étienne" sorts with "etienne".
func Fold(s string) string { return accentReplacer.Replace(strings.ToLower(s)) }

var (
	featJoiner = regexp.MustCompile(`(?i)\s+(?:feat\.?|ft\.?|featuring)\s+|\s*;\s*`)
	leadJoiner = regexp.MustCompile(`(?i),\s+|\s+(?:&|feat\.?|ft\.?|featuring)\s+`)
)

// SplitArtists splits multi-artist strings ("A · B", "A feat. B", "A; B") while keeping band names with commas or "&" intact.
func SplitArtists(s string) []string {
	var out []string
	for _, part := range strings.Split(s, " · ") {
		for _, q := range featJoiner.Split(part, -1) {
			if q = strings.TrimSpace(q); q != "" {
				out = append(out, q)
			}
		}
	}
	return out
}

var creditJoiner = regexp.MustCompile(`(?i),\s+(?:and|&)\s+|,\s+|\s*[;/·•]\s*|\s+(?:&|\+|x|×|vs\.?|and|with|feat\.?|ft\.?|featuring|presents|pres\.?|meets)\s+`)

// CreditParts splits a credit at everything that can join two artists, also inside a band name: use it only
// to compare the number of parts with a known number of artists.
func CreditParts(s string) []string {
	var out []string
	for _, p := range creditJoiner.Split(s, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var nameJoiner = regexp.MustCompile(`(?i),\s+(?:and|&)\s+|,\s+|\s+(?:&|\+|x|×|vs\.?|and|with|feat\.?|ft\.?|featuring|presents|pres\.?|meets)\s+`)

// Joiners returns where the joiners between artists stand in a name, as pairs of start and end. "/", ";" and "·" are
// left out: those are too often part of one name.
func Joiners(s string) [][]int { return nameJoiner.FindAllStringIndex(s, -1) }

// FirstJoinedArtist returns the primary artist before ", ", " & ", " feat. ", etc., or "" if s is a single artist name.
func FirstJoinedArtist(s string) string {
	if loc := leadJoiner.FindStringIndex(s); loc != nil && loc[0] > 0 {
		return strings.TrimSpace(s[:loc[0]])
	}
	return ""
}

// LeadArtist returns the primary artist in a credit string, falling back to trimmed s for single-artist credits.
func LeadArtist(s string) string {
	if first := FirstJoinedArtist(s); first != "" {
		return first
	}
	return strings.TrimSpace(s)
}
