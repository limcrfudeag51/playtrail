package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What used to get lost or end up with the wrong artist around merging and undoing. All names are made up.

type mergeCase struct {
	*Store
	t   *testing.T
	dir string
}

func newMergeCase(t *testing.T) mergeCase { return mergeCase{open(t), t, t.TempDir()} }

func (c mergeCase) must(err error) {
	c.t.Helper()
	if err != nil {
		c.t.Fatal(err)
	}
}

func (c mergeCase) play(artist, album, track string, ts int64) int64 {
	c.t.Helper()
	ok, id, err := c.AddListen(Listen{Artists: []string{artist}, Exact: true, Album: album, Track: track, TS: ts})
	c.must(err)
	if !ok {
		c.t.Fatalf("%s at %d was not added", track, ts)
	}
	return id
}

func (c mergeCase) merge(kind string, from, into int64, o MergeOptions) int64 {
	c.t.Helper()
	id, err := c.Merge(kind, from, into, o)
	c.must(err)
	return id
}

func (c mergeCase) undo(id int64) {
	c.t.Helper()
	_, _, err := c.UndoMerge(id, c.dir)
	c.must(err)
}

func (c mergeCase) waits(id int64) {
	c.t.Helper()
	var ue UserError
	if _, _, err := c.UndoMerge(id, c.dir); !errors.As(err, &ue) || string(ue) != undoLater {
		c.t.Fatalf("merge %d must wait for a later one, got %v", id, err)
	}
}

func (c mergeCase) picture(kind string, id int64, name string) {
	c.t.Helper()
	c.must(os.MkdirAll(filepath.Join(c.dir, name[:2], name), 0o755))
	c.must(c.SetImage(kind, id, name))
}

func (c mergeCase) there(name string) bool {
	_, err := os.Stat(filepath.Join(c.dir, name[:2], name))
	return err == nil
}

// heard lists every listen as "ts artists, album, track".
func (c mergeCase) heard(want ...string) {
	c.t.Helper()
	got, err := column[string](c.DB.Query(`SELECT l.ts||' '||coalesce((SELECT group_concat(name,'+') FROM (SELECT a.name FROM track_artists x JOIN artists a ON a.id=x.artist_id WHERE x.track_id=t.id ORDER BY a.name)),'nobody')||', '||b.title||', '||t.title
		FROM listens l JOIN tracks t ON t.id=l.track_id JOIN albums b ON b.id=t.album_id ORDER BY l.ts,1`))
	c.must(err)
	if !slices.Equal(got, want) {
		c.t.Fatalf("listens\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestUndoKeepsPicturesOfTwoMerges(t *testing.T) {
	c := newMergeCase(t)
	for i, a := range []string{"A", "B", "C"} {
		c.play("X", a, "Song", int64(i+1))
		c.picture("album", int64(i+1), strings.Repeat(strings.ToLower(a), 8))
	}
	before := dump(t, c.Store)
	one, two := c.merge("album", 1, 2, MergeOptions{Picture: true}), c.merge("album", 3, 2, MergeOptions{Picture: true})
	c.waits(one)
	c.undo(two)
	c.undo(one)
	same(t, "undone", before, dump(t, c.Store))
	if !c.there("aaaaaaaa") || !c.there("bbbbbbbb") || !c.there("cccccccc") {
		t.Fatal("a picture is gone")
	}
}

func TestUndoKeepsWhatWasChangedOnLaterListens(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "R", "A", 100)
	c.play("Y", "Q", "B", 200)
	m := c.merge("artist", 1, 2, MergeOptions{})
	track := c.play("X", "New", "Fresh", 300)
	var album int64
	c.must(c.DB.QueryRow(`SELECT album_id FROM tracks WHERE id=?`, track).Scan(&album))
	c.must(c.Rename("album", album, "Chosen"))
	c.must(c.Rename("track", track, "Changed"))
	c.picture("album", album, "aaaaaaaa")
	c.must(c.DecidePicture("album", album, PictureChosen))
	// a new track on an album that is not X's own: the name of that album stays there
	c.must(c.Rename("album", 2, "Q again"))
	c.must(c.Rename("track", c.play("X", "Q", "Guest", 400), "Guest changed"))
	c.undo(m)
	c.heard("100 X, R, A", "200 Y, Q again, B", "300 X, Chosen, Changed", "400 X, Q, Guest changed")
	album = idOf(t, c.Store, "albums", "Chosen")
	if c.Image("album", album) != "aaaaaaaa" || c.PictureDecision("album", album) != PictureChosen || !c.there("aaaaaaaa") {
		t.Fatal("the chosen cover is gone")
	}
	c.play("X", "New", "Fresh", 500) // the player still sends the old names
	c.heard("100 X, R, A", "200 Y, Q again, B", "300 X, Chosen, Changed", "400 X, Q, Guest changed", "500 X, Chosen, Changed")
}

func TestUndoAfterASplit(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "One", "A", 100)
	c.play("West", "R1", "T", 300)
	c.play("X & Y", "R2", "T", 400) // the last artist, so its id would be the next one given out
	both := idOf(t, c.Store, "artists", "X & Y")
	m := c.merge("album", idOf(t, c.Store, "albums", "R2"), idOf(t, c.Store, "albums", "R1"), MergeOptions{})
	c.play("X & Y", "R2", "T", 450)
	if _, err := c.SplitArtist(both, []string{"X", "Y"}); err != nil {
		t.Fatal(err)
	}
	c.play("Stranger", "Third", "D", 500)
	if idOf(t, c.Store, "artists", "Stranger") == both {
		t.Fatal("the id of the split artist was given away")
	}
	c.undo(m)
	c.heard("100 X, One, A", "300 West, R1, T", "400 X+Y, R2, T", "450 X+Y, R2, T", "500 Stranger, Third, D")
	var primary string
	c.must(c.DB.QueryRow(`SELECT a.name FROM track_artists x JOIN artists a ON a.id=x.artist_id JOIN listens l ON l.track_id=x.track_id WHERE l.ts=400 AND x.is_primary=1`).Scan(&primary))
	if primary != "X" {
		t.Fatalf("main artist %s", primary)
	}
	if n := lines(t, c.Store, `SELECT * FROM later_credits`); len(n) > 0 {
		t.Fatalf("left over: %v", n)
	}
}

