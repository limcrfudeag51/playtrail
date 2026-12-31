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

func TestSearchTheWayPeopleType(t *testing.T) {
	st := open(t)
	add(t, st, "Kid Cudi", "Day 'N' Nite", 100)
	add(t, st, "Kid Cudi", "Erase Me", 200)
	add(t, st, "Someone Else", "Day Tripper", 300)
	add(t, st, "Ed", "÷", 400)
	tracks := func(q string) (out []string) {
		t.Helper()
		hits, err := st.Search(q, 6)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range hits {
			if h.Kind == "track" {
				out = append(out, h.Title)
			}
		}
		return out
	}
	for _, q := range []string{"Day N Nite", "day 'n' nite", "daynnite", "nite day", "kid cudi day", "day n nite kid cudi"} {
		if got := tracks(q); len(got) != 1 || got[0] != "Day 'N' Nite" {
			t.Errorf("%q finds %v", q, got)
		}
	}
	if got := tracks("kid cudi"); len(got) != 0 { // only the artist, not everything it made
		t.Errorf("the artist's name finds tracks %v", got)
	}
	if got := tracks("÷"); len(got) != 1 {
		t.Errorf("a name of only signs finds %v", got)
	}
	for _, sort := range []string{"plays", "az"} {
		if got, err := st.ListSorted("track", "day n nite", sort, 60, 0); err != nil || len(got) != 1 {
			t.Errorf("library filter = %v, %v", got, err)
		}
	}
	if got, err := st.PeriodList("track", "day n nite", "plays", 1, 60, 0); err != nil || len(got) != 1 {
		t.Errorf("library filter with a period = %v, %v", got, err)
	}
	if got, _, err := st.PictureItems(true, "kid-cudi", 60, 0); err != nil || len(got) == 0 {
		t.Errorf("pictures window = %v, %v", got, err)
	}
}

func TestFindListensTellsWhen(t *testing.T) {
	st := open(t)
	add(t, st, "Stipp", "H-Tool 1", 1000)
	add(t, st, "Stipp", "H-Tool 2", 2000)
	add(t, st, "Stipp", "H-Tool 1", 5000)
	add(t, st, "Other", "Something", 6000)
	when := func(q string, track int64, limit int, ts, tr int64) (out []int64, total int, id int64) {
		t.Helper()
		plays, total, err := st.FindListens(q, track, limit, ts, tr)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range plays {
			out, id = append(out, p.TS), p.TrackID
		}
		return out, total, id
	}
	got, total, id := when("htool 1", 0, 60, 0, 0)
	if total != 2 || len(got) != 2 || got[0] != 5000 || got[1] != 1000 {
		t.Fatalf("htool 1: %v of %d, want 5000 and 1000", got, total)
	}
	if got, total, _ := when("", id, 1, 0, 0); total != 2 || len(got) != 1 || got[0] != 5000 {
		t.Fatalf("one track: %v of %d", got, total)
	}
	if got, _, _ := when("", id, 5, 5000, id); len(got) != 1 || got[0] != 1000 { // the next part goes on after the last one
		t.Fatalf("next part: %v", got)
	}
	for q, n := range map[string]int{"stipp": 3, "stipp 2": 1, "record": 4, "cord": 0, "nothing here": 0} { // artist, artist and title, album, the middle of an album title
		if _, total, _ := when(q, 0, 60, 0, 0); total != n {
			t.Errorf("%q finds %d listens, want %d", q, total, n)
		}
	}
	if _, _, err := st.AddListen(Listen{Artists: []string{"Someone"}, Track: "Opening", Album: "Blue Bird", TS: 7000}); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := when("bird blue", 0, 60, 0, 0); len(got) != 1 || got[0] != 7000 { // the words of an album in another order
		t.Errorf("bird blue: %v", got)
	}
	al, err := st.GetAlbum(1)
	if err != nil || al.Tracks[0].Last != 5000 {
		t.Fatalf("last listen of a track on its album: %+v, %v", al, err)
	}
}
