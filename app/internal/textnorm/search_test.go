package textnorm

import "testing"

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		name, typed string
		want        int
	}{
		{"Day 'N' Nite", "Day N Nite", MatchExact},
		{"Day ’N’ Nite", "day 'n' nite", MatchExact},
		{"Day 'N' Nite", "daynnite", MatchExact},
		{"Day 'N' Nite (Nightmare)", "day n ni", MatchStart},
		{"Day 'N' Nite", "day and nite", MatchWords},
		{"Day 'N' Nite", "nite day", MatchWords},
		{"JAY-Z", "jayz", MatchExact},
		{"JAY-Z", "jay z", MatchExact},
		{"AC/DC", "acd", MatchStart},
		{"m.A.A.d city", "maad", MatchStart},
		{"Mr.Kitty", "mr kit", MatchStart},
		{"Don't Stop", "dont st", MatchStart},
		{"Dont Stop", "don't st", MatchStart},
		{"Rock'n'Roll Star", "rock n roll", MatchStart},
		{"Rock & Roll", "rock n roll", MatchWords},
		{"Simon & Garfunkel", "simon and gar", MatchStart},
		{"Simon & Garfunkel", "simon garfunkel", MatchWords},
		{"A$AP Rocky", "asap", MatchStart},
		{"P!nk", "pink", MatchExact},
		{"Beyoncé", "beyonce", MatchExact},
		{"Beyonce\u0301", "beyoncé", MatchExact},
		{"Sigur Rós", "ros", MatchWord},
		{"The Band", "band", MatchWord},
		{"Husband", "band", MatchPart},
		{"宇多田ヒカル", "ヒカル", MatchPart},
		{"Кино", "кино", MatchExact},

		{"The National", "then", NoMatch}, // a space has to be typed
		{"On Every Street", "one", NoMatch},
		{"About You", "a b", NoMatch},
		{"Day 'N' Nite", "day night", NoMatch},
		{"÷", "divide", NoMatch},
	} {
		if got := Match(Searchable(c.name), Searchable(c.typed)); got != c.want {
			t.Errorf("%q with %q typed = %d, want %d (%q, %q)", c.name, c.typed, got, c.want, Searchable(c.name), Searchable(c.typed))
		}
	}
	for _, s := range []string{"÷", "+", "&", "!!!", "  "} {
		if got := Searchable(s); got != "" {
			t.Errorf("Searchable(%q) = %q, want nothing", s, got)
		}
	}
}

func BenchmarkMatch(b *testing.B) {
	for b.Loop() {
		Match(Searchable("Day 'N' Nite (Nightmare)"), "something else")
	}
}
