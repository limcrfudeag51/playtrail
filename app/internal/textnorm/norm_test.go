package textnorm

import (
	"slices"
	"testing"
)

func TestFold(t *testing.T) {
	if got := Fold("Étienne & Çelik — Noël Łódź"); got != "etienne & celik — noel lodz" {
		t.Fatalf("unexpected fold: %q", got)
	}
	if got := FoldAccents("Étienne"); got != "Etienne" {
		t.Fatalf("unexpected FoldAccents: %q", got)
	}
}

func TestSplitArtists(t *testing.T) {
	cases := map[string][]string{
		"Michael Jackson feat. 50 Cent": {"Michael Jackson", "50 Cent"},
		"A ft. B; C":                    {"A", "B", "C"},
		"A featuring B":                 {"A", "B"},
		"A · B":                         {"A", "B"},
		"Earth, Wind & Fire":            {"Earth, Wind & Fire"},
	}
	for in, want := range cases {
		if got := SplitArtists(in); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestFirstJoinedAndLeadArtist(t *testing.T) {
	for in, want := range map[string]string{
		"Gorillaz, De La Soul": "Gorillaz",
		"A & B":                "A",
		"A featuring B":        "A",
		"STIPP, Edvvin":        "STIPP",
		"Solo":                 "",
	} {
		if got := FirstJoinedArtist(in); got != want {
			t.Errorf("FirstJoinedArtist(%q) = %q, want %q", in, got, want)
		}
	}
	if got := LeadArtist("Solo"); got != "Solo" {
		t.Errorf("LeadArtist(\"Solo\") = %q, want Solo", got)
	}
}

func TestCreditParts(t *testing.T) {
	for in, want := range map[string]int{
		"North": 1, "North, South": 2, "North & South": 2, "North, South, and West": 3, "North feat. South": 2, "North x South": 2,
		"Earth, Wind & Fire": 3, "Tyler, The Creator x North": 3, "Maxx": 1, "Alexander": 1,
	} {
		if got := CreditParts(in); len(got) != want {
			t.Errorf("%q: got %q, want %d parts", in, got, want)
		}
	}
}
