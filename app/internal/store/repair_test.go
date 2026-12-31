package store

import (
	"slices"
	"testing"
	"time"
)

func (c mergeCase) near(artist, album, track string, ts int64, want bool) {
	c.t.Helper()
	ok, err := c.AddListenNear(Listen{Artists: []string{artist}, Album: album, Track: track, TS: ts}, 120)
	c.must(err)
	if ok != want {
		c.t.Fatalf("%s at %d: added=%v, want %v", track, ts, ok, want)
	}
}

func TestUndoKeepsTwoHiddenListensAroundOne(t *testing.T) {
	c := newMergeCase(t)
	a, b := c.play("Rain", "R", "A", 1000), c.play("Rain", "R", "B", 2000)
	m := c.merge("track", a, b, MergeOptions{})
	c.near("Rain", "R", "B", 5000, true)
	for _, ts := range []int64{4890, 4893, 5110, 4890} { // 4893 is 4890 in another export
		c.near("Rain", "R", "A", ts, false)
	}
	c.undo(m)
	c.heard("1000 Rain, R, A", "2000 Rain, R, B", "4890 Rain, R, A", "5000 Rain, R, B", "5110 Rain, R, A")
}

func TestOldHeardTooGetsTheTimeInItsKey(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	c := mergeCase{st, t, dir}
	a, b := c.play("Rain", "R", "A", 1000), c.play("Rain", "R", "B", 2000)
	m := c.merge("track", a, b, MergeOptions{})
	for _, q := range []string{`DROP TABLE heard_too`, `CREATE TABLE heard_too (track_id INTEGER NOT NULL, ts INTEGER NOT NULL, name TEXT NOT NULL, at INTEGER NOT NULL, near INTEGER NOT NULL, client TEXT NOT NULL, sent TEXT NOT NULL,
  PRIMARY KEY (track_id, ts, name),
  FOREIGN KEY (track_id, ts) REFERENCES listens(track_id, ts) ON DELETE CASCADE ON UPDATE CASCADE) WITHOUT ROWID`} {
		_, err := c.DB.Exec(q)
		c.must(err)
	}
	c.near("Rain", "R", "B", 5000, true)
	c.near("Rain", "R", "A", 4890, false)
	c.must(st.Close())
	if c.Store, err = Open(dir + "/a.db"); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.near("Rain", "R", "A", 5110, false)
	c.undo(m)
	c.heard("1000 Rain, R, A", "2000 Rain, R, B", "4890 Rain, R, A", "5000 Rain, R, B", "5110 Rain, R, A")
}

func TestDeletedListenStaysDeletedAfterUndo(t *testing.T) {
	c := newMergeCase(t)
	a, b, d := c.play("Rain", "R", "A", 1000), c.play("Rain", "R", "B", 1000), c.play("Rain", "R", "C", 3000)
	c.play("Rain", "R", "A", 1500)
	c.play("Rain", "R", "B", 1500)
	one := c.merge("track", a, b, MergeOptions{})
	two := c.merge("track", b, d, MergeOptions{}) // the listen goes along to a third track
	c.play("Rain", "R", "B", 4000)
	c.near("Rain", "R", "A", 4000, false)
	c.must(c.DeleteListen(d, 1000))
	c.must(c.DeleteListen(d, 4000))
	c.undo(two)
	c.undo(one)
	c.heard("1500 Rain, R, A", "1500 Rain, R, B", "3000 Rain, R, C")

	// played again after it was deleted: that one counts
	one = c.merge("track", a, b, MergeOptions{})
	c.must(c.DeleteListen(b, 1500))
	c.play("Rain", "R", "A", 1500)
	c.undo(one)
	c.heard("1500 Rain, R, A", "3000 Rain, R, C")
}

func TestDeletedListenStaysDeletedAfterUndoOfAlbums(t *testing.T) {
	c := newMergeCase(t)
	c.play("Rain", "One", "A", 1000)
	kept := c.play("Rain", "Two", "A", 1000)
	m := c.merge("album", idOf(t, c.Store, "albums", "One"), idOf(t, c.Store, "albums", "Two"), MergeOptions{})
	c.must(c.DeleteListen(kept, 1000))
	c.undo(m)
	c.heard()
}

