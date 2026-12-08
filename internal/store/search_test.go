package store

import "testing"

func TestSearchRanksStartOfNameFirst(t *testing.T) {
	st := open(t)
	add(t, st, "The Band", "Tune", 100) // contains "band", plays 1
	add(t, st, "Bandit", "Ander", 200)  // starts with "band", plays 1
	for i := int64(0); i < 5; i++ {
		add(t, st, "The Band", "Tune", 1000+i*1000) // popular, but only contains it
	}
	hits, err := st.Search("  BAND ", 6)
	if err != nil {
		t.Fatal(err)
	}
	var artists []string
	for _, h := range hits {
		if h.Kind == "artist" {
			artists = append(artists, h.Title)
		}
	}
	if len(artists) != 2 || artists[0] != "Bandit" {
		t.Fatalf("artists = %v, want Bandit first (name starts with the term)", artists)
	}
	if h, _ := st.Search("100%_", 6); len(h) != 0 {
		t.Fatalf("wildcards must be literal, got %v", h)
	}
}