func TestSplitWaitsForAMergeIntoIt(t *testing.T) {
	c := newMergeCase(t)
	c.play("A", "R", "Song", 100)
	c.play("X & Y", "Q", "Song", 200)
	m := c.merge("artist", 1, 2, MergeOptions{})
	var ue UserError
	if _, err := c.SplitArtist(2, []string{"X", "Y"}); !errors.As(err, &ue) {
		t.Fatalf("want an explanation, got %v", err)
	}
	c.undo(m)
	if _, err := c.SplitArtist(2, []string{"X", "Y"}); err != nil {
		t.Fatal(err)
	}
	c.play("A", "R", "Song", 300)
	c.heard("100 A, R, Song", "200 X+Y, Q, Song", "300 A, R, Song")
}

func TestUndoWithListensAtTheSameSecond(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "R", "A", 100)
	c.play("Y", "Q", "B", 200)
	c.play("Y", "Q", "C", 300)
	m := c.merge("artist", 1, 2, MergeOptions{})
	c.play("X", "Q", "B", 300)
	n := c.merge("track", 2, 3, MergeOptions{})
	c.undo(n)
	c.undo(m)
	c.heard("100 X, R, A", "200 Y, Q, B", "300 X, Q, B", "300 Y, Q, C")

	c = newMergeCase(t)
	c.play("X", "R", "A", 100)
	c.play("X", "R", "B", 200)
	c.play("X", "R", "C", 100)
	before := dump(t, c.Store)
	p, err := c.PreviewMerge("track", 1, 2)
	if err != nil || p.Plays != 2 {
		t.Fatalf("preview %+v %v", p, err)
	}
	m, n = c.merge("track", 1, 2, MergeOptions{}), 0
	if p, err = c.PreviewMerge("track", 3, 2); err != nil || p.Plays != 2 {
		t.Fatalf("of the two at 100 one is shown: %+v %v", p, err)
	}
	n = c.merge("track", 3, 2, MergeOptions{})
	c.waits(m)
	c.undo(n)
	c.undo(m)
	same(t, "undone", before, dump(t, c.Store))
}

func TestPreviewChangesNothing(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "Blue", "Song", 1)
	c.play("Y", "Blue", "Song", 1)
	c.play("Y", "Blue!", "Song", 3)
	before := dump(t, c.Store)
	p, err := c.PreviewMerge("artist", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "after looking", before, dump(t, c.Store))
	if n := lines(t, c.Store, `SELECT 1 FROM merges UNION ALL SELECT 1 FROM merge_items`); len(n) > 0 {
		t.Fatal("looking left a merge behind")
	}
	// Y has two that look like X's one: which way round it goes decides how many are merged
	if len(p.Albums[0]) != 1 || len(p.Albums[1]) != 2 || p.Plays != 3 || p.With != [2]int{2, 2} {
		t.Fatalf("preview %+v", p)
	}
	c.merge("artist", 2, 1, MergeOptions{Albums: true})
	if n := lines(t, c.Store, `SELECT 1 FROM merges WHERE kind='album'`); len(n) != 2 {
		t.Fatalf("%d albums merged, 2 were shown", len(n))
	}
}

