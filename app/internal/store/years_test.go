package store

import (
	"testing"
	"time"
)

func TestAlbumYears(t *testing.T) {
	st := open(t)
	listen := func(album, track string, ts int64) int64 {
		t.Helper()
		l := Listen{Artists: []string{"Band"}, Track: track, Album: album, TS: ts}
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		_, id, _, _, _ := st.FindNowPlaying(l)
		return id
	}
	oldID := listen("Old", "A", 100)
	listen("Old", "A", 200)
	listen("Old", "B", 300)
	newID := listen("New", "C", 400)
	deluxe := listen("New (Deluxe)", "D", 500)
	st.DB.Exec(`UPDATE albums SET various=1 WHERE id=?`, deluxe) // a compilation's year says nothing about its songs

	m, err := st.MissingYears(10)
	if err != nil || len(m) != 2 || m[0].ID != oldID || m[0].Artist != "Band" || m[1].ID != newID {
		t.Fatalf("missing years: %+v %v (want the most played album first, no compilation)", m, err)
	}
	if err := st.SetAlbumYear(oldID, 1977); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAlbumYear(newID, 0); err != nil { // looked up, nothing found: not again
		t.Fatal(err)
	}
	if m, _ := st.MissingYears(10); len(m) != 0 {
		t.Fatalf("still missing: %+v", m)
	}
	h, err := st.ReleaseYears(0, 1000)
	if err != nil || len(h) != 1 || h[1977] != 3 {
		t.Fatalf("release years %v %v, want 3 plays from 1977", h, err)
	}
	if h, _ := st.ReleaseYears(250, 1000); h[1977] != 1 {
		t.Fatalf("release years in range: %v", h)
	}

	// merging keeps the known year, and the merged-away album leaves no row behind
	if err := st.MergeAlbums(oldID, newID); err != nil {
		t.Fatal(err)
	}
	var y, n int
	st.DB.QueryRow(`SELECT year FROM album_years WHERE album_id=?`, newID).Scan(&y)
	st.DB.QueryRow(`SELECT count(*) FROM album_years WHERE album_id=?`, oldID).Scan(&n)
	if y != 1977 || n != 0 {
		t.Fatalf("after merge: year %d, rows of the old album %d", y, n)
	}
}

func TestMissingYearsStartsWithThisYear(t *testing.T) {
	st := open(t)
	for i := range 5 { // lots of plays, but long ago
		st.AddListen(Listen{Artists: []string{"Band"}, Track: "Old", Album: "Earlier", TS: int64(100 + i*600)})
	}
	now := Listen{Artists: []string{"Band"}, Track: "New", Album: "This year", TS: time.Now().Unix()}
	st.AddListen(now)
	_, id, _, _, _ := st.FindNowPlaying(now)
	if m, _ := st.MissingYears(10); len(m) != 2 || m[0].ID != id {
		t.Fatalf("want this year's album first (Playtrail Rewind needs it), got %+v", m)
	}
}
