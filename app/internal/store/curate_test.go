package store

import (
	"fmt"
	"testing"
)

func countsByArtist(t *testing.T, st *Store) map[string]int {
	rows, err := st.ListSorted("artist", "", "plays", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, r := range rows {
		out[r.Title] = r.Count
	}
	return out
}

func TestMergeArtistsMovesPlaysAndFutureScrobbles(t *testing.T) {
	st := open(t)
	add(t, st, "Andre Van Duin", "Tune", 100)
	add(t, st, "André van Duin", "Other tune", 200)
	rows, _ := st.ListSorted("artist", "", "plays", 10, 0)
	if len(rows) != 2 {
		t.Fatalf("want 2 artists, got %d", len(rows))
	}
	from, into := rows[0].ID, rows[1].ID
	if err := st.MergeArtists(from, into); err != nil {
		t.Fatal(err)
	}
	if got := countsByArtist(t, st); len(got) != 1 {
		t.Fatalf("after merge: %v", got)
	}
	// the old name now points at the remaining artist
	for _, n := range []string{"Andre Van Duin", "André van Duin"} {
		add(t, st, n, "Derde", 300+int64(len(n)))
	}
	if got := countsByArtist(t, st); len(got) != 1 {
		t.Fatalf("new scrobbles created an artist again: %v", got)
	}
	if err := st.MergeArtists(into, into); err == nil {
		t.Fatal("merging with itself must fail")
	}
}

func TestSplitArtistKeepsPlaysAndAppliesToNewScrobbles(t *testing.T) {
	st := open(t)
	add(t, st, "Gorillaz, De La Soul", "Superfast Jellyfish", 100)
	rows, _ := st.ListSorted("artist", "", "plays", 10, 0)
	ids, err := st.SplitArtist(rows[0].ID, []string{"Gorillaz", " De La Soul "})
	if err != nil || len(ids) != 2 {
		t.Fatalf("split: %v %v", ids, err)
	}
	got := countsByArtist(t, st)
	if len(got) != 2 || got["Gorillaz"] != 1 || got["De La Soul"] != 1 {
		t.Fatalf("after split: %v", got)
	}
	add(t, st, "gorillaz, de la soul", "Another one", 200) // same combination, different spelling
	got = countsByArtist(t, st)
	if len(got) != 2 || got["Gorillaz"] != 2 {
		t.Fatalf("new scrobble was not split: %v", got)
	}
	if _, err := st.SplitArtist(ids[0], []string{"One"}); err == nil {
		t.Fatal("splitting into 1 name must fail")
	}
}

func TestBlankArtistNameIsInvalid(t *testing.T) {
	st := open(t)
	if _, _, err := st.AddListen(Listen{Artists: []string{"   "}, Track: "x", TS: 5}); err != ErrInvalid {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	if _, _, err := st.AddListen(Listen{Artists: []string{" ", "Real band"}, Track: "x", TS: 5}); err != nil {
		t.Fatal(err)
	}
	if got := countsByArtist(t, st); len(got) != 1 || got["Real band"] != 1 {
		t.Fatalf("empty name became an artist: %v", got)
	}
}

func TestMBIDIsFilledInLater(t *testing.T) {
	st := open(t)
	st.AddListen(Listen{Artists: []string{"Band"}, Track: "x", Album: "Record", TS: 5})
	st.AddListen(Listen{Artists: []string{"Band"}, ArtistMBIDs: []string{"abc-123"}, Track: "x", Album: "Record", AlbumMBID: "alb-1", TS: 6})
	var a, b string
	st.DB.QueryRow(`SELECT coalesce(mbid,'') FROM artists`).Scan(&a)
	st.DB.QueryRow(`SELECT coalesce(mbid,'') FROM albums`).Scan(&b)
	if a != "abc-123" || b != "alb-1" {
		t.Fatalf("artist mbid=%q album mbid=%q", a, b)
	}
}

func TestMergeKeepsPrimaryFlag(t *testing.T) {
	st := open(t)
	// "Lead" is primary, "Guest" secondary on the same track; then Lead is merged into Guest
	st.AddListen(Listen{Artists: []string{"Lead", "Guest"}, Track: "x", Album: "Record", TS: 5})
	rows, _ := st.ListSorted("artist", "", "plays", 10, 0)
	var hoofd, gast int64
	for _, r := range rows {
		if r.Title == "Lead" {
			hoofd = r.ID
		} else {
			gast = r.ID
		}
	}
	if err := st.MergeArtists(hoofd, gast); err != nil {
		t.Fatal(err)
	}
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM track_artists WHERE is_primary=1`).Scan(&n)
	if n != 1 {
		t.Fatalf("want 1 primary artist, got %d", n)
	}
}

func TestSplitIgnoresDuplicateNames(t *testing.T) {
	st := open(t)
	add(t, st, "A, B", "x", 1)
	rows, _ := st.ListSorted("artist", "", "plays", 10, 0)
	if _, err := st.SplitArtist(rows[0].ID, []string{"A", "a", "A"}); err == nil {
		t.Fatal("the same name three times is not a split")
	}
}

func TestMergeAlbumsCombinesTracksAndListens(t *testing.T) {
	st := open(t)
	for i, l := range []Listen{
		{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 100},
		{Artists: []string{"Band"}, Track: "Tune", Album: "Record (Deluxe Edition)", TS: 200},
		{Artists: []string{"Band"}, Track: "Bonus", Album: "Record (Deluxe Edition)", TS: 300},
	} {
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(i, err)
		}
	}
	albums, _ := st.ListSorted("album", "", "plays", 10, 0)
	if len(albums) != 2 {
		t.Fatalf("want 2 albums, got %d", len(albums))
	}
	var plain, deluxe int64
	for _, a := range albums {
		if a.Title == "Record" {
			plain = a.ID
		} else {
			deluxe = a.ID
		}
	}
	if err := st.MergeAlbums(deluxe, plain); err != nil {
		t.Fatal(err)
	}
	al, err := st.GetAlbum(plain)
	if err != nil || len(al.Tracks) != 2 || al.Plays != 3 {
		t.Fatalf("after merge: %+v %v", al, err)
	}
	for _, tr := range al.Tracks {
		if tr.Title == "Tune" && tr.Count != 2 {
			t.Fatalf("Tune must be counted 2 times, is %d", tr.Count)
		}
	}
	if left, _ := st.ListSorted("album", "", "plays", 10, 0); len(left) != 1 {
		t.Fatalf("want 1 album, got %d", len(left))
	}
	// a new scrobble with the old title goes to the merged album
	st.AddListen(Listen{Artists: []string{"Band"}, Track: "Bonus", Album: "Record (Deluxe Edition)", TS: 400})
	if left, _ := st.ListSorted("album", "", "plays", 10, 0); len(left) != 1 {
		t.Fatalf("old title created an album again: %d", len(left))
	}
	if err := st.MergeAlbums(plain, plain); err == nil {
		t.Fatal("merging with itself must fail")
	}
}

func TestDeleteListenAndSeconds(t *testing.T) {
	st := open(t)
	st.AddListen(Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 100, Duration: 200})
	_, tid, _ := st.AddListen(Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 300, Duration: 200})
	if n, _ := st.Seconds(0, 0, 0, 0); n != 400 {
		t.Fatalf("want 400 seconds, got %d", n)
	}
	if err := st.DeleteListen(tid, 300); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.Seconds(0, 0, 0, 0); n != 200 {
		t.Fatalf("want 200 seconds after delete, got %d", n)
	}
	if c, _ := st.Count(0); c != 1 {
		t.Fatalf("want 1 listen, got %d", c)
	}
	var first, last int64
	st.DB.QueryRow(`SELECT first_ts,last_ts FROM track_stats WHERE track_id=?`, tid).Scan(&first, &last)
	if first != 100 || last != 100 {
		t.Fatalf("first/last after delete: %d/%d, want 100/100", first, last)
	}
	if err := st.DeleteListen(tid, 300); err == nil {
		t.Fatal("deleting a listen that does not exist must fail")
	}
}

func TestListSortedOrders(t *testing.T) {
	st := open(t)
	for _, l := range []Listen{
		{Artists: []string{"Aaa"}, Track: "One", Album: "X", TS: 100},
		{Artists: []string{"Bbb"}, Track: "Two", Album: "Y", TS: 300},
		{Artists: []string{"Bbb"}, Track: "Two", Album: "Y", TS: 400},
		{Artists: []string{"Ccc"}, Track: "Three", Album: "Z", TS: 200},
	} {
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	first := func(kind, sort string) string {
		rows, err := st.ListSorted(kind, "", sort, 10, 0)
		if err != nil || len(rows) == 0 {
			t.Fatalf("%s/%s: %v %v", kind, sort, rows, err)
		}
		return rows[0].Title
	}
	for _, c := range []struct{ kind, sort, want string }{
		{"artist", "plays", "Bbb"}, {"artist", "least", "Aaa"}, {"artist", "recent", "Bbb"}, {"artist", "oldest", "Aaa"}, {"artist", "az", "Aaa"}, {"artist", "new", "Ccc"},
		{"album", "plays", "Y"}, {"track", "recent", "Two"}, {"track", "oldest", "One"}, {"track", "nonsense", "Two"},
	} {
		if got := first(c.kind, c.sort); got != c.want {
			t.Errorf("%s/%s: want %s, got %s", c.kind, c.sort, c.want, got)
		}
	}
	if rows, _ := st.ListSorted("track", "two", "plays", 10, 0); len(rows) != 1 || rows[0].AlbumID == 0 {
		t.Errorf("search by track: %+v", rows)
	}
}

func TestNearDuplicateAcrossAlbumSpelling(t *testing.T) {
	st := open(t)
	if ok, _, _ := st.AddListen(Listen{Artists: []string{"Daft Punk"}, Track: "Da Funk", Album: "Homework", TS: 1000}); !ok {
		t.Fatal("first listen must be added")
	}
	if ok, err := st.AddListenNear(Listen{Artists: []string{"Daft Punk"}, Track: "Da Funk", Album: "Homework (Deluxe)", TS: 1100}, 280); err != nil || ok {
		t.Fatalf("same title+artist in window must be a duplicate: ok=%v err=%v", ok, err)
	}
	if ok, _ := st.AddListenNear(Listen{Artists: []string{"Daft Punk"}, Track: "Da Funk", Album: "Homework", TS: 5000}, 280); !ok {
		t.Fatal("a repeat far later must count")
	}
}

func TestMergeAlbumsDropsDiscCacheAndMovesNowPlaying(t *testing.T) {
	st := open(t)
	for _, l := range []Listen{
		{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 100},
		{Artists: []string{"Band"}, Track: "Tune", Album: "Record (Deluxe Edition)", TS: 200},
	} {
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	albums, _ := st.ListSorted("album", "", "plays", 10, 0)
	var plain, deluxe int64
	for _, a := range albums {
		if a.Title == "Record" {
			plain = a.ID
		} else {
			deluxe = a.ID
		}
	}
	// the deluxe copy has a picture reference that is empty, the plain one a real one
	st.DB.Exec(`UPDATE albums SET image='' WHERE id=?`, plain)
	st.DB.Exec(`UPDATE albums SET image='abcdef12-0000' WHERE id=?`, deluxe)
	st.SetSetting(fmt.Sprintf("discs:%d", plain), "old")
	st.SetSetting(fmt.Sprintf("discs:%d", deluxe), "old")
	var deluxeTrack int64
	st.DB.QueryRow(`SELECT id FROM tracks WHERE album_id=?`, deluxe).Scan(&deluxeTrack)
	if err := st.SetNowPlay(deluxeTrack, 0, "", "", "", "", 300); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeAlbums(deluxe, plain); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{plain, deluxe} {
		if v := st.Setting(fmt.Sprintf("discs:%d", id), ""); v != "" {
			t.Fatalf("disc cache of %d survived the merge: %q", id, v)
		}
	}
	var img string
	st.DB.QueryRow(`SELECT image FROM albums WHERE id=?`, plain).Scan(&img)
	if img != "abcdef12-0000" {
		t.Fatalf("an empty picture must be replaced by the other album's: %q", img)
	}
	var orphans int
	st.DB.QueryRow(`SELECT count(*) FROM playing WHERE track_id NOT IN (SELECT id FROM tracks)`).Scan(&orphans)
	if orphans != 0 {
		t.Fatal("now-playing points at a deleted track")
	}
}

func TestListSortedEscapesWildcardsAndSortsAccentsWithTheirLetter(t *testing.T) {
	st := open(t)
	for i, name := range []string{"Zebra", "Étienne", "Anna", "100% Soul", "Alfa_Beta"} {
		add(t, st, name, "Tune", int64(100+i*500))
	}
	got, err := st.ListSorted("artist", "", "az", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{}
	for _, it := range got {
		order = append(order, it.Title)
	}
	want := []string{"100% Soul", "Alfa_Beta", "Anna", "Étienne", "Zebra"}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("az order = %v, want %v", order, want)
	}
	// "_" and "%" are punctuation, not wildcards: "z_b" does not find "Zebra"
	for q, n := range map[string]int{"a_be": 1, "%": 1, "fa_b": 1, "a b": 0, "z_b": 0, "z%a": 0} {
		rows, _ := st.ListSorted("artist", q, "plays", 10, 0)
		if len(rows) != n {
			t.Fatalf("q=%q gave %d rows, want %d", q, len(rows), n)
		}
	}
}

func TestRenameArtistKeepsOldSpellingAndRefusesTakenNames(t *testing.T) {
	st := open(t)
	add(t, st, "beyonce", "Halo", 100)
	add(t, st, "Adele", "Hello", 200)
	ids := map[string]int64{}
	rows, _ := st.ListSorted("artist", "", "plays", 10, 0)
	for _, r := range rows {
		ids[r.Title] = r.ID
	}
	if err := st.Rename("artist", ids["beyonce"], "  Beyoncé "); err != nil {
		t.Fatal(err)
	}
	add(t, st, "beyonce", "Crazy in Love", 300) // the old spelling still lands on the renamed artist
	add(t, st, "Beyoncé", "Single Ladies", 400)
	if got := countsByArtist(t, st); len(got) != 2 || got["Beyoncé"] != 3 {
		t.Fatalf("after rename: %v", got)
	}
	if err := st.Rename("artist", ids["beyonce"], "adele"); err == nil {
		t.Fatal("renaming to another artist's name must fail")
	}
	if err := st.Rename("artist", ids["Adele"], "ADELE"); err != nil {
		t.Fatalf("changing only the capitals must work: %v", err)
	}
	if err := st.Rename("artist", ids["Adele"], "   "); err == nil {
		t.Fatal("an empty name must fail")
	}
}

func TestRenameAlbumAndTrack(t *testing.T) {
	st := open(t)
	add(t, st, "Adele", "Helo", 100)
	add(t, st, "Adele", "Rolling", 200)
	tracks := map[string]int64{}
	rows, _ := st.ListSorted("track", "", "plays", 10, 0)
	for _, r := range rows {
		tracks[r.Title] = r.ID
	}
	if err := st.Rename("track", tracks["Helo"], "Hello"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rename("track", tracks["Rolling"], "hello"); err == nil {
		t.Fatal("two tracks on one album with the same name must fail")
	}
	add(t, st, "Adele", "Helo", 300) // the old spelling still counts for the renamed track
	rows, _ = st.ListSorted("track", "", "plays", 10, 0)
	if len(rows) != 2 || rows[0].Title != "Hello" || rows[0].Count != 2 {
		t.Fatalf("tracks after rename: %+v", rows)
	}
	albums, _ := st.ListSorted("album", "", "plays", 10, 0)
	if err := st.Rename("album", albums[0].ID, "25"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ListSorted("album", "", "plays", 10, 0); got[0].Title != "25" {
		t.Fatalf("album after rename: %+v", got)
	}
	if err := st.Rename("listen", 1, "x"); err == nil {
		t.Fatal("unknown kind must fail")
	}
}