func TestPictureUndoAfterUndoneMerge(t *testing.T) {
	for _, had := range []string{"bbbbbbbb", ""} {
		c := newMergeCase(t)
		c.play("Rain", "One", "A", 1000)
		c.play("Rain", "Two", "B", 2000)
		c.picture("album", 1, "aaaaaaaa")
		if had != "" {
			c.picture("album", 2, had)
			c.must(c.DecidePicture("album", 2, PictureChosen))
		}
		c.picture("album", 1, "aaaaaaaa")
		m := c.merge("album", 1, 2, MergeOptions{Picture: true})
		c.picture("album", 2, "aaaaaaaa")
		undo, err := c.ChoosePicture("album", 2, "cccccccc", time.Now())
		c.must(err)
		c.undo(m)
		if had != "" && !c.there(had) {
			t.Fatal("the picture from before the merge is gone")
		}
		got, err := c.PutPictureBack("album", 2, undo)
		c.must(err)
		if want := map[bool]string{true: PictureChosen}[had != ""]; got != had || c.Image("album", 2) != had || c.PictureDecision("album", 2) != want || c.Image("album", 1) != "aaaaaaaa" {
			t.Fatalf("got %q, now %q (%q), other %q", got, c.Image("album", 2), c.PictureDecision("album", 2), c.Image("album", 1))
		}
	}
}

func TestListenGoesToTheAlbumThatHasTheTrack(t *testing.T) {
	c := newMergeCase(t)
	a, b := c.play("Rain", "R", "A", 1000), c.play("Sun", "R", "B", 2000)
	m := c.merge("artist", idOf(t, c.Store, "artists", "Rain"), idOf(t, c.Store, "artists", "Sun"), MergeOptions{})
	if x, y := c.play("Sun", "R", "B", 3000), c.play("Rain", "R", "A", 4000); x != b || y != a {
		t.Fatalf("tracks %d and %d, want %d and %d", x, y, b, a)
	}
	c.undo(m)
	c.heard("1000 Rain, R, A", "2000 Sun, R, B", "3000 Sun, R, B", "4000 Rain, R, A")
}

func TestKnownTrackOfAWholeCreditKeepsItsArtist(t *testing.T) {
	c := newMergeCase(t)
	id := c.play("Rain, Sun", "R", "A", 1000)
	_, _, err := c.AddListen(Listen{Artists: []string{"Rain", "Sun"}, Exact: true, Track: "B", Album: "S", TS: 2000})
	c.must(err)
	for i, album := range []string{"R", ""} {
		_, got, err := c.AddListen(Listen{Artists: []string{"Rain, Sun"}, Track: "A", Album: album, TS: 3000 + int64(i)})
		c.must(err)
		if got != id {
			t.Fatalf("album %q: track %d, want %d", album, got, id)
		}
	}
	c.heard("1000 Rain, Sun, R, A", "2000 Rain+Sun, S, B", "3000 Rain, Sun, R, A", "3001 Rain, Sun, R, A")
	names, err := column[string](c.DB.Query(`SELECT a.name FROM album_artists x JOIN artists a ON a.id=x.artist_id JOIN albums b ON b.id=x.album_id WHERE b.title='R'`))
	c.must(err)
	if !slices.Equal(names, []string{"Rain, Sun"}) {
		t.Fatal(names)
	}
}

func TestNearListenOfAnotherDuoCounts(t *testing.T) {
	for sent, want := range map[string]bool{"Rain & Air": true, "Rain, Air": true, "Rain feat. Air": true, "Rain & Sun": false, "Rain": false, "Rain & Sun & Air": false, "Sun, Rain": false} {
		for _, stored := range []Listen{{Artists: []string{"Rain & Sun"}}, {Artists: []string{"Rain", "Sun"}, Exact: true}} {
			c := newMergeCase(t)
			if sent == "Sun, Rain" && len(stored.Artists) == 1 {
				continue // the lead artist of a whole name is all there is to go by
			}
			stored.Track, stored.Album, stored.TS = "Intro", "R", 1000
			_, _, err := c.AddListen(stored)
			c.must(err)
			c.near(sent, "Other", "Intro", 1090, want)
		}
	}
	// another name of the same artist is not another guest
	c := newMergeCase(t)
	c.play("Old", "S", "X", 1)
	c.play("New", "S", "Y", 2)
	c.merge("artist", idOf(t, c.Store, "artists", "Old"), idOf(t, c.Store, "artists", "New"), MergeOptions{})
	_, _, err := c.AddListen(Listen{Artists: []string{"Rain", "New"}, Exact: true, Track: "Intro", Album: "R", TS: 1000})
	c.must(err)
	c.near("Rain & Old", "R", "Intro", 1090, false)
}
