package store

import (
	"path/filepath"
	"reflect"
	"testing"
)

func open(t *testing.T) *Store {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func add(t *testing.T, st *Store, artist, track string, ts int64) {
	t.Helper()
	if _, _, err := st.AddListen(Listen{Artists: []string{artist}, Track: track, Album: "Record", TS: ts}); err != nil {
		t.Fatal(err)
	}
}

func TestAddListenDedupesAndMatchesCaseInsensitively(t *testing.T) {
	st := open(t)
	add(t, st, "Band", "Tune", 100)
	add(t, st, "BAND", "tune", 100) // same moment: duplicate
	add(t, st, "band", "TUNE", 200) // another time, same track
	l, a, _, tr, _ := st.Counts()
	if l != 2 || a != 1 || tr != 1 {
		t.Fatalf("listens=%d artists=%d tracks=%d", l, a, tr)
	}
}

func TestInvalidListenRejected(t *testing.T) {
	st := open(t)
	if _, _, err := st.AddListen(Listen{Track: "x", TS: 1}); err != ErrInvalid {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

func TestTopArtistsAndSince(t *testing.T) {
	st := open(t)
	add(t, st, "Vaak", "A", 100)
	add(t, st, "Vaak", "A", 200)
	add(t, st, "Vaak", "B", 300)
	add(t, st, "Soms", "C", 400)
	top, err := st.Top("artist", 0, 10, 0)
	if err != nil || len(top) != 2 || top[0].Title != "Vaak" || top[0].Count != 3 {
		t.Fatalf("top=%+v err=%v", top, err)
	}
	recent, _ := st.Top("artist", 350, 10, 0)
	if len(recent) != 1 || recent[0].Title != "Soms" {
		t.Fatalf("since 350: %+v", recent)
	}
	if n, _ := st.Count(250); n != 2 {
		t.Fatalf("Count(250)=%d", n)
	}
}

func TestRecentOrderAndMissingImages(t *testing.T) {
	st := open(t)
	add(t, st, "Band", "Old", 100)
	add(t, st, "Band", "New", 200)
	rec, err := st.Recent(10, 0, 0)
	if err != nil || len(rec) != 2 || rec[0].Title != "New" {
		t.Fatalf("recent=%+v err=%v", rec, err)
	}
	m, _ := st.MissingImages("album", 10)
	if len(m) != 1 || m[0].Artist != "Band" {
		t.Fatalf("missing=%+v", m)
	}
}

func TestNearDuplicateLeavesNoGhostAlbumAndHandlesAccents(t *testing.T) {
	st := open(t)
	if _, err := st.AddListenNear(Listen{Artists: []string{"Édith Piaf"}, Track: "Émile", Album: "Eén", TS: 1000}, 200); err != nil {
		t.Fatal(err)
	}
	ok, err := st.AddListenNear(Listen{Artists: []string{"édith piaf"}, Track: "émile", Album: "Two", TS: 1050}, 200)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want duplicate", ok, err)
	}
	var albums int
	st.DB.QueryRow(`SELECT count(*) FROM albums`).Scan(&albums)
	if albums != 1 {
		t.Fatalf("albums=%d, a duplicate must not create one", albums)
	}
}

func TestShortArtistDoesNotCrossMatchNearDuplicateAndNowPlayingIsReadOnly(t *testing.T) {
	st := open(t)
	added, invalid, err := st.AddListensBatch([]Listen{
		{Artists: []string{"Adele"}, Track: "Home", Album: "21", TS: 1000},
		{Artists: []string{"A"}, Track: "Home", Album: "Single", TS: 1050},
		{Artists: []string{"   "}, Track: "Bad", TS: 1100},
	}, 120)
	if err != nil || added != 2 || invalid != 1 {
		t.Fatalf("batch=%d invalid=%d err=%v", added, invalid, err)
	}
	if err := st.SetNowPlay(0, 0, "Unknown Song", "Unknown Artist", "", "Sonora", 120); err != nil {
		t.Fatal(err)
	}
	var tracks int
	st.DB.QueryRow(`SELECT count(*) FROM tracks`).Scan(&tracks)
	if tracks != 2 {
		t.Fatalf("now playing must not create tracks: got %d", tracks)
	}
	now, err := st.Now()
	if err != nil || now == nil || now.Title != "Unknown Song" || now.Sub != "Unknown Artist" || now.Client != "Sonora" {
		t.Fatalf("now = %+v, err = %v", now, err)
	}
	if tid, _, _, _, ok := st.FindNowPlaying(Listen{Artists: []string{"Adele"}, Track: "Home"}); !ok || tid == 0 {
		t.Fatalf("expected existing track lookup to match Adele - Home")
	}
}

func TestDropSkipped(t *testing.T) {
	s := open(t)
	for i, ts := range []int64{1000, 1240, 1241, 1500, 1505, 1506} {
		if _, _, err := s.AddListen(Listen{Artists: []string{"A"}, Track: "T" + string(rune('a'+i)), Client: "Tidal", TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
	s.AddListen(Listen{Artists: []string{"A"}, Track: "Other app", Client: "Spotify", TS: 1242})
	n, err := s.dropSkipped(skipQ+` ORDER BY x.ts`, "Tidal")
	if err != nil || n != 3 { // 1240, 1500, 1505 were each followed within 30 s
		t.Fatalf("n=%d err=%v, want 3", n, err)
	}
	var left int
	s.DB.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&left)
	if left != 4 {
		t.Fatalf("left=%d, want 4", left)
	}
}

func TestShortTrackNotSkipped(t *testing.T) {
	s := open(t)
	// a 20-second intro that played in full, then the album goes on; a 4-minute track skipped after 5 seconds
	for _, l := range []Listen{
		{Artists: []string{"A"}, Track: "Intro", Client: "Tidal", TS: 1000, Duration: 20},
		{Artists: []string{"A"}, Track: "Song", Client: "Tidal", TS: 1020, Duration: 240},
		{Artists: []string{"A"}, Track: "Next", Client: "Tidal", TS: 1025, Duration: 200},
	} {
		if _, _, err := s.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.dropSkipped(skipQ+` ORDER BY x.ts`, "Tidal"); err != nil || n != 1 { // only "Song"
		t.Fatalf("n=%d err=%v, want 1", n, err)
	}
	var title string
	s.DB.QueryRow(`SELECT t.title FROM listens x JOIN tracks t ON t.id=x.track_id WHERE x.ts=1000`).Scan(&title)
	if title != "Intro" {
		t.Fatal("the short intro must stay")
	}
}

func TestNowPlayingWithoutAlbumPicksTheVersionWithACover(t *testing.T) {
	st := open(t)
	noAlbum := Listen{Artists: []string{"Daft Punk"}, Track: "Superheroes", TS: 100} // an app that sends no album: lands on an album named after the track
	st.AddListen(noAlbum)
	for i := range 3 {
		st.AddListen(Listen{Artists: []string{"Daft Punk"}, Track: "Superheroes", Album: "Discovery", TS: int64(200 + i*600)})
	}
	_, disc, _, _, _ := st.FindNowPlaying(Listen{Artists: []string{"Daft Punk"}, Track: "Superheroes", Album: "Discovery"})
	st.SetImage("album", disc, "discovery-cover")
	if _, album, _, img, ok := st.FindNowPlaying(noAlbum); !ok || album != disc || img != "discovery-cover" {
		t.Fatalf("now playing without album: album %d img %q, want Discovery (%d) with its cover", album, img, disc)
	}
	added, track, err := st.addListen(Listen{Artists: []string{"Daft Punk"}, Track: "Superheroes", TS: 5000}, 0)
	var on int64
	st.DB.QueryRow(`SELECT album_id FROM tracks WHERE id=?`, track).Scan(&on)
	if err != nil || !added || on != disc {
		t.Fatalf("scrobble without album went to album %d, want Discovery (%d)", on, disc)
	}
}

// All time reads the kept totals per track, a window reads the listens: both must agree.
func TestAllTimeMatchesWindow(t *testing.T) {
	st := open(t)
	for i, l := range []Listen{{Track: "A", Duration: 100}, {Track: "A"}, {Track: "B", Duration: 50}, {Track: "C"}} {
		l.Artists, l.Album, l.TS = []string{"Band", "Guest " + l.Track}, "Record "+l.Track, int64(1000+i*1000)
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"artist", "album", "track"} {
		all, err := st.Top(kind, 0, 10, 0)
		win, err2 := st.Top(kind, 1, 10, 0)
		if err != nil || err2 != nil || len(all) == 0 || !reflect.DeepEqual(all, win) {
			t.Fatalf("%s: %+v (%v), want %+v (%v)", kind, all, err, win, err2)
		}
	}
	all, err := st.Seconds(0, 0, 0, 0)
	win, err2 := st.Seconds(1, 0, 0, 0)
	if err != nil || err2 != nil || all != win || all == 0 {
		t.Fatalf("seconds %d (%v), want %d (%v)", all, err, win, err2)
	}
}
