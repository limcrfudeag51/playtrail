package store

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// With a large library and thousands of loved songs a page must still come at once.
func TestLovedStaysFast(t *testing.T) {
	st := open(t)
	tx, err := st.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	run := func(q string, args ...any) {
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	const artists, tracks = 3000, 20000
	for i := 1; i <= artists; i++ {
		run(`INSERT INTO artists(id,name) VALUES(?,?)`, i, fmt.Sprint("Artist ", i))
		run(`INSERT INTO aliases(kind,key,item_id,alias,source,is_primary) VALUES('artist',?,?,'a','x',1)`, fmt.Sprint("artist ", i), i)
		run(`INSERT INTO albums(id,title) VALUES(?,'Album')`, i)
	}
	for i := 1; i <= tracks; i++ {
		artist := i%artists + 1
		run(`INSERT INTO tracks(id,title,album_id) VALUES(?,?,?)`, i, fmt.Sprint("Song ", i), artist)
		run(`INSERT INTO track_artists(track_id,artist_id,is_primary) VALUES(?,?,1)`, i, artist)
		run(`INSERT INTO aliases(kind,key,item_id,alias,source,is_primary) VALUES('track',?,?,'a','x',1)`, fmt.Sprint("song ", i), i)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var songs []Loved
	var ids []int64
	for i := 1; i <= tracks; i += 4 {
		songs = append(songs, Loved{Artists: []string{fmt.Sprint("Artist ", i%artists+1)}, Title: fmt.Sprint("Song ", i), At: int64(i)})
	}
	for i := int64(1); i <= 200; i++ {
		ids = append(ids, i)
	}
	if _, err := st.MergeLoved("lastfm", songs, true); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	loved, err := st.lovedAmong(ids)
	if err != nil || len(loved) != 50 {
		t.Fatalf("%d of 200 tracks loved, want 50: %v", len(loved), err)
	}
	items, err := st.LovedList("", 60, 4000)
	if err != nil || len(items) != 60 || items[0].ID == 0 {
		t.Fatalf("loved list: %d songs, %v", len(items), err)
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("took %s", took)
	} else {
		t.Log(took)
	}
}

// The search also finds a loved song that was never played here, and by its artist.
func TestLovedSearch(t *testing.T) {
	st := open(t)
	if _, err := st.MergeLoved("lastfm", []Loved{
		{Artists: []string{"Paper Lanterns"}, Title: "Slow Tide", At: 2},
		{Artists: []string{"Glass Harbour"}, Title: "Night Ferry", At: 1},
	}, true); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"tide": "Slow Tide", "Glass": "Night Ferry", "zzz": ""} {
		items, err := st.LovedList(q, 60, 0)
		got := ""
		if len(items) == 1 {
			got = items[0].Title
		}
		if err != nil || len(items) > 1 || got != want {
			t.Errorf("%q finds %d songs, %q, want %q: %v", q, len(items), got, want, err)
		}
	}
}

// Before other services could take part, the table itself said what Last.fm had.
func TestLovedMovesPerService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "playtrail.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`DROP TABLE loved; CREATE TABLE loved (artist_key TEXT NOT NULL, title_key TEXT NOT NULL, artist TEXT NOT NULL, title TEXT NOT NULL, at INTEGER NOT NULL,
		want INTEGER NOT NULL DEFAULT 1, sent INTEGER NOT NULL DEFAULT 0, fm INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (artist_key, title_key)) WITHOUT ROWID;
		INSERT INTO loved VALUES('a','both','A','Both',10,1,1,1),('a','new','A','New',20,1,0,0),('a','gone','A','Gone',30,0,0,1)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	for range 2 { // the second time there is nothing left to do
		if s, err = Open(path); err != nil {
			t.Fatal(err)
		}
		var got []string
		changes, err := s.LovedUnsent("lastfm", 10)
		for _, c := range changes {
			got = append(got, fmt.Sprint(c.Title, " ", c.Love))
		}
		if want := "New true, Gone false"; err != nil || strings.Join(got, ", ") != want {
			t.Errorf("to send: %v, want %s (%v)", got, want, err)
		}
		if n, _ := s.LovedCount(); n != 2 {
			t.Errorf("%d loved songs, want 2", n)
		}
		s.Close()
	}
}
