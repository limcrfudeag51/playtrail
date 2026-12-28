package store

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// rounds is how many random libraries are tried.
const rounds = 40

// dump is everything a merge touches, row by row.
func dump(t *testing.T, st *Store) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for table, cols := range rowCols {
		where := ""
		if table == "settings" {
			where = ` WHERE k NOT LIKE 'discs:%'` // looked up again after a merge
		}
		out[table] = lines(t, st, `SELECT `+cols+` FROM `+table+where)
	}
	out["track_stats"] = lines(t, st, `SELECT track_id,plays,first_ts,last_ts FROM track_stats`)
	return out
}

func lines(t *testing.T, st *Store, q string, args ...any) []string {
	t.Helper()
	rows, err := st.DB.Query(q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		row, ptr := make([]any, len(cols)), make([]any, len(cols))
		for i := range row {
			ptr[i] = &row[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%#v", row))
	}
	slices.Sort(out)
	return out
}

func same(t *testing.T, what string, want, got map[string][]string) {
	t.Helper()
	for table := range want {
		if !reflect.DeepEqual(want[table], got[table]) {
			t.Fatalf("%s: %s differs\nwant %s\ngot  %s", what, table, strings.Join(want[table], "\n     "), strings.Join(got[table], "\n     "))
		}
	}
}

// heard is what someone sees: every listen with its artists, album and track. It has no ids, so two libraries compare.
func heardBy(t *testing.T, st *Store) []string {
	return lines(t, st, `SELECT l.ts,lower(t.title),lower(b.title),
		(SELECT group_concat(n,'|') FROM (SELECT lower(a.name) n FROM track_artists x JOIN artists a ON a.id=x.artist_id WHERE x.track_id=t.id ORDER BY n)),
		(SELECT group_concat(n,'|') FROM (SELECT lower(a.name) n FROM album_artists x JOIN artists a ON a.id=x.artist_id WHERE x.album_id=b.id ORDER BY n))
		FROM listens l JOIN tracks t ON t.id=l.track_id JOIN albums b ON b.id=t.album_id`)
}

func randomListen(r *rand.Rand, ts int64) Listen {
	artists := []string{"North", "Nörth", "South", "East", "West"}
	albums := []string{"Record", "Record (Deluxe)", "Other", "record!"}
	l := Listen{Artists: []string{artists[r.Intn(len(artists))]}, Exact: true, Album: albums[r.Intn(len(albums))], Track: fmt.Sprintf("Tune %d", r.Intn(4)), TS: ts, Client: "app", Duration: r.Intn(2) * 100}
	if r.Intn(5) == 0 {
		if a := artists[r.Intn(len(artists))]; a != l.Artists[0] {
			l.Artists = append(l.Artists, a)
		}
	}
	return l
}

func pick(t *testing.T, r *rand.Rand, st *Store) (kind string, from, into int64, ok bool) {
	t.Helper()
	kind = []string{"artist", "album", "track"}[r.Intn(3)]
	q := `SELECT a.id,b.id FROM ` + kind + `s a JOIN ` + kind + `s b ON a.id!=b.id ORDER BY a.id,b.id`
	if kind == "track" {
		q = `SELECT a.id,b.id FROM tracks a JOIN tracks b ON a.id!=b.id AND a.album_id=b.album_id ORDER BY a.id,b.id`
	}
	rows, err := st.DB.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all [][2]int64
	for rows.Next() {
		var p [2]int64
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			t.Fatal(err)
		}
		all = append(all, p)
	}
	if len(all) == 0 {
		return kind, 0, 0, false
	}
	p := all[r.Intn(len(all))]
	return kind, p[0], p[1], true
}

func TestUndoMergePutsEverythingBack(t *testing.T) {
	for seed := int64(0); seed < rounds; seed++ {
		r := rand.New(rand.NewSource(seed))
		st := open(t)
		for i := int64(0); i < 25; i++ {
			if _, _, err := st.AddListen(randomListen(r, 100+int64(r.Intn(40)))); err != nil {
				t.Fatal(err)
			}
		}
		// pictures, ids, years and links on some of them
		for _, q := range []string{`UPDATE artists SET image='aaaaaaaa'||id WHERE id%2=0`, `UPDATE artists SET mbid='m'||id WHERE id%3=0`, `UPDATE albums SET image='bbbbbbbb'||id WHERE id%2=1`,
			`UPDATE albums SET mbid='r'||id WHERE id%3=1`, `INSERT INTO album_years SELECT id,CASE id%3 WHEN 0 THEN 0 ELSE 1990+id END FROM albums WHERE id%4!=0`,
			`INSERT INTO links(kind,item_id,spotify) SELECT 'artist',id,'s'||id FROM artists WHERE id%2=1`, `INSERT INTO settings SELECT 'own_picture:album:'||id,'chosen' FROM albums WHERE id%3=1`,
			`INSERT INTO genre_tries SELECT id,name,id FROM artists WHERE id%4!=1`, `INSERT INTO artist_genres SELECT id,'g'||id,'G'||id,id FROM artists WHERE id%2=0`} {
			if _, err := st.DB.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		var before []map[string][]string
		var done []int64
		for i := 0; i < 4; i++ {
			kind, from, into, ok := pick(t, r, st)
			if !ok {
				continue
			}
			state := dump(t, st)
			id, err := st.Merge(kind, from, into, MergeOptions{Picture: r.Intn(2) == 0, Albums: r.Intn(2) == 0})
			if err != nil {
				t.Fatalf("seed %d: %s %d into %d: %v", seed, kind, from, into, err)
			}
			before, done = append(before, state), append(done, id)
		}
		for i := len(done) - 1; i >= 0; i-- {
			if _, _, err := st.UndoMerge(done[i], ""); err != nil {
				t.Fatalf("seed %d: undo %d: %v", seed, done[i], err)
			}
			same(t, fmt.Sprintf("seed %d, merge %d", seed, i), before[i], dump(t, st))
		}
		for _, table := range []string{"merges", "merge_items", "heard_as", "heard_too"} {
			if n := lines(t, st, `SELECT count(*) FROM `+table); n[0] != "[]interface {}{0}" {
				t.Fatalf("seed %d: %s left in %s", seed, n, table)
			}
		}
		st.Close()
	}
}

// What comes in after a merge ends up where it would have been without it. With listens by two artists the order they
// came in decides which of two albums with the same title they share, so there only the names each was sent with count.
func TestUndoMergeSortsLaterListens(t *testing.T) {
	for seed := int64(0); seed < 2*rounds; seed++ {
		alone := seed%2 == 0
		busy := seed%4 == 0 // several things at the same second
		sent := map[int64]Listen{}
		r := rand.New(rand.NewSource(seed))
		merged, never := open(t), open(t)
		both := func(l Listen) {
			t.Helper()
			if alone {
				l.Artists = l.Artists[:1]
			}
			if !busy {
				sent[l.TS] = l
			}
			for _, st := range []*Store{merged, never} {
				if _, _, err := st.AddListen(l); err != nil {
					t.Fatal(err)
				}
			}
		}
		for i := int64(0); i < 20; i++ {
			both(randomListen(r, 100+i))
		}
		var done []int64
		for i := int64(0); i < 3; i++ {
			if kind, from, into, ok := pick(t, r, merged); ok {
				id, err := merged.Merge(kind, from, into, MergeOptions{Albums: r.Intn(2) == 0})
				if err != nil {
					t.Fatal(err)
				}
				done = append(done, id)
			}
			for j := int64(0); j < 5; j++ {
				both(randomListen(r, 1000*(i+1)+j))
				if busy {
					both(randomListen(r, 1000*(i+1)+j))
					both(randomListen(r, 100+int64(r.Intn(20))))
				}
			}
		}
		for tries := 0; len(done) > 0; tries++ {
			i := len(done) - 1
			if !alone && tries < 20 {
				i = r.Intn(len(done)) // any order; one that has to wait says so
			}
			var ue UserError
			if _, _, err := merged.UndoMerge(done[i], ""); err == nil {
				done = slices.Delete(done, i, i+1)
			} else if !errors.As(err, &ue) || string(ue) != undoLater {
				t.Fatalf("seed %d: %v", seed, err)
			}
		}
		for ts, l := range sent {
			var title, album, artists string
			if err := merged.DB.QueryRow(`SELECT t.title,b.title,(SELECT '|'||group_concat(a.name,'|')||'|' FROM track_artists x JOIN artists a ON a.id=x.artist_id WHERE x.track_id=t.id)
				FROM listens l JOIN tracks t ON t.id=l.track_id JOIN albums b ON b.id=t.album_id WHERE l.ts=?`, ts).Scan(&title, &album, &artists); err != nil {
				t.Fatalf("seed %d: listen %d is gone: %v", seed, ts, err)
			}
			for _, a := range l.Artists {
				if title != l.Track || album != l.Album || !strings.Contains(artists, "|"+a+"|") {
					t.Fatalf("seed %d: %+v is now %s, %s, %s", seed, l, title, album, artists)
				}
			}
		}
		if want, got := heardBy(t, never), heardBy(t, merged); alone && !reflect.DeepEqual(want, got) {
			for i := range want {
				if i >= len(got) || want[i] != got[i] {
					t.Fatalf("seed %d: want %s\ngot %v", seed, want[i], got[min(i, len(got)-1)])
				}
			}
			t.Fatalf("seed %d: %d listens, want %d", seed, len(got), len(want))
		}
		if n := lines(t, merged, `SELECT t.title FROM tracks t WHERE NOT EXISTS (SELECT 1 FROM listens WHERE track_id=t.id)`); len(n) > 0 {
			t.Fatalf("seed %d: empty tracks left: %v", seed, n)
		}
		merged.Close()
		never.Close()
	}
}

func idOf(t *testing.T, st *Store, table, name string) (id int64) {
	t.Helper()
	col := map[string]string{"artists": "name"}[table]
	if col == "" {
		col = "title"
	}
	st.DB.QueryRow(`SELECT id FROM `+table+` WHERE `+col+`=? ORDER BY id LIMIT 1`, name).Scan(&id)
	return id
}

func TestUndoMergeWaitsForLaterMerges(t *testing.T) {
	st := open(t)
	for i, a := range []string{"One", "Two", "Three", "Four"} {
		add(t, st, a, "Tune "+a, int64(100+i))
	}
	one, two, three, four := idOf(t, st, "artists", "One"), idOf(t, st, "artists", "Two"), idOf(t, st, "artists", "Three"), idOf(t, st, "artists", "Four")
	merge := func(from, into int64) int64 {
		t.Helper()
		id, err := st.Merge("artist", from, into, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := merge(one, two)
	b := merge(three, two) // the same goal: does not get in the way
	c := merge(two, four)
	for _, id := range []int64{a, b} {
		var ue UserError
		if _, _, err := st.UndoMerge(id, ""); !errors.As(err, &ue) || string(ue) != undoLater {
			t.Fatalf("undo %d while Two is part of Four: %v", id, err)
		}
	}
	list, err := st.Merges("", 0, "", 10, 0)
	if err != nil || len(list) != 3 || list[0].ID != c || list[0].Why != "" || list[2].Why != undoLater || list[2].First != "Two → Four" {
		t.Fatalf("list %+v %v", list, err)
	}
	if got, _ := st.Merges("artist", four, "", 10, 0); len(got) != 1 || got[0].Name != "Two" {
		t.Fatalf("merged into Four: %+v", got)
	}
	for _, id := range []int64{c, a} { // a before b, though b is newer
		if _, _, err := st.UndoMerge(id, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got := countsByArtist(t, st); got["One"] != 1 || got["Two"] != 2 || got["Four"] != 1 {
		t.Fatalf("after undoing: %v", got)
	}
	if _, _, err := st.UndoMerge(a, ""); !errors.Is(err, ErrMergeGone) {
		t.Fatalf("twice: %v", err)
	}
	var ue UserError
	if _, err := st.SplitArtist(two, []string{"Two A", "Two B"}); !errors.As(err, &ue) {
		t.Fatalf("split while Three is merged into it: %v", err)
	}
	if _, _, err := st.UndoMerge(b, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SplitArtist(two, []string{"Two A", "Two B"}); err != nil {
		t.Fatal(err)
	}
}

func TestUndoMergeKeepsWhatChangedSince(t *testing.T) {
	st := open(t)
	dir := t.TempDir()
	add(t, st, "Old", "Tune", 100)
	add(t, st, "Old", "Tune", 101)
	add(t, st, "New", "Tune", 102)
	from, into := idOf(t, st, "artists", "Old"), idOf(t, st, "artists", "New")
	pictures := []string{"aaaaaaaa1", "bbbbbbbb2", "cccccccc3"}
	for _, p := range pictures {
		if err := os.MkdirAll(filepath.Join(dir, p[:2], p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	there := func(p string) bool { _, err := os.Stat(filepath.Join(dir, p[:2], p)); return err == nil }
	st.SetImage("artist", from, pictures[0])
	st.SetImage("artist", into, pictures[1])
	id, err := st.Merge("artist", from, into, MergeOptions{Picture: true})
	if err != nil {
		t.Fatal(err)
	}
	if st.Image("artist", into) != pictures[0] {
		t.Fatal("the chosen picture must be on the kept artist")
	}
	st.DeleteUnreferencedImage(dir, pictures...)
	if !there(pictures[0]) || !there(pictures[1]) || there(pictures[2]) {
		t.Fatal("undoing needs both pictures; the third one is unused")
	}
	// since then: another name, another picture, a deleted listen, a listen under each name, and a new artist
	if err := st.Rename("artist", into, "Newer"); err != nil {
		t.Fatal(err)
	}
	st.SetImage("artist", into, "dddddddd4")
	var track int64
	st.DB.QueryRow(`SELECT track_id FROM listens WHERE ts=101`).Scan(&track)
	if err := st.DeleteListen(track, 101); err != nil {
		t.Fatal(err)
	}
	add(t, st, "Old", "Fresh", 200)
	add(t, st, "New", "Fresh", 201)
	add(t, st, "Someone else", "Tune", 300)
	if got := idOf(t, st, "artists", "Someone else"); got == from {
		t.Fatal("the id of a merged artist was given away")
	}
	if _, _, err := st.UndoMerge(id, dir); err != nil {
		t.Fatal(err)
	}
	if got := countsByArtist(t, st); got["Old"] != 2 || got["Newer"] != 2 || got["Someone else"] != 1 || len(got) != 3 {
		t.Fatalf("listens %v", got)
	}
	if st.Image("artist", from) != pictures[0] || st.Image("artist", into) != "dddddddd4" {
		t.Fatal("pictures after undoing")
	}
	if there(pictures[1]) {
		t.Fatal("nobody uses the second picture any more")
	}
	add(t, st, "Old", "Later", 400)
	add(t, st, "New", "Later", 401)
	if got := countsByArtist(t, st); got["Old"] != 3 || got["Newer"] != 3 {
		t.Fatalf("new listens after undoing: %v", got)
	}
}

func TestMergeArtistsWithTheirAlbums(t *testing.T) {
	st := open(t)
	add(t, st, "Band", "Tune", 100)
	add(t, st, "The Band", "Tune", 200)
	add(t, st, "The Band", "Other", 300)
	if _, _, err := st.AddListen(Listen{Artists: []string{"The Band"}, Album: "Only here", Track: "Solo", TS: 400}); err != nil {
		t.Fatal(err)
	}
	from, into := idOf(t, st, "artists", "The Band"), idOf(t, st, "artists", "Band")
	p, err := st.PreviewMerge("artist", from, into)
	if err != nil || len(p.Sides) != 2 || p.Sides[0].Plays != 3 || p.Sides[0].Albums != 2 || len(p.Albums[0]) != 1 || p.Albums[0][0].Title != "Record" || p.Plays != 4 || p.With != [2]int{4, 4} {
		t.Fatalf("preview %+v %v", p, err)
	}
	before := dump(t, st)
	id, err := st.Merge("artist", from, into, MergeOptions{Albums: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := lines(t, st, `SELECT title FROM albums`); len(n) != 2 {
		t.Fatalf("albums after merging: %v", n)
	}
	if list, _ := st.Merges("", 0, "band", 10, 0); len(list) != 1 || list[0].Albums != 1 || list[0].Plays != 3 {
		t.Fatalf("one line for the lot: %+v", list)
	}
	if _, _, err := st.UndoMerge(id, ""); err != nil {
		t.Fatal(err)
	}
	same(t, "undo", before, dump(t, st))
}

func TestNotDupesAreNotSuggestedAgain(t *testing.T) {
	st := open(t)
	for i, a := range []string{"Obskur", "Obskür", "OBSKUR!"} {
		add(t, st, a, fmt.Sprintf("Tune %d", i), int64(100+i))
	}
	a, b, c := idOf(t, st, "artists", "Obskur"), idOf(t, st, "artists", "Obskür"), idOf(t, st, "artists", "OBSKUR!")
	groups := func() (n []int, hidden int) {
		t.Helper()
		d, err := st.FindDuplicates()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range d.Artists {
			n = append(n, len(g))
		}
		return n, d.Hidden
	}
	if err := st.NotDupes("artist", []int64{b, a}, false); err != nil {
		t.Fatal(err)
	}
	if n, h := groups(); !reflect.DeepEqual(n, []int{2}) || h != 0 {
		t.Fatalf("the third one can still be one of them: %v %d", n, h)
	}
	if err := st.NotDupes("artist", []int64{a, b, c}, false); err != nil {
		t.Fatal(err)
	}
	if n, h := groups(); len(n) != 0 || h != 1 {
		t.Fatalf("told apart: %v %d", n, h)
	}
	if err := st.ForgetNotDupes(); err != nil {
		t.Fatal(err)
	}
	if n, h := groups(); !reflect.DeepEqual(n, []int{3}) || h != 0 {
		t.Fatalf("suggested again: %v %d", n, h)
	}
	if err := st.NotDupes("nothing", []int64{a, b}, false); err == nil {
		t.Fatal("unknown kind")
	}
}