func TestMergeLeavesAlbumsThatAreNotTheSame(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "Blue", "One", 1)
	c.play("Y", "Blue", "Two", 2)
	c.play("X", "Blue!", "Three", 3)
	c.must(c.NotDupes("album", []int64{1, 2}, false))
	p, err := c.PreviewMerge("artist", 1, 2)
	if err != nil || len(p.Albums[0]) != 1 || p.Albums[0][0].Title != "Blue!" {
		t.Fatalf("preview %+v %v", p, err)
	}
	c.must(c.NotDupes("album", []int64{1, 2}, true))
	c.must(c.NotDupes("album", []int64{1, 3}, false)) // both look like Y's, but they are not each other
	c.merge("artist", 1, 2, MergeOptions{Albums: true})
	c.heard("1 Y, Blue, One", "2 Y, Blue, Two", "3 Y, Blue!, Three")
}

func TestMergeTakesTheDecisionAlongWithThePicture(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "R1", "T", 100)
	c.play("X", "R2", "T", 200)
	c.picture("album", 1, "aaaaaaaa")
	c.must(c.DecidePicture("album", 1, PictureChosen))
	before := dump(t, c.Store)
	m := c.merge("album", 1, 2, MergeOptions{})
	if c.Image("album", 2) != "aaaaaaaa" || c.PictureDecision("album", 2) != PictureChosen {
		t.Fatal("someone chose this picture, and that must stay known")
	}
	c.undo(m)
	same(t, "undone", before, dump(t, c.Store))
}

func TestOldNamesAfterAMerge(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "R", "A", 100)
	c.play("X", "R", "B", 900)
	c.play("Z", "S", "A", 3000)
	tracks, artists := c.merge("track", 1, 2, MergeOptions{}), c.merge("artist", 2, 1, MergeOptions{})
	for _, l := range []Listen{{Artists: []string{"X"}, Album: "R", Track: "A", TS: 104}, {Artists: []string{"Z"}, Album: "S", Track: "A", TS: 3004}} {
		if n, _, err := c.AddListensBatch([]Listen{l}, 120); err != nil || n != 0 {
			t.Fatalf("%v imported twice: %d %v", l, n, err)
		}
	}
	if n, _, err := c.AddListensBatch([]Listen{{Artists: []string{"Somebody"}, Album: "R", Track: "A", TS: 104}}, 120); err != nil || n != 1 {
		t.Fatalf("another artist with that title is no double: %d %v", n, err)
	}
	c.undo(artists)
	if id := c.play("X", "", "A", 5000); id != 2 {
		t.Fatalf("without an album A went to track %d", id)
	}
	c.undo(tracks)
	c.heard("100 X, R, A", "104 Somebody, R, A", "900 X, R, B", "3000 Z, S, A", "5000 X, R, A")
}

func TestArtistOfItsOwnIsNotSplit(t *testing.T) {
	for what, q := range map[string]string{
		"chosen picture": `INSERT INTO settings SELECT 'own_picture:artist:'||id,'chosen' FROM artists WHERE name='Sol, Nova'`,
		"links":          `INSERT INTO links(kind,item_id,spotify) SELECT 'artist',id,'x' FROM artists WHERE name='Sol, Nova'`,
		"id":             `UPDATE artists SET mbid='m'||id WHERE name!='Nova'`,
		"":               `UPDATE artists SET mbid='m' WHERE name='Sol, Nova'`, // can be the id of Sol: says nothing
	} {
		c := newMergeCase(t)
		c.play("Sol, Nova", "One", "A", 1)
		if _, _, err := c.AddListen(Listen{Artists: []string{"Sol", "Nova"}, Exact: true, Album: "Two", Track: "B", TS: 2}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
		found, err := c.StoredCredits()
		if err != nil || (len(found) == 0) != (what != "") {
			t.Errorf("%q: %+v %v", what, found, err)
		}
		if _, id, _ := c.AddListen(Listen{Artists: []string{"Sol, Nova"}, Album: "One", Track: "A", TS: 3}); what != "" && id != 1 {
			t.Errorf("%q: a new listen went to track %d", what, id)
		}
	}
}

func TestKeepCoversOnce(t *testing.T) {
	c := newMergeCase(t)
	c.play("X", "R", "A", 1)
	c.play("X", "Q", "B", 2)
	c.picture("album", 1, "aaaaaaaa")
	c.must(c.KeepCovers())
	c.picture("album", 2, "bbbbbbbb")
	c.must(c.KeepCovers())
	if c.PictureDecision("album", 1) != PictureKept || c.PictureDecision("album", 2) != "" {
		t.Fatal("only the covers from before stay")
	}
}
