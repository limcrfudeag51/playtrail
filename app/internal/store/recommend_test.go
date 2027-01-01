package store

import (
	"testing"
	"time"
)

func TestRecommend(t *testing.T) {
	st := open(t)
	now := time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC)
	play := func(artist, album, track string, at time.Time, times int) {
		t.Helper()
		for i := range times {
			if _, _, err := st.AddListen(Listen{Artists: []string{artist}, Album: album, Track: track, TS: at.Unix() + int64(i)*240}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Harbour and Lantern were always played in one evening, and Harbour still is; Stranger never came near it
	for i := range 5 {
		evening := now.AddDate(-2, 0, 40+i*9)
		play("Harbour", "Tides", "Rooftops", evening, 3)
		play("Lantern", "Glow", "Wick", evening.Add(15*time.Minute), 3)
		play("Stranger", "Alone", "Nobody", evening.AddDate(0, 0, 4), 3)
	}
	play("Harbour", "Tides", "Rooftops", now.AddDate(0, 0, -3), 40)
	play("Harbour", "Demos", "Sketch one", now.AddDate(0, -3, 0), 1)
	play("Harbour", "Demos", "Sketch two", now.AddDate(0, -3, 0).Add(time.Hour), 1)
	play("Harbour", "Demos", "Sketch three", now.AddDate(0, -3, 0).Add(2*time.Hour), 1)
	for _, song := range []string{"Rooftops", "Bay", "Pier light"} { // another edition of a known album is nothing new
		play("Harbour", "Tides (Deluxe)", song, now.AddDate(0, -4, 0), 1)
	}
	play("Summer Club", "Pier", "Sand", now.AddDate(-1, 0, 2), 6)

	p, err := st.Recommend(now)
	if err != nil {
		t.Fatal(err)
	}
	names := func(kind string, picks []Pick) string {
		out := ""
		var ids []int64
		for _, x := range picks {
			ids = append(ids, x.ID)
		}
		items, err := st.ItemsByID(kind, ids)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			out += it.Title + ";"
		}
		return out
	}
	if got := names("artist", p.Artists); got != "Lantern;" {
		t.Errorf("goes with Harbour: %q", got)
	} else if why := names("artist", []Pick{{ID: p.Artists[0].Why}}); why != "Harbour;" {
		t.Errorf("because of %q", why)
	}
	if got := names("album", p.Albums); got != "Glow;Alone;" && got != "Alone;Glow;" {
		t.Errorf("not played for a while: %q", got)
	}
	if got := names("album", p.Deeper); got != "Demos;" {
		t.Errorf("hardly played: %q", got)
	}
	if got := names("album", p.Season); got != "Pier;" || p.Season[0].Why != 2025 {
		t.Errorf("around this time: %q %+v", got, p.Season)
	}
	if got := names("track", p.Tracks); got != "Wick;Nobody;" && got != "Nobody;Wick;" {
		t.Errorf("songs: %q", got)
	}
	if st.Unknown("HARBOUR", "tides") || st.Unknown("harbour", "") || !st.Unknown("Harbour", "Glow") || !st.Unknown("Else", "") {
		t.Error("what is in the library")
	}
}
