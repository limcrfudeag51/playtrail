package textnorm

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Searching compares names the way people type them: without case, accents or punctuation, so "day n nite" finds
// "Day 'N' Nite", "jayz" finds "JAY-Z" and "asap" finds "A$AP".

// How well a name matches what was typed, best first.
const (
	MatchExact = iota
	MatchStart // the name starts with it
	MatchWord  // a word in the name starts with it
	MatchPart  // it is somewhere inside a word
	MatchWords // every typed word is there, in any order
	NoMatch    = 9
)

// Searchable writes a name as words of only letters and digits. A space stays a space; punctuation becomes "-", which
// may be left out when typing. It returns "" for a name of only signs ("÷").
func Searchable(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	rs := []rune(strings.ToLower(s))
	letter := func(i int) bool { return i >= 0 && i < len(rs) && unicode.IsLetter(rs[i]) }
	gap, real := byte(0), false
	put := func(t string) {
		if gap != 0 && b.Len() > 0 {
			b.WriteByte(gap)
		}
		gap = 0
		b.WriteString(t)
	}
	for i, r := range rs {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			real = true
			if gap != 0 && b.Len() > 0 {
				b.WriteByte(gap)
			}
			gap = 0
			b.WriteByte(byte(r))
		case r == '$' && (letter(i-1) || letter(i+1)): // A$AP, Ke$ha
			put("s")
		case r == '!' && letter(i-1) && letter(i+1): // P!nk
			put("i")
		case r == '&':
			if gap == 0 {
				gap = '-'
			}
			put("and")
			gap = '-'
		case unicode.IsSpace(r):
			gap = ' '
		case r == 'æ':
			real = true
			put("ae")
		case r == 'œ':
			real = true
			put("oe")
		case unicode.Is(unicode.Mn, r): // an accent written as a separate character
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			real = true
			put(FoldAccents(string(r)))
		case gap == 0:
			gap = '-'
		}
	}
	if !real {
		return ""
	}
	return b.String()
}

func isGap(c byte) bool { return c == ' ' || c == '-' }

// from reports whether name starts with q. Punctuation in the name may be missing in q and the other way round,
// but a space in the name has to be typed: "then" is not the start of "The National".
func from(name, q string) bool {
	i := 0
	for j := 0; j < len(q); {
		at := byte(0)
		if i < len(name) {
			at = name[i]
		}
		switch {
		case q[j] == '-':
			if isGap(at) {
				i++
			}
			j++
		case q[j] == at || q[j] == ' ' && at == '-':
			i++
			j++
		case at == '-':
			i++
		default:
			return false
		}
	}
	return true
}

// equal compares only the letters and digits: "blink182" is "blink-182".
func equal(a, b string) bool {
	i, j := 0, 0
	for {
		for i < len(a) && isGap(a[i]) {
			i++
		}
		for j < len(b) && isGap(b[j]) {
			j++
		}
		if i == len(a) || j == len(b) {
			return i == len(a) && j == len(b)
		}
		if a[i] != b[j] {
			return false
		}
		i++
		j++
	}
}

// atWord reports whether a word in name after the first starts with q.
func atWord(name, q string) bool {
	for i := 1; i < len(name); i++ {
		if (name[i-1] == ' ' || name[i-1] == '-' && len(q) > 1) && from(name[i:], q) { // one letter: not the "s" of "Let's"
			return true
		}
	}
	return false
}

// hasWord looks for a whole word.
func hasWord(name, w string) bool {
	for rest := name; ; {
		i := strings.IndexAny(rest, " -")
		if i < 0 {
			return rest == w
		}
		if rest[:i] == w {
			return true
		}
		rest = rest[i+1:]
	}
}

// Match says how well a name matches q; both come from Searchable.
func Match(name, q string) int {
	switch {
	case name == "" || q == "":
		return NoMatch
	case equal(name, q):
		return MatchExact
	case from(name, q):
		return MatchStart
	case atWord(name, q):
		return MatchWord
	}
	if !strings.Contains(q, " ") {
		if strings.Contains(name, q) {
			return MatchPart
		}
		return NoMatch
	}
	for rest := q; rest != ""; {
		var w string
		w, rest, _ = strings.Cut(rest, " ")
		if !hasTyped(name, w) {
			return NoMatch
		}
	}
	return MatchWords
}

func hasTyped(name, w string) bool {
	if from(name, w) || atWord(name, w) || utf8.RuneCountInString(w) > 2 && strings.Contains(name, w) {
		return true
	}
	return (w == "n" || w == "and") && (hasWord(name, "n") || hasWord(name, "and")) // Rock 'n' Roll, Rock & Roll
}

// MatchAny reports whether a word of q is in name.
func MatchAny(name, q string) bool {
	for rest := q; rest != ""; {
		var w string
		if w, rest, _ = strings.Cut(rest, " "); hasTyped(name, w) {
			return true
		}
	}
	return false
}
