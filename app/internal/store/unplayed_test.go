package store

import (
	"path/filepath"
	"testing"
)

func TestDropUnplayedOnlyTakesSkippedTracks(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	l := func(artist, track, album string) Listen {
		return Listen{Artists: []string{artist}, Track: track, Album: album, TS: 100}
	}
	known := l("Known", "Old", "Album")
	if _, _, err := st.AddListen(known); err != nil {
		t.Fatal(err)
	}
	for _, x := range []Listen{l("Known", "Skipped", "Album"), l("Gone", "Skipped", "Gone"), l("Known", "Heard", "New"), l("Long", "Playing", "Mix")} {
		if err := st.AddUnplayed(x); err != nil {
			t.Fatal(err)
		}
	}
	st.AddListen(l("Known", "Heard", "New"))
	playing, album, _, _, _ := st.FindNowPlaying(l("Long", "Playing", "Mix"))
	st.SetNowPlay(playing, album, "Playing", "Long", "", "", 600)
	_, gone, _, _, _ := st.FindNowPlaying(l("Gone", "Skipped", "Gone"))
	st.SetSetting(NavidromeCoverKey(gone), "x")
	st.SetSetting(LibraryCoverKey("jellyfin", gone), "x")

	if n, err := st.DropUnplayed(""); n != 0 || err != nil {
		t.Fatalf("just started: dropped %d, %v", n, err)
	}
	st.DB.Exec(`UPDATE unplayed SET at=at-7200`)
	if n, err := st.DropUnplayed(""); n != 2 || err != nil {
		t.Fatalf("dropped %d, %v; want the 2 skipped tracks", n, err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM tracks`: 3, `SELECT count(*) FROM albums`: 3, `SELECT count(*) FROM artists`: 2, `SELECT count(*) FROM listens`: 2,
		`SELECT count(*) FROM aliases`: 8, `SELECT count(*) FROM unplayed`: 1, `SELECT count(*) FROM settings WHERE k LIKE '%\_cover:%' ESCAPE '\'`: 0,
	} {
		var n int
		if err := st.DB.QueryRow(q).Scan(&n); err != nil || n != want {
			t.Errorf("%s = %d (%v), want %d", q, n, err, want)
		}
	}
}

func TestDropUnplayedKeepsWhatSomeoneChanged(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	add := func(name string) (track, album, artist int64) {
		l := Listen{Artists: []string{name}, Track: name, Album: name}
		if err := st.AddUnplayed(l); err != nil {
			t.Fatal(err)
		}
		track, album, _, _, _ = st.FindNowPlaying(l)
		st.DB.QueryRow(`SELECT artist_id FROM track_artists WHERE track_id=?`, track).Scan(&artist)
		return
	}
	add("Skipped")
	_, cover, _ := add("Cover")
	_, _, photo := add("Photo")
	_, title, _ := add("Title")
	song, _, _ := add("Song")
	for _, err := range []error{st.SetImage("album", cover, "x"), st.SetImage("artist", photo, "y"), st.Rename("album", title, "Own title"), st.Rename("track", song, "Own song")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	st.DB.Exec(`UPDATE unplayed SET at=0`)
	if n, err := st.DropUnplayed(""); n != 1 || err != nil {
		t.Fatalf("dropped %d, %v; want only the skipped one", n, err)
	}
}
