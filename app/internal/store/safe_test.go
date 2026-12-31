package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Two titles merged into one can both come in for the same second, or close together. One is shown, but the other
// is not lost: undoing the merge brings it back. The same listen sent twice stays one.
func TestSecondListenOfASecondSurvivesUndo(t *testing.T) {
	for _, window := range []int64{0, 300} {
		for _, order := range [][2]string{{"Short", "Long"}, {"Long", "Short"}} {
			for _, apart := range []int64{0, 5} {
				if window == 0 && apart > 0 {
					continue // both are shown
				}
				t.Run(fmt.Sprint(window, order, apart), func(t *testing.T) {
					st := creditStore(t)
					add := func(title string, ts int64) {
						t.Helper()
						if _, err := st.AddListenNear(Listen{Artists: []string{"North"}, Album: "Record", Track: title, TS: ts, Client: "app"}, window); err != nil {
							t.Fatal(err)
						}
					}
					add("Short", 1000)
					add("Long", 5000)
					id, err := st.Merge("track", idOf(t, st, "tracks", "Short"), idOf(t, st, "tracks", "Long"), MergeOptions{})
					if err != nil {
						t.Fatal(err)
					}
					for range 3 { // the player sends again when it got no answer
						add(order[0], 9000)
						add(order[1], 9000+apart)
						add("Short", 1000)
					}
					var n int
					st.DB.QueryRow(`SELECT count(*) FROM listens`).Scan(&n)
					if n != 3 {
						t.Fatalf("%d listens while merged, want 3", n)
					}
					if _, _, err := st.UndoMerge(id, t.TempDir()); err != nil {
						t.Fatal(err)
					}
					got := lines(t, st, `SELECT t.title,l.ts,l.client FROM listens l JOIN tracks t ON t.id=l.track_id`)
					at := map[string]int64{order[0]: 9000, order[1]: 9000 + apart}
					want := []string{}
					for _, x := range []struct {
						title string
						ts    int64
					}{{"Long", 5000}, {"Long", at["Long"]}, {"Short", 1000}, {"Short", at["Short"]}} {
						want = append(want, fmt.Sprintf("%#v", []any{x.title, x.ts, "app"}))
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("after undo\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
					}
				})
			}
		}
	}
}

// Two players at once must not get "database is locked".
func TestTwoPlayersAtOnce(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var wg sync.WaitGroup
	errs := make(chan error, 400)
	for p := range 4 {
		wg.Go(func() {
			for i := range 60 {
				name := fmt.Sprintf("Player %d tune %d", p, i)
				if _, err := st.AddListenNear(Listen{Artists: []string{name}, Album: name, Track: name, TS: int64(1000 + p*100000 + i*1000), Client: "app"}, 300); err != nil {
					errs <- err
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// The kept one gets the name of the one that went away. Undoing must not leave two with one name.
func TestUndoAfterTakingItsName(t *testing.T) {
	for _, kind := range []string{"artist", "album", "track"} {
		t.Run(kind, func(t *testing.T) {
			st := creditStore(t)
			listen := func(name string, ts int64) {
				t.Helper()
				l := Listen{Artists: []string{"North"}, Album: "Record", Track: "Tune", TS: ts}
				switch kind {
				case "artist":
					l.Artists = []string{name}
				case "album":
					l.Album = name
				default:
					l.Track = name
				}
				if _, _, err := st.AddListen(l); err != nil {
					t.Fatal(err)
				}
			}
			table := mergeTables[kind].table
			col := mergeTables[kind].name
			names := func() []string {
				return lines(t, st, `SELECT `+col+` FROM `+table+` UNION ALL SELECT 'listens of '||x.`+col+`||': '||count(*) FROM listens l JOIN tracks t ON t.id=l.track_id JOIN `+table+` x ON x.id=`+
					map[string]string{"artist": `(SELECT artist_id FROM track_artists WHERE track_id=t.id)`, "album": `t.album_id`, "track": `t.id`}[kind]+` GROUP BY x.id`)
			}
			listen("Aaa", 1000)
			listen("Bbb", 2000)
			ids := column2(t, st, `SELECT id FROM `+table+` ORDER BY id`)
			id, err := st.Merge(kind, ids[0], ids[1], MergeOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.Rename(kind, ids[1], "Aaa"); err != nil {
				t.Fatal(err)
			}
			listen("Aaa", 3000)
			listen("Bbb", 4000)
			if _, _, err := st.UndoMerge(id, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			listen("Aaa", 5000)
			want := []string{`[]interface {}{"Aaa"}`, `[]interface {}{"Bbb"}`, `[]interface {}{"listens of Aaa: 3"}`, `[]interface {}{"listens of Bbb: 2"}`}
			if got := names(); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func column2(t *testing.T, st *Store, q string) []int64 {
	t.Helper()
	ids, err := column[int64](st.DB.Query(q))
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// Versions before 0.6 do not know which ids a merge still needs, and give them to something new.
func TestUndoAfterAnOlderVersionWrote(t *testing.T) {
	for _, c := range []struct{ name, q, why string }{
		{"same name", `INSERT INTO albums(id,title) VALUES(%d,'Gone'); INSERT INTO album_artists VALUES(%[1]d,(SELECT max(id) FROM artists),1)`, undoTaken},
		{"another name", `INSERT INTO albums(id,title) VALUES(%d,'Something else')`, undoTaken},
		{"another library", `DELETE FROM aliases WHERE kind='album'; UPDATE albums SET title='Not it'; INSERT INTO aliases(kind,item_id,alias,key) SELECT 'album',id,title,'not it' FROM albums -- %d`, undoLost},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := creditStore(t)
			for i, album := range []string{"Kept", "Gone"} {
				if _, _, err := st.AddListen(Listen{Artists: []string{"North"}, Album: album, Track: album, TS: int64(1000 * (i + 1))}); err != nil {
					t.Fatal(err)
				}
			}
			from := idOf(t, st, "albums", "Gone")
			id, err := st.Merge("album", from, idOf(t, st, "albums", "Kept"), MergeOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB.Exec(fmt.Sprintf(c.q, from)); err != nil {
				t.Fatal(err)
			}
			before := dump(t, st)
			_, _, err = st.UndoMerge(id, t.TempDir())
			var ue UserError
			if !errors.As(err, &ue) || string(ue) != c.why {
				t.Fatalf("undo: %v", err)
			}
			same(t, "a refused undo", before, dump(t, st))
			if c.why == undoTaken {
				if m, err := st.Merges("", 0, "", 10, 0); err != nil || len(m) != 1 || m[0].Why != undoTaken {
					t.Fatalf("the list says %+v, %v", m, err)
				}
			}
		})
	}
}
